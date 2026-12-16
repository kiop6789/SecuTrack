package services_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/kiop6789/SecuTrack/backend/database"
	"github.com/kiop6789/SecuTrack/backend/models"
	"github.com/kiop6789/SecuTrack/backend/services"
)

// newTestService crée une base SQLite neuve dans le dossier temporaire du
// test. Elle est supprimée automatiquement à la fin : la base réelle n'est
// jamais touchée.
func newTestService(t *testing.T) *services.IncidentService {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatalf("ouverture de la base de test : %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return services.NewIncidentService(db)
}

func validIncident(title string) models.Incident {
	return models.Incident{
		Title:       title,
		Description: "Description de test.",
		Category:    "Réseau",
		Priority:    "Haute",
		Status:      "Ouvert",
	}
}

func TestCreateEtGet(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)

	created, err := svc.Create(ctx, validIncident("Switch HS"))
	if err != nil {
		t.Fatalf("Create : %v", err)
	}
	if created.ID == 0 {
		t.Fatal("Create n'a pas renvoyé d'id")
	}
	if created.CreatedAt.IsZero() {
		t.Fatal("Create n'a pas renvoyé de date de création")
	}

	got, err := svc.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get : %v", err)
	}
	if got.Title != "Switch HS" || got.Status != "Ouvert" {
		t.Fatalf("Get a renvoyé %+v", got)
	}
	if !got.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("CreatedAt relu %v != créé %v", got.CreatedAt, created.CreatedAt)
	}
}

func TestListTrieDuPlusRecentAuPlusAncien(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)

	// Créés dans la même seconde : c'est l'id qui départage (id DESC).
	first, err := svc.Create(ctx, validIncident("Premier"))
	if err != nil {
		t.Fatalf("Create 1 : %v", err)
	}
	second, err := svc.Create(ctx, validIncident("Second"))
	if err != nil {
		t.Fatalf("Create 2 : %v", err)
	}

	list, err := svc.List(ctx)
	if err != nil {
		t.Fatalf("List : %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("List a renvoyé %d éléments, attendu 2", len(list))
	}
	if list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("ordre incorrect : ids %d puis %d", list[0].ID, list[1].ID)
	}
}

func TestListVideEstUnSliceNonNil(t *testing.T) {
	svc := newTestService(t)

	list, err := svc.List(context.Background())
	if err != nil {
		t.Fatalf("List : %v", err)
	}
	if list == nil {
		t.Fatal("List a renvoyé nil : JSON produirait null au lieu de []")
	}
	if len(list) != 0 {
		t.Fatalf("List a renvoyé %d éléments, attendu 0", len(list))
	}
}

func TestUpdate(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)

	created, err := svc.Create(ctx, validIncident("Switch HS"))
	if err != nil {
		t.Fatalf("Create : %v", err)
	}

	updated := created
	updated.Title = "Switch remplacé"
	updated.Status = "Résolu"
	got, err := svc.Update(ctx, updated)
	if err != nil {
		t.Fatalf("Update : %v", err)
	}
	if got.Title != "Switch remplacé" || got.Status != "Résolu" {
		t.Fatalf("Update a renvoyé %+v", got)
	}
	if !got.CreatedAt.Equal(created.CreatedAt) {
		t.Fatal("CreatedAt a été modifié par Update")
	}
}

func TestUpdateInconnuRenvoieErrNotFound(t *testing.T) {
	svc := newTestService(t)

	inc := validIncident("Fantôme")
	inc.ID = 4242

	if _, err := svc.Update(context.Background(), inc); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("Update a renvoyé %v, attendu ErrNotFound", err)
	}
}

func TestGetInconnuRenvoieErrNotFound(t *testing.T) {
	svc := newTestService(t)

	if _, err := svc.Get(context.Background(), 999); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("Get a renvoyé %v, attendu ErrNotFound", err)
	}
}

func TestDelete(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)

	created, err := svc.Create(ctx, validIncident("À supprimer"))
	if err != nil {
		t.Fatalf("Create : %v", err)
	}

	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete : %v", err)
	}
	if _, err := svc.Get(ctx, created.ID); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("après Delete, Get a renvoyé %v, attendu ErrNotFound", err)
	}
	// Supprimer une seconde fois doit échouer de la même façon.
	if err := svc.Delete(ctx, created.ID); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("second Delete a renvoyé %v, attendu ErrNotFound", err)
	}
}

// TestPersistance verrouille l'exigence principale : les données survivent à
// la fermeture de la base et à sa réouverture.
func TestPersistance(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "persistance.db")

	db1, err := database.Open(dbPath)
	if err != nil {
		t.Fatalf("ouverture 1 : %v", err)
	}
	svc1 := services.NewIncidentService(db1)
	created, err := svc1.Create(ctx, validIncident("Survivra au redémarrage"))
	if err != nil {
		t.Fatalf("Create : %v", err)
	}
	// On ferme tout : c'est ce que fait un arrêt du serveur.
	if err := db1.Close(); err != nil {
		t.Fatalf("fermeture : %v", err)
	}

	db2, err := database.Open(dbPath)
	if err != nil {
		t.Fatalf("réouverture : %v", err)
	}
	t.Cleanup(func() { db2.Close() })

	svc2 := services.NewIncidentService(db2)
	got, err := svc2.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get après réouverture : %v", err)
	}
	if got.Title != "Survivra au redémarrage" {
		t.Fatalf("incident relu %+v", got)
	}
}
