// Package services — authentification et sessions.
package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/kiop6789/SecuTrack/backend/models"
)

var (
	// ErrInvalidCredentials : utilisateur inconnu OU mauvais mot de passe.
	// Le même sentinel pour les deux cas : le handler répond le même message.
	ErrInvalidCredentials = errors.New("identifiants invalides")
	// ErrInvalidSession : jeton absent, inconnu ou expiré.
	ErrInvalidSession = errors.New("session invalide")
	// ErrWrongPassword : le mot de passe actuel fourni est incorrect.
	ErrWrongPassword = errors.New("mot de passe actuel incorrect")
)

const (
	sessionDuration = 12 * time.Hour
	// bcrypt limite le mot de passe à 72 octets (au-delà, le 73e est ignoré).
	maxPasswordLength = 72
)

// dummyHash est comparé quand l'utilisateur n'existe pas, pour que la réponse
// prenne le même temps qu'avec un compte réel et ne révèle pas l'existence du
// login.
var dummyHash = func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("usage-invalide"), bcrypt.DefaultCost)
	if err != nil {
		return []byte("$2a$10$invalidinvalidinvalidinvalidinvalidinvalidinvalidinvalid")
	}
	return hash
}()

// AuthService gère les comptes et les sessions.
type AuthService struct {
	db *sql.DB
}

func NewAuthService(db *sql.DB) *AuthService {
	return &AuthService{db: db}
}

// SeedUsers crée les trois comptes initiaux si la table users est vide.
// Les mots de passe viennent de l'environnement ; seul leur hash bcrypt est
// stocké. Renvoie true si des comptes ont été créés.
func (s *AuthService) SeedUsers(ctx context.Context, adminPassword, rssiPassword, dsiPassword string) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return false, fmt.Errorf("comptage des utilisateurs : %w", err)
	}
	if count > 0 {
		return false, nil
	}

	seeds := []struct{ username, role, password string }{
		{"admin", "Admin", adminPassword},
		{"rssi", "RSSI", rssiPassword},
		{"dsi", "DSI", dsiPassword},
	}

	for _, seed := range seeds {
		hash, err := hashPassword(seed.password)
		if err != nil {
			return false, fmt.Errorf("mot de passe de %q : %w", seed.username, err)
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO users (username, password_hash, role, created_at) VALUES (?, ?, ?, ?)`,
			seed.username, hash, seed.role, time.Now().UTC().Format(timeLayout)); err != nil {
			return false, fmt.Errorf("création de l'utilisateur %q : %w", seed.username, err)
		}
	}
	return true, nil
}

func hashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", errors.New("8 caractères minimum")
	}
	if len(password) > maxPasswordLength {
		return "", errors.New("72 octets maximum")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hachage : %w", err)
	}
	return string(hash), nil
}

// Authenticate vérifie un couple identifiant / mot de passe.
func (s *AuthService) Authenticate(ctx context.Context, username, password string) (models.User, error) {
	var (
		user models.User
		hash string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, username, role, password_hash FROM users WHERE username = ?`, username).
		Scan(&user.ID, &user.Username, &user.Role, &hash)

	if errors.Is(err, sql.ErrNoRows) {
		// Coût bcrypt factice : même durée de réponse qu'avec un compte réel.
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return models.User{}, ErrInvalidCredentials
	}
	if err != nil {
		return models.User{}, fmt.Errorf("lecture de l'utilisateur : %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return models.User{}, ErrInvalidCredentials
	}
	return user, nil
}

// CreateSession ouvre une session et renvoie le jeton EN CLAIR (pour le cookie).
// La base ne stocke que le SHA-256 du jeton : un vol de la base ne permet donc
// pas de rejouer une session.
func (s *AuthService) CreateSession(ctx context.Context, userID int64) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, fmt.Errorf("génération du jeton : %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	expiresAt := time.Now().UTC().Add(sessionDuration)

	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		hashToken(token), userID, expiresAt.Format(timeLayout)); err != nil {
		return "", time.Time{}, fmt.Errorf("création de la session : %w", err)
	}

	// Ménage opportuniste : purge les sessions expirées.
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE expires_at <= ?`, time.Now().UTC().Format(timeLayout)); err != nil {
		return "", time.Time{}, fmt.Errorf("purge des sessions : %w", err)
	}

	return token, expiresAt, nil
}

// UserByToken renvoie l'utilisateur d'une session valide (non expirée).
func (s *AuthService) UserByToken(ctx context.Context, token string) (models.User, error) {
	if token == "" {
		return models.User{}, ErrInvalidSession
	}

	var user models.User
	err := s.db.QueryRowContext(ctx,
		`SELECT u.id, u.username, u.role
		   FROM sessions s
		   JOIN users u ON u.id = s.user_id
		  WHERE s.token_hash = ? AND s.expires_at > ?`,
		hashToken(token), time.Now().UTC().Format(timeLayout)).
		Scan(&user.ID, &user.Username, &user.Role)

	if errors.Is(err, sql.ErrNoRows) {
		return models.User{}, ErrInvalidSession
	}
	if err != nil {
		return models.User{}, fmt.Errorf("lecture de la session : %w", err)
	}
	return user, nil
}

// DeleteSession ferme une session (déconnexion).
func (s *AuthService) DeleteSession(ctx context.Context, token string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token)); err != nil {
		return fmt.Errorf("suppression de la session : %w", err)
	}
	return nil
}

// ChangePassword vérifie le mot de passe actuel, enregistre le nouveau hash
// et ferme les AUTRES sessions de l'utilisateur : un mot de passe changé ne
// doit pas laisser une session volée active ailleurs. La session courante
// (currentToken) reste valide.
func (s *AuthService) ChangePassword(ctx context.Context, userID int64, currentPassword, newPassword, currentToken string) error {
	var hash string
	if err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, userID).
		Scan(&hash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidSession
		}
		return fmt.Errorf("lecture du mot de passe : %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(currentPassword)); err != nil {
		return ErrWrongPassword
	}

	newHash, err := hashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("nouveau mot de passe : %w", err)
	}

	if _, err := s.db.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, newHash, userID); err != nil {
		return fmt.Errorf("mise à jour du mot de passe : %w", err)
	}

	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, hashToken(currentToken)); err != nil {
		return fmt.Errorf("fermeture des autres sessions : %w", err)
	}
	return nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
