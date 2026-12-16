// Package handlers — authentification, sessions et contrôle d'accès.
package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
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
}

func NewAuthHandler(s *services.AuthService) *AuthHandler {
	return &AuthHandler{service: s}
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

	user, err := h.service.Authenticate(r.Context(), req.Username, req.Password)
	if errors.Is(err, services.ErrInvalidCredentials) {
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
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		if err := h.service.DeleteSession(r.Context(), cookie.Value); err != nil {
			// On trace, mais on déconnecte quand même le navigateur.
			log.Printf("suppression de la session : %v", err)
		}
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
