package services

import (
	"context"
	"fmt"
	"time"

	"github.com/kiop6789/SecuTrack/backend/models"
)

// ListFollowups renvoie les commentaires de suivi d'un incident, du plus
// ancien au plus récent (ordre chronologique de traitement).
func (s *IncidentService) ListFollowups(ctx context.Context, incidentID int64) ([]models.Followup, error) {
	// Vérifie d'abord que l'incident existe : sans cela, un id inconnu
	// renverrait [] au lieu d'un 404.
	if _, err := s.Get(ctx, incidentID); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, incident_id, author, content, created_at
		   FROM followups
		  WHERE incident_id = ?
		  ORDER BY created_at ASC, id ASC`, incidentID)
	if err != nil {
		return nil, fmt.Errorf("liste des suivis de l'incident %d : %w", incidentID, err)
	}
	defer rows.Close()

	list := make([]models.Followup, 0)
	for rows.Next() {
		var (
			followup  models.Followup
			createdAt string
		)
		if err := rows.Scan(&followup.ID, &followup.IncidentID, &followup.Author,
			&followup.Content, &createdAt); err != nil {
			return nil, fmt.Errorf("lecture d'un suivi : %w", err)
		}
		t, err := time.Parse(timeLayout, createdAt)
		if err != nil {
			return nil, fmt.Errorf("date de suivi illisible %q : %w", createdAt, err)
		}
		followup.CreatedAt = t
		list = append(list, followup)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("parcours des suivis : %w", err)
	}
	return list, nil
}

// AddFollowup ajoute un commentaire de suivi. L'auteur est fourni par le
// handler depuis la session (jamais par le corps de la requête : un client ne
// peut pas signer un commentaire avec le nom d'un autre).
func (s *IncidentService) AddFollowup(ctx context.Context, incidentID int64, author, content string) (models.Followup, error) {
	if _, err := s.Get(ctx, incidentID); err != nil {
		return models.Followup{}, err
	}

	now := time.Now().UTC().Truncate(time.Second)

	res, err := s.db.ExecContext(ctx,
		`INSERT INTO followups (incident_id, author, content, created_at) VALUES (?, ?, ?, ?)`,
		incidentID, author, content, now.Format(timeLayout))
	if err != nil {
		return models.Followup{}, fmt.Errorf("ajout du suivi : %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return models.Followup{}, fmt.Errorf("id du suivi : %w", err)
	}

	return models.Followup{
		ID:         id,
		IncidentID: incidentID,
		Author:     author,
		Content:    content,
		CreatedAt:  now,
	}, nil
}
