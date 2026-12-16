package services_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kiop6789/SecuTrack/backend/database"
	"github.com/kiop6789/SecuTrack/backend/services"
)

func newAuditService(t *testing.T) *services.AuditService {
	t.Helper()

	db, err := database.Open(filepath.Join(t.TempDir(), "audit.db"))
	if err != nil {
		t.Fatalf("ouverture de la base de test : %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return services.NewAuditService(db)
}

func TestAuditLog(t *testing.T) {
	ctx := context.Background()
	svc := newAuditService(t)

	entries, err := svc.List(ctx, 0)
	if err != nil {
		t.Fatalf("List (vide) : %v", err)
	}
	if entries == nil || len(entries) != 0 {
		t.Fatal("List doit renvoyer un slice vide non nil")
	}

	if err := svc.Log(ctx, "admin", "Admin", "login_success", "api/login", ""); err != nil {
		t.Fatalf("Log 1 : %v", err)
	}
	if err := svc.Log(ctx, "rssi", "RSSI", "incident_deleted", "3", "Switch HS"); err != nil {
		t.Fatalf("Log 2 : %v", err)
	}

	entries, err = svc.List(ctx, 10)
	if err != nil {
		t.Fatalf("List : %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("%d entrées, attendu 2", len(entries))
	}
	// Les plus récentes d'abord.
	if entries[0].Action != "incident_deleted" || entries[1].Action != "login_success" {
		t.Fatalf("ordre incorrect : %+v", entries)
	}
	if entries[0].Actor != "rssi" || entries[0].Role != "RSSI" || entries[0].Target != "3" || entries[0].Details != "Switch HS" {
		t.Fatalf("entrée inattendue : %+v", entries[0])
	}
	if entries[0].At.IsZero() {
		t.Fatal("l'horodatage doit être renseigné")
	}

	limited, err := svc.List(ctx, 1)
	if err != nil {
		t.Fatalf("List (limit 1) : %v", err)
	}
	if len(limited) != 1 || limited[0].Action != "incident_deleted" {
		t.Fatalf("limite non respectée : %+v", limited)
	}
}
