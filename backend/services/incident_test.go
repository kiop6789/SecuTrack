package services_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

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

	list, err := svc.List(ctx, services.ListFilter{})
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

	list, err := svc.List(context.Background(), services.ListFilter{})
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

func TestResolutionEtReouverture(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)

	created, err := svc.Create(ctx, validIncident("À résoudre"))
	if err != nil {
		t.Fatalf("Create : %v", err)
	}
	if created.ResolvedAt != nil {
		t.Fatal("un incident Ouvert ne doit pas avoir de date de résolution")
	}

	resolved, err := svc.UpdateStatus(ctx, created.ID, models.StatusResolu)
	if err != nil {
		t.Fatalf("UpdateStatus : %v", err)
	}
	if resolved.ResolvedAt == nil {
		t.Fatal("la résolution doit être horodatée")
	}
	if resolved.ResolvedAt.Before(resolved.CreatedAt) {
		t.Fatalf("résolution %v antérieure à la création %v", resolved.ResolvedAt, resolved.CreatedAt)
	}

	// Rouvrir l'incident efface l'horodatage.
	reopened, err := svc.UpdateStatus(ctx, created.ID, "En cours")
	if err != nil {
		t.Fatalf("réouverture : %v", err)
	}
	if reopened.ResolvedAt != nil {
		t.Fatal("la réouverture doit effacer la date de résolution")
	}

	if _, err := svc.UpdateStatus(ctx, 999, models.StatusResolu); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("UpdateStatus incident inconnu : %v, attendu ErrNotFound", err)
	}
}

func TestUpdateHorodateLaResolution(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)

	created, err := svc.Create(ctx, validIncident("Via PUT"))
	if err != nil {
		t.Fatalf("Create : %v", err)
	}

	created.Status = models.StatusResolu
	updated, err := svc.Update(ctx, created)
	if err != nil {
		t.Fatalf("Update : %v", err)
	}
	if updated.ResolvedAt == nil {
		t.Fatal("le passage à Résolu par PUT doit horodater la résolution")
	}

	// Un second PUT en Résolu conserve la date existante.
	again, err := svc.Update(ctx, updated)
	if err != nil {
		t.Fatalf("Update (2e) : %v", err)
	}
	if again.ResolvedAt == nil || !again.ResolvedAt.Equal(*updated.ResolvedAt) {
		t.Fatalf("la date de résolution a changé : %v puis %v", updated.ResolvedAt, again.ResolvedAt)
	}
}

func TestListFiltres(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)

	first := validIncident("Switch HS")
	first.Category = "Réseau"
	first.Priority = "Haute"
	first.Status = "Ouvert"
	if _, err := svc.Create(ctx, first); err != nil {
		t.Fatalf("Create 1 : %v", err)
	}

	second := validIncident("Compte bloqué")
	second.Category = "Compte"
	second.Priority = "Basse"
	second.Status = "Résolu"
	if _, err := svc.Create(ctx, second); err != nil {
		t.Fatalf("Create 2 : %v", err)
	}

	tests := []struct {
		name   string
		filter services.ListFilter
		want   int
	}{
		{"sans filtre", services.ListFilter{}, 2},
		{"statut", services.ListFilter{Status: "Ouvert"}, 1},
		{"priorité", services.ListFilter{Priority: "Basse"}, 1},
		{"catégorie", services.ListFilter{Category: "Compte"}, 1},
		{"statut + priorité", services.ListFilter{Status: "Ouvert", Priority: "Haute"}, 1},
		{"combinaison sans résultat", services.ListFilter{Status: "Ouvert", Priority: "Basse"}, 0},
		{"recherche dans le titre", services.ListFilter{Query: "switch"}, 1},
		{"recherche dans la description", services.ListFilter{Query: "test"}, 2},
		{"recherche sans résultat", services.ListFilter{Query: "introuvable-xyz"}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, err := svc.List(ctx, tt.filter)
			if err != nil {
				t.Fatalf("List : %v", err)
			}
			if len(list) != tt.want {
				t.Fatalf("%d résultat(s), attendu %d", len(list), tt.want)
			}
		})
	}
}

func TestListFiltresDate(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)

	if _, err := svc.Create(ctx, validIncident("Daté d'aujourd'hui")); err != nil {
		t.Fatalf("Create : %v", err)
	}

	tests := []struct {
		name   string
		filter services.ListFilter
		want   int
	}{
		{"depuis une heure", services.ListFilter{From: time.Now().Add(-time.Hour)}, 1},
		{"jusqu'à dans une heure", services.ListFilter{To: time.Now().Add(time.Hour)}, 1},
		{"plage dans le futur", services.ListFilter{From: time.Now().Add(time.Hour)}, 0},
		{"plage dans le passé", services.ListFilter{To: time.Now().Add(-time.Hour)}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, err := svc.List(ctx, tt.filter)
			if err != nil {
				t.Fatalf("List : %v", err)
			}
			if len(list) != tt.want {
				t.Fatalf("%d résultat(s), attendu %d", len(list), tt.want)
			}
		})
	}
}

// TestListRechercheEchappeLesJokers vérifie qu'un "%" saisi n'est pas
// interprété comme un joker SQL : sinon la recherche "100%" renverrait tout.
func TestListRechercheEchappeLesJokers(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)

	withPercent := validIncident("Sauvegarde 100% terminée")
	if _, err := svc.Create(ctx, withPercent); err != nil {
		t.Fatalf("Create 1 : %v", err)
	}
	if _, err := svc.Create(ctx, validIncident("Incident ordinaire")); err != nil {
		t.Fatalf("Create 2 : %v", err)
	}

	list, err := svc.List(ctx, services.ListFilter{Query: "%"})
	if err != nil {
		t.Fatalf("List : %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("recherche \"%%\" : %d résultat(s), attendu 1 (le %% littéral)", len(list))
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

func TestListFiltreAssigneeEtOverdue(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "filtres.db"))
	if err != nil {
		t.Fatalf("ouverture : %v", err)
	}
	t.Cleanup(func() { db.Close() })

	auth := services.NewAuthService(db)
	if _, err := auth.SeedUsers(ctx, "admin1234", "rssi1234", "dsi12345"); err != nil {
		t.Fatalf("SeedUsers : %v", err)
	}
	svc := services.NewIncidentService(db)

	overdue := validIncident("Haute en retard")
	overdue.Priority = "Haute"
	overdue.Assignee = "rssi"
	created, err := svc.Create(ctx, overdue)
	if err != nil {
		t.Fatalf("Create : %v", err)
	}
	// Reculer la date en base : 2 h > SLA de 60 min.
	old := time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)
	if _, err := db.ExecContext(ctx, `UPDATE incidents SET created_at = ? WHERE id = ?`, old, created.ID); err != nil {
		t.Fatalf("backdate : %v", err)
	}

	recent := validIncident("Critique récente")
	recent.Priority = "Critique"
	recent.Assignee = "admin"
	if _, err := svc.Create(ctx, recent); err != nil {
		t.Fatalf("Create 2 : %v", err)
	}

	resolved := validIncident("Haute résolue")
	resolved.Priority = "Haute"
	resolved.Status = models.StatusResolu
	if _, err := svc.Create(ctx, resolved); err != nil {
		t.Fatalf("Create 3 : %v", err)
	}

	list, err := svc.List(ctx, services.ListFilter{Overdue: true})
	if err != nil {
		t.Fatalf("List overdue : %v", err)
	}
	if len(list) != 1 || list[0].Title != "Haute en retard" {
		t.Fatalf("filtre overdue : %d résultat(s) %v", len(list), list)
	}

	byAssignee, err := svc.List(ctx, services.ListFilter{Assignee: "rssi"})
	if err != nil {
		t.Fatalf("List assignee : %v", err)
	}
	if len(byAssignee) != 1 || byAssignee[0].Title != "Haute en retard" {
		t.Fatalf("filtre assignee : %d résultat(s) %v", len(byAssignee), byAssignee)
	}
}

func TestAssignableUsernames(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "meta.db"))
	if err != nil {
		t.Fatalf("ouverture : %v", err)
	}
	t.Cleanup(func() { db.Close() })

	auth := services.NewAuthService(db)
	if _, err := auth.SeedUsers(ctx, "admin1234", "rssi1234", "dsi12345"); err != nil {
		t.Fatalf("SeedUsers : %v", err)
	}
	svc := services.NewIncidentService(db)

	names, err := svc.AssignableUsernames(ctx)
	if err != nil {
		t.Fatalf("AssignableUsernames : %v", err)
	}
	if len(names) != 2 || names[0] != "admin" || names[1] != "rssi" {
		t.Fatalf("techniciens attendus [admin rssi], obtenu %v", names)
	}

	for _, tc := range []struct {
		username string
		want     bool
	}{
		{"admin", true},
		{"rssi", true},
		{"dsi", false},
		{"inconnu", false},
		{"", true},
	} {
		got, err := svc.IsAssignable(ctx, tc.username)
		if err != nil {
			t.Fatalf("IsAssignable(%q) : %v", tc.username, err)
		}
		if got != tc.want {
			t.Fatalf("IsAssignable(%q) = %v, attendu %v", tc.username, got, tc.want)
		}
	}
}
