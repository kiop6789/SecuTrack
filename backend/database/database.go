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
	requester   TEXT NOT NULL DEFAULT '',
	assignee    TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL,
	resolved_at TEXT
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

CREATE TABLE IF NOT EXISTS followups (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	incident_id INTEGER NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
	author      TEXT NOT NULL,
	content     TEXT NOT NULL,
	created_at  TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_followups_incident ON followups (incident_id, created_at);

CREATE TABLE IF NOT EXISTS audit_logs (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	at      TEXT NOT NULL,
	actor   TEXT NOT NULL,
	role    TEXT NOT NULL,
	action  TEXT NOT NULL,
	target  TEXT NOT NULL DEFAULT '',
	details TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_audit_at ON audit_logs (at DESC, id DESC);
`

// migrations rattrapent les bases créées avant l'ajout d'une colonne :
// CREATE TABLE IF NOT EXISTS ne modifie pas une table existante, et un
// ALTER TABLE ADD COLUMN échouerait si la colonne est déjà là. On vérifie donc
// d'abord avec PRAGMA table_info.
var migrations = []struct {
	table  string
	column string
	ddl    string
}{
	{
		table:  "incidents",
		column: "requester",
		ddl:    `ALTER TABLE incidents ADD COLUMN requester TEXT NOT NULL DEFAULT ''`,
	},
	{
		table:  "incidents",
		column: "assignee",
		ddl:    `ALTER TABLE incidents ADD COLUMN assignee TEXT NOT NULL DEFAULT ''`,
	},
	{
		table:  "incidents",
		column: "resolved_at",
		ddl:    `ALTER TABLE incidents ADD COLUMN resolved_at TEXT`,
	},
}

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
	// foreign_keys=1 : indispensable pour que ON DELETE CASCADE sur les
	// suivis s'applique réellement (SQLite le désactive par défaut).
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"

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
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}

// migrate applique les ALTER TABLE manquants aux bases existantes.
func migrate(ctx context.Context, db *sql.DB) error {
	for _, m := range migrations {
		exists, err := columnExists(ctx, db, m.table, m.column)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := db.ExecContext(ctx, m.ddl); err != nil {
			return fmt.Errorf("migration %s.%s : %w", m.table, m.column, err)
		}
	}
	return nil
}

// columnExists interroge PRAGMA table_info. Les noms de table passés ici
// viennent du tableau migrations (constantes du code), jamais d'une requête
// HTTP : il n'y a donc pas de concaténation de donnée utilisateur.
func columnExists(ctx context.Context, db *sql.DB, table, column string) (bool, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return false, fmt.Errorf("lecture du schéma de %s : %w", table, err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid        int
			name       string
			colType    string
			notNull    int
			defaultV   sql.NullString
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultV, &primaryKey); err != nil {
			return false, fmt.Errorf("lecture du schéma de %s : %w", table, err)
		}
		if name == column {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("parcours du schéma de %s : %w", table, err)
	}
	return false, nil
}
