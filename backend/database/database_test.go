package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// TestMigrationAjouteLesColonnes verrouille la compatibilité : une base créée
// avec l'ancien schéma (sans requester/assignee) doit être migrée à l'ouverture,
// sans perdre les incidents existants.
func TestMigrationAjouteLesColonnes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ancienne.db")

	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("ouverture brute : %v", err)
	}
	if _, err := raw.Exec(`CREATE TABLE incidents (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		title       TEXT NOT NULL,
		description TEXT NOT NULL,
		category    TEXT NOT NULL,
		priority    TEXT NOT NULL,
		status      TEXT NOT NULL,
		created_at  TEXT NOT NULL)`); err != nil {
		t.Fatalf("création de l'ancien schéma : %v", err)
	}
	if _, err := raw.Exec(
		`INSERT INTO incidents (title, description, category, priority, status, created_at)
		 VALUES ('Ancien incident', 'Créé avant la migration.', 'Autre', 'Basse', 'Ouvert', ?)`,
		time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatalf("insertion de l'ancien incident : %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("fermeture : %v", err)
	}

	// Ouverture normale : le schéma + les migrations doivent s'appliquer.
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open (migration) : %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for _, column := range []string{"requester", "assignee"} {
		ok, err := columnExists(ctx, db, "incidents", column)
		if err != nil {
			t.Fatalf("columnExists(%q) : %v", column, err)
		}
		if !ok {
			t.Fatalf("colonne %q absente après migration", column)
		}
	}

	var count int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM incidents WHERE title = 'Ancien incident' AND requester = '' AND assignee = ''`).
		Scan(&count); err != nil {
		t.Fatalf("relecture de l'ancien incident : %v", err)
	}
	if count != 1 {
		t.Fatalf("l'ancien incident devrait être conservé avec des champs vides (count=%d)", count)
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO followups (incident_id, author, content, created_at)
		 VALUES (1, 'admin', 'suivi de test', '2026-12-16T15:00:00Z')`); err != nil {
		t.Fatalf("table followups indisponible : %v", err)
	}
}
