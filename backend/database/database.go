// Package database ouvre et initialise la base SQLite locale.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	// Pilote SQLite en Go pur (aucun CGO, donc aucune dépendance gcc).
	// L'import est "blank" (_) : on ne l'utilise pas directement en Go,
	// on l'importe pour que son init() enregistre le nom "sqlite" auprès
	// de database/sql.
	_ "modernc.org/sqlite"
)

// schema est idempotent : CREATE ... IF NOT EXISTS ne fait rien si la table
// existe déjà. C'est ce qui rend le démarrage autonome, sans outil de migration.
const schema = `
CREATE TABLE IF NOT EXISTS incidents (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	title       TEXT NOT NULL,
	description TEXT NOT NULL,
	category    TEXT NOT NULL,
	priority    TEXT NOT NULL,
	status      TEXT NOT NULL,
	created_at  TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_incidents_created_at ON incidents (created_at DESC);

CREATE TABLE IF NOT EXISTS users (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	username      TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	role          TEXT NOT NULL,
	created_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions (user_id);
`

// Open ouvre le fichier SQLite (il est créé au premier démarrage), vérifie la
// connexion puis applique le schéma. Le dossier parent est créé au besoin.
func Open(path string) (*sql.DB, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("création du dossier %q : %w", dir, err)
	}

	// DSN SQLite : le fichier + des pragmas passés par l'URL.
	// busy_timeout : attend jusqu'à 5 s si la base est verrouillée au lieu d'échouer.
	// journal_mode=WAL : lectures concurrentes pendant une écriture.
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("ouverture de la base %q : %w", path, err)
	}

	// SQLite n'autorise qu'un seul écrivain à la fois. Une seule connexion
	// évite les erreurs "database is locked" ; notre charge est très faible.
	db.SetMaxOpenConns(1)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connexion à la base %q : %w", path, err)
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("application du schéma : %w", err)
	}

	return db, nil
}
