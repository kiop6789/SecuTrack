package services

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// AuditEntry est une ligne du journal d'audit : qui a fait quoi, quand.
type AuditEntry struct {
	ID      int64     `json:"id"`
	At      time.Time `json:"at"`
	Actor   string    `json:"actor"`
	Role    string    `json:"role"`
	Action  string    `json:"action"`
	Target  string    `json:"target"`
	Details string    `json:"details"`
}

// AuditService écrit et lit le journal d'audit.
type AuditService struct {
	db *sql.DB
}

func NewAuditService(db *sql.DB) *AuditService {
	return &AuditService{db: db}
}

// Log enregistre une action sensible. Ne renvoie jamais le contenu d'un mot de
// passe : l'appelant ne doit passer que des métadonnées.
func (s *AuditService) Log(ctx context.Context, actor, role, action, target, details string) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO audit_logs (at, actor, role, action, target, details) VALUES (?, ?, ?, ?, ?, ?)`,
		time.Now().UTC().Format(timeLayout), actor, role, action, target, details); err != nil {
		return fmt.Errorf("écriture du journal d'audit : %w", err)
	}
	return nil
}

// List renvoie les entrées les plus récentes d'abord. limit est borné à 500.
func (s *AuditService) List(ctx context.Context, limit int) ([]AuditEntry, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, at, actor, role, action, target, details
		   FROM audit_logs
		  ORDER BY at DESC, id DESC
		  LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("lecture du journal d'audit : %w", err)
	}
	defer rows.Close()

	entries := make([]AuditEntry, 0)
	for rows.Next() {
		var (
			entry AuditEntry
			at    string
		)
		if err := rows.Scan(&entry.ID, &at, &entry.Actor, &entry.Role, &entry.Action,
			&entry.Target, &entry.Details); err != nil {
			return nil, fmt.Errorf("lecture d'une entrée d'audit : %w", err)
		}
		t, err := time.Parse(timeLayout, at)
		if err != nil {
			return nil, fmt.Errorf("date d'audit illisible %q : %w", at, err)
		}
		entry.At = t
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("parcours du journal d'audit : %w", err)
	}
	return entries, nil
}
