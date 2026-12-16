package services

import (
	"context"
	"fmt"
)

// AssignableUsernames renvoie les comptes auxquels un incident peut être
// assigné : Admin et RSSI (la DSI est en lecture seule).
func (s *IncidentService) AssignableUsernames(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT username FROM users WHERE role IN ('Admin', 'RSSI') ORDER BY username`)
	if err != nil {
		return nil, fmt.Errorf("liste des techniciens : %w", err)
	}
	defer rows.Close()

	names := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("lecture d'un technicien : %w", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("parcours des techniciens : %w", err)
	}
	return names, nil
}

// IsAssignable indique si username peut être un technicien assigné.
// Une assignation vide est acceptée (incident non assigné).
func (s *IncidentService) IsAssignable(ctx context.Context, username string) (bool, error) {
	if username == "" {
		return true, nil
	}

	var count int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM users WHERE username = ? AND role IN ('Admin', 'RSSI')`, username).
		Scan(&count); err != nil {
		return false, fmt.Errorf("vérification du technicien : %w", err)
	}
	return count > 0, nil
}
