// Package handlers — authentification, sessions et contrôle d'accès.
package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kiop6789/SecuTrack/backend/models"
	"github.com/kiop6789/SecuTrack/backend/services"
)

// sessionCookieName est le nom du cookie de session.
const sessionCookieName = "secutrack_session"

type contextKey string

// userContextKey transporte l'utilisateur authentifié dans le contexte de la
// requête, jusqu'aux handlers qui en ont besoin.
const userContextKey contextKey = "secutrack-user"

// AuthHandler regroupe connexion, déconnexion et les middlewares d'accès.
type AuthHandler struct {
	service *services.AuthService
	audit   *services.AuditService
	limiter *loginLimiter
}

func NewAuthHandler(s *services.AuthService, audit *services.AuditService) *AuthHandler {
	return &AuthHandler{service: s, audit: audit, limiter: newLoginLimiter()}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Login : POST /api/login
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "corps JSON invalide", nil)
		return
	}
	req.Username = strings.TrimSpace(req.Username)

	// Anti-force brute : 5 échecs bloquent le compte ET l'IP pendant 15 min.
	// Les clés sont vérifiées avant même de comparer le mot de passe.
	keys := []string{
		"user:" + strings.ToLower(req.Username),
		"ip:" + clientIP(r),
	}
	for _, key := range keys {
		if remaining := h.limiter.blocked(key); remaining > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(remaining.Seconds())+1))
			writeError(w, http.StatusTooManyRequests, "trop de tentatives, réessaie plus tard", nil)
			return
		}
	}

	user, err := h.service.Authenticate(r.Context(), req.Username, req.Password)
	if errors.Is(err, services.ErrInvalidCredentials) {
		for _, key := range keys {
			h.limiter.fail(key)
		}
		logAudit(h.audit, r.Context(), req.Username, "-", "login_failed", "api/login", "identifiants invalides")
		// Message identique que le compte existe ou non : on ne dit pas à un
		// attaquant quel identifiant est valide.
		writeError(w, http.StatusUnauthorized, "identifiants invalides", nil)
		return
	}
	if err != nil {
		log.Printf("POST /api/login : %v", err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		return
	}

	for _, key := range keys {
		h.limiter.reset(key)
	}
	logAudit(h.audit, r.Context(), user.Username, user.Role, "login_success", "api/login", "")

	token, expiresAt, err := h.service.CreateSession(r.Context(), user.ID)
	if err != nil {
		log.Printf("création de session : %v", err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true, // le JavaScript de la page ne peut pas lire le cookie (anti-XSS)
		// SameSite=Lax : le navigateur n'envoie pas le cookie sur une requête
		// POST venue d'un autre site, ce qui bloque les attaques CSRF simples.
		SameSite: http.SameSiteLaxMode,
		// Secure reste false : le serveur local tourne en HTTP. À passer à
		// true derrière un reverse proxy HTTPS.
		Secure: false,
	})
	writeJSON(w, http.StatusOK, user)
}

// Logout : POST /api/logout
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	// Utilisateur résolu AVANT la suppression de la session (pour l'audit).
	user, _ := h.currentUser(r)

	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		if err := h.service.DeleteSession(r.Context(), cookie.Value); err != nil {
			// On trace, mais on déconnecte quand même le navigateur.
			log.Printf("suppression de la session : %v", err)
		}
	}
	if user.Username != "" {
		logAudit(h.audit, r.Context(), user.Username, user.Role, "logout", "api/login", "")
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

type passwordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// ChangePassword : POST /api/me/password
// Permet à tout utilisateur connecté de remplacer son mot de passe. Les autres
// sessions de ce compte sont fermées, la session courante reste active.
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentification requise", nil)
		return
	}

	var req passwordRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "corps JSON invalide", nil)
		return
	}

	errs := models.ValidationErrors{}
	if req.CurrentPassword == "" {
		errs["currentPassword"] = "obligatoire"
	}
	switch {
	case req.NewPassword == "":
		errs["newPassword"] = "obligatoire"
	case len(req.NewPassword) < 8:
		errs["newPassword"] = "8 caractères minimum"
	case len(req.NewPassword) > 72:
		errs["newPassword"] = "72 octets maximum"
	}
	if len(errs) > 0 {
		writeError(w, http.StatusBadRequest, "données invalides", errs)
		return
	}

	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "authentification requise", nil)
		return
	}

	if err := h.service.ChangePassword(r.Context(), user.ID, req.CurrentPassword, req.NewPassword, cookie.Value); err != nil {
		switch {
		case errors.Is(err, services.ErrWrongPassword):
			writeError(w, http.StatusBadRequest, "données invalides",
				models.ValidationErrors{"currentPassword": "mot de passe actuel incorrect"})
		case errors.Is(err, services.ErrInvalidSession):
			writeError(w, http.StatusUnauthorized, "authentification requise", nil)
		default:
			log.Printf("POST /api/me/password : %v", err)
			writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		}
		return
	}

	logAudit(h.audit, r.Context(), user.Username, user.Role, "password_changed", "me", "")
	w.WriteHeader(http.StatusNoContent)
}

// CurrentUser expose l'utilisateur de la session pour le contrôle d'accès des
// pages statiques (ex. /audit.html réservé à Admin/RSSI).
func (h *AuthHandler) CurrentUser(r *http.Request) (models.User, bool) {
	user, err := h.currentUser(r)
	if err != nil {
		return models.User{}, false
	}
	return user, true
}

// Me : GET /api/me — l'utilisateur de la session courante, 401 sinon.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	user, err := h.currentUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "non authentifié", nil)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

// IsAuthenticated indique si la requête porte une session valide.
// Utilisé par le serveur de fichiers pour rediriger la page d'accueil.
func (h *AuthHandler) IsAuthenticated(r *http.Request) bool {
	_, err := h.currentUser(r)
	return err == nil
}

// RequireAuth exige une session valide et place l'utilisateur dans le contexte.
func (h *AuthHandler) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := h.currentUser(r)
		if errors.Is(err, services.ErrInvalidSession) {
			writeError(w, http.StatusUnauthorized, "authentification requise", nil)
			return
		}
		if err != nil {
			log.Printf("vérification de session : %v", err)
			writeError(w, http.StatusInternalServerError, "erreur interne", nil)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userContextKey, user)))
	}
}

// RequireRole exige une session valide ET un rôle autorisé (403 sinon).
func (h *AuthHandler) RequireRole(roles ...string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return h.RequireAuth(func(w http.ResponseWriter, r *http.Request) {
			user, ok := userFromContext(r.Context())
			if !ok || !models.Contains(roles, user.Role) {
				writeError(w, http.StatusForbidden, "rôle insuffisant", nil)
				return
			}
			next(w, r)
		})
	}
}

// currentUser lit le cookie de session et interroge la base.
func (h *AuthHandler) currentUser(r *http.Request) (models.User, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return models.User{}, services.ErrInvalidSession
	}
	return h.service.UserByToken(r.Context(), cookie.Value)
}

func userFromContext(ctx context.Context) (models.User, bool) {
	user, ok := ctx.Value(userContextKey).(models.User)
	return user, ok
}

// ---------- Limitation des tentatives de connexion ----------

const (
	loginMaxAttempts   = 5
	loginLockDuration  = 15 * time.Minute
	loginFailureWindow = 15 * time.Minute
)

type loginAttempt struct {
	failures     int
	lastFailure  time.Time
	blockedUntil time.Time
}

// loginLimiter compte les échecs en mémoire, protégés par un mutex : le
// serveur traite plusieurs requêtes en parallèle (une goroutine par requête).
// Réinitialiser au redémarrage est acceptable : c'est une défense contre la
// force brute en ligne, pas une donnée métier.
type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string]*loginAttempt
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: make(map[string]*loginAttempt)}
}

// blocked renvoie la durée restante de blocage (0 si la clé est libre).
func (l *loginLimiter) blocked(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	a, ok := l.attempts[key]
	if !ok {
		return 0
	}
	if remaining := time.Until(a.blockedUntil); remaining > 0 {
		return remaining
	}
	return 0
}

// fail enregistre un échec ; au 5e échec dans la fenêtre, la clé est bloquée
// pendant loginLockDuration.
func (l *loginLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	a, ok := l.attempts[key]
	if !ok || now.Sub(a.lastFailure) > loginFailureWindow {
		a = &loginAttempt{}
		l.attempts[key] = a
	}
	a.failures++
	a.lastFailure = now
	if a.failures >= loginMaxAttempts {
		a.blockedUntil = now.Add(loginLockDuration)
		a.failures = 0
	}

	// Purge : si la map grossit (IP ou noms aléatoires), on retire les
	// entrées dont la fenêtre et le blocage sont terminés.
	if len(l.attempts) > 1000 {
		for k, v := range l.attempts {
			if now.Sub(v.lastFailure) > loginFailureWindow && !v.blockedUntil.After(now) {
				delete(l.attempts, k)
			}
		}
	}
}

// reset efface le compteur d'une clé après une connexion réussie.
func (l *loginLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}

// clientIP extrait l'IP de r.RemoteAddr. On ne fait pas confiance à
// X-Forwarded-For : sans reverse proxy de confiance, cet en-tête est
// falsifiable par l'attaquant.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
