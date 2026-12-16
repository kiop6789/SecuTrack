package services_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/kiop6789/SecuTrack/backend/database"
	"github.com/kiop6789/SecuTrack/backend/services"
)

func newAuthService(t *testing.T) *services.AuthService {
	t.Helper()

	db, err := database.Open(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatalf("ouverture de la base de test : %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return services.NewAuthService(db)
}

func TestSeedUsersEtAuthentification(t *testing.T) {
	ctx := context.Background()
	svc := newAuthService(t)

	created, err := svc.SeedUsers(ctx, "admin1234", "rssi1234", "dsi12345")
	if err != nil {
		t.Fatalf("SeedUsers : %v", err)
	}
	if !created {
		t.Fatal("SeedUsers devrait créer les comptes sur une base vide")
	}

	// Une seconde fois : rien à créer.
	created, err = svc.SeedUsers(ctx, "autre1234", "autre1234", "autre1234")
	if err != nil {
		t.Fatalf("SeedUsers (2e) : %v", err)
	}
	if created {
		t.Fatal("SeedUsers ne doit rien recréer si des comptes existent déjà")
	}

	user, err := svc.Authenticate(ctx, "admin", "admin1234")
	if err != nil {
		t.Fatalf("Authenticate : %v", err)
	}
	if user.Username != "admin" || user.Role != "Admin" {
		t.Fatalf("utilisateur inattendu : %+v", user)
	}

	// Le mot de passe initial n'a pas été écrasé par le second SeedUsers.
	if _, err := svc.Authenticate(ctx, "rssi", "rssi1234"); err != nil {
		t.Fatalf("le mot de passe initial de rssi devrait rester valide : %v", err)
	}

	if _, err := svc.Authenticate(ctx, "admin", "mauvais"); !errors.Is(err, services.ErrInvalidCredentials) {
		t.Fatalf("mauvais mot de passe : %v, attendu ErrInvalidCredentials", err)
	}
	if _, err := svc.Authenticate(ctx, "inconnu", "admin1234"); !errors.Is(err, services.ErrInvalidCredentials) {
		t.Fatalf("compte inconnu : %v, attendu ErrInvalidCredentials", err)
	}
}

func TestSeedUsersRefuseMotDePasseTropCourt(t *testing.T) {
	svc := newAuthService(t)

	if _, err := svc.SeedUsers(context.Background(), "court", "rssi1234", "dsi12345"); err == nil {
		t.Fatal("un mot de passe de moins de 8 caractères doit être refusé")
	}
}

func TestSession(t *testing.T) {
	ctx := context.Background()
	svc := newAuthService(t)
	if _, err := svc.SeedUsers(ctx, "admin1234", "rssi1234", "dsi12345"); err != nil {
		t.Fatalf("SeedUsers : %v", err)
	}

	user, err := svc.Authenticate(ctx, "rssi", "rssi1234")
	if err != nil {
		t.Fatalf("Authenticate : %v", err)
	}

	token, expiresAt, err := svc.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession : %v", err)
	}
	if token == "" || expiresAt.IsZero() {
		t.Fatal("CreateSession doit renvoyer un jeton et une date d'expiration")
	}

	got, err := svc.UserByToken(ctx, token)
	if err != nil {
		t.Fatalf("UserByToken : %v", err)
	}
	if got.Username != "rssi" || got.Role != "RSSI" {
		t.Fatalf("utilisateur de session inattendu : %+v", got)
	}

	if _, err := svc.UserByToken(ctx, "jeton-bidon"); !errors.Is(err, services.ErrInvalidSession) {
		t.Fatalf("jeton inconnu : %v, attendu ErrInvalidSession", err)
	}

	if err := svc.DeleteSession(ctx, token); err != nil {
		t.Fatalf("DeleteSession : %v", err)
	}
	if _, err := svc.UserByToken(ctx, token); !errors.Is(err, services.ErrInvalidSession) {
		t.Fatalf("après déconnexion : %v, attendu ErrInvalidSession", err)
	}
}

func TestChangePassword(t *testing.T) {
	ctx := context.Background()
	svc := newAuthService(t)
	if _, err := svc.SeedUsers(ctx, "admin1234", "rssi1234", "dsi12345"); err != nil {
		t.Fatalf("SeedUsers : %v", err)
	}

	user, err := svc.Authenticate(ctx, "rssi", "rssi1234")
	if err != nil {
		t.Fatalf("Authenticate : %v", err)
	}

	token, _, err := svc.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession 1 : %v", err)
	}
	otherToken, _, err := svc.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession 2 : %v", err)
	}

	if err := svc.ChangePassword(ctx, user.ID, "mauvais", "nouveau1234", token); !errors.Is(err, services.ErrWrongPassword) {
		t.Fatalf("mauvais mot de passe actuel : %v, attendu ErrWrongPassword", err)
	}
	if err := svc.ChangePassword(ctx, user.ID, "rssi1234", "court", token); err == nil {
		t.Fatal("un nouveau mot de passe trop court doit être refusé")
	}

	if err := svc.ChangePassword(ctx, user.ID, "rssi1234", "nouveau1234", token); err != nil {
		t.Fatalf("ChangePassword : %v", err)
	}

	// L'ancien mot de passe est refusé, le nouveau accepté.
	if _, err := svc.Authenticate(ctx, "rssi", "rssi1234"); !errors.Is(err, services.ErrInvalidCredentials) {
		t.Fatalf("ancien mot de passe encore accepté : %v", err)
	}
	if _, err := svc.Authenticate(ctx, "rssi", "nouveau1234"); err != nil {
		t.Fatalf("nouveau mot de passe refusé : %v", err)
	}

	// La session courante reste active, l'autre est fermée.
	if _, err := svc.UserByToken(ctx, token); err != nil {
		t.Fatalf("session courante fermée : %v", err)
	}
	if _, err := svc.UserByToken(ctx, otherToken); !errors.Is(err, services.ErrInvalidSession) {
		t.Fatalf("autre session encore active : %v", err)
	}
}
