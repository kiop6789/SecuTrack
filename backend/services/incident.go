// Package services contient les opérations métier sur les incidents.
// C'est la seule couche qui parle SQL : les handlers ne connaissent que des
// structs Go, jamais la base.
package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kiop6789/SecuTrack/backend/models"
)

// ErrNotFound est renvoyée quand aucun incident ne porte l'id demandé.
// Le handler la traduit en 404 : la couche service ne connaît pas HTTP.
var ErrNotFound = errors.New("incident introuvable")

const timeLayout = time.RFC3339 // ex. 2026-11-30T15:06:12Z (UTC)

// IncidentService regroupe les cinq opérations du CRUD.
type IncidentService struct {
	db *sql.DB
}

func NewIncidentService(db *sql.DB) *IncidentService {
	return &IncidentService{db: db}
}

// columns évite de répéter la liste des colonnes, et donc les oublis.
const columns = `id, title, description, category, priority, status, requester, assignee, created_at, resolved_at`

// ListFilter restreint la liste. Un champ vide (ou une date nulle) est ignoré,
// ce qui permet de combiner librement les critères.
type ListFilter struct {
	Status   string
	Priority string
	Category string
	Assignee string
	From     time.Time // borne incluse, si non nulle
	To       time.Time // borne incluse, si non nulle
	Query    string    // recherche dans le titre et la description
	Overdue  bool      // uniquement les incidents Haute/Critique non résolus hors délai
}

// List renvoie les incidents correspondant au filtre, les plus récents d'abord.
func (s *IncidentService) List(ctx context.Context, f ListFilter) ([]models.Incident, error) {
	// Les fragments SQL sont des constantes ; seules les VALEURS passent par
	// des "?" paramétrés. On peut donc concaténer la structure, jamais les
	// données saisies par l'utilisateur.
	query := `SELECT ` + columns + ` FROM incidents`
	var (
		conds []string
		args  []any
	)

	if f.Status != "" {
		conds = append(conds, "status = ?")
		args = append(args, f.Status)
	}
	if f.Priority != "" {
		conds = append(conds, "priority = ?")
		args = append(args, f.Priority)
	}
	if f.Category != "" {
		conds = append(conds, "category = ?")
		args = append(args, f.Category)
	}
	if f.Assignee != "" {
		conds = append(conds, "assignee = ?")
		args = append(args, f.Assignee)
	}
	if !f.From.IsZero() {
		conds = append(conds, "created_at >= ?")
		args = append(args, f.From.UTC().Format(timeLayout))
	}
	if !f.To.IsZero() {
		conds = append(conds, "created_at <= ?")
		args = append(args, f.To.UTC().Format(timeLayout))
	}
	if f.Query != "" {
		// ESCAPE '\' : les jokers % et _ saisis par l'utilisateur sont
		// neutralisés, sinon "100%" ou "a_b" deviendraient des motifs.
		conds = append(conds, `(title LIKE ? ESCAPE '\' OR description LIKE ? ESCAPE '\')`)
		pattern := "%" + escapeLike(f.Query) + "%"
		args = append(args, pattern, pattern)
	}
	if f.Overdue {
		// SLA dépassé : priorité Haute/Critique, non résolu, créé il y a plus
		// de SLAMinutes. Le seuil est calculé côté serveur à partir de l'heure
		// UTC, comme created_at.
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(models.SLAPriorities)), ",")
		conds = append(conds, fmt.Sprintf("status <> ? AND priority IN (%s) AND created_at <= ?", placeholders))
		args = append(args, models.StatusResolu)
		for _, priority := range models.SLAPriorities {
			args = append(args, priority)
		}
		args = append(args, time.Now().UTC().Add(-time.Duration(models.SLAMinutes)*time.Minute).Format(timeLayout))
	}

	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY created_at DESC, id DESC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("liste des incidents : %w", err)
	}
	// defer + Close : la connexion retourne au pool même en cas d'erreur.
	defer rows.Close()

	// make(..., 0) et non "var list []models.Incident" : un slice nil se
	// sérialise en JSON "null", un slice vide en "[]". Le frontend veut "[]".
	list := make([]models.Incident, 0)
	for rows.Next() {
		inc, err := scanIncident(rows)
		if err != nil {
			return nil, fmt.Errorf("lecture d'une ligne : %w", err)
		}
		list = append(list, inc)
	}
	// rows.Err() est obligatoire : une erreur peut survenir pendant le parcours,
	// et rows.Next() renvoie simplement false sans la signaler.
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("parcours des incidents : %w", err)
	}
	return list, nil
}

// escapeLike neutralise les jokers SQL LIKE (\ , % et _).
func escapeLike(value string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(value)
}

// Get renvoie un incident par son id, ou ErrNotFound.
func (s *IncidentService) Get(ctx context.Context, id int64) (models.Incident, error) {
	// Requête paramétrée : le "?" est rempli par le pilote qui échappe la
	// valeur. Une concaténation ouvrirait la porte à l'injection SQL.
	row := s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM incidents WHERE id = ?`, id)

	inc, err := scanIncident(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Incident{}, ErrNotFound
	}
	if err != nil {
		return models.Incident{}, fmt.Errorf("lecture de l'incident %d : %w", id, err)
	}
	return inc, nil
}

// Create insère un incident déjà validé. La date de création est décidée ici,
// côté serveur : le client ne peut pas la falsifier.
func (s *IncidentService) Create(ctx context.Context, inc models.Incident) (models.Incident, error) {
	inc.CreatedAt = time.Now().UTC().Truncate(time.Second)

	// Un incident créé déjà résolu est horodaté immédiatement.
	var resolvedAt *time.Time
	if inc.Status == models.StatusResolu {
		t := inc.CreatedAt
		resolvedAt = &t
	}
	inc.ResolvedAt = resolvedAt

	res, err := s.db.ExecContext(ctx,
		`INSERT INTO incidents (title, description, category, priority, status, requester, assignee, created_at, resolved_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		inc.Title, inc.Description, inc.Category, inc.Priority, inc.Status,
		inc.Requester, inc.Assignee,
		inc.CreatedAt.Format(timeLayout), nullableTime(resolvedAt))
	if err != nil {
		return models.Incident{}, fmt.Errorf("création de l'incident : %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return models.Incident{}, fmt.Errorf("id du nouvel incident : %w", err)
	}
	inc.ID = id
	return inc, nil
}

// Update remplace les champs modifiables et renvoie l'incident relu en base.
// La relecture garantit un CreatedAt exact et détecte un id inexistant.
func (s *IncidentService) Update(ctx context.Context, inc models.Incident) (models.Incident, error) {
	// L'état actuel permet de gérer l'horodatage de résolution :
	//  - passage à « Résolu »  → resolved_at = maintenant ;
	//  - sortie de « Résolu »  → resolved_at remis à NULL.
	current, err := s.Get(ctx, inc.ID)
	if err != nil {
		return models.Incident{}, err
	}

	resolvedAt := current.ResolvedAt
	switch {
	case inc.Status == models.StatusResolu && current.Status != models.StatusResolu:
		now := time.Now().UTC().Truncate(time.Second)
		resolvedAt = &now
	case inc.Status != models.StatusResolu:
		resolvedAt = nil
	}

	res, err := s.db.ExecContext(ctx,
		`UPDATE incidents
		    SET title = ?, description = ?, category = ?, priority = ?, status = ?,
		        requester = ?, assignee = ?, resolved_at = ?
		  WHERE id = ?`,
		inc.Title, inc.Description, inc.Category, inc.Priority, inc.Status,
		inc.Requester, inc.Assignee, nullableTime(resolvedAt), inc.ID)
	if err != nil {
		return models.Incident{}, fmt.Errorf("modification de l'incident %d : %w", inc.ID, err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return models.Incident{}, fmt.Errorf("comptage des lignes modifiées : %w", err)
	}
	if affected == 0 {
		return models.Incident{}, ErrNotFound
	}

	return s.Get(ctx, inc.ID)
}

// UpdateStatus change uniquement le statut (bouton « Résoudre » de la liste).
// Les mêmes règles d'horodatage qu'Update s'appliquent.
func (s *IncidentService) UpdateStatus(ctx context.Context, id int64, status string) (models.Incident, error) {
	current, err := s.Get(ctx, id)
	if err != nil {
		return models.Incident{}, err
	}
	if current.Status == status {
		return current, nil
	}

	var resolvedAt *time.Time
	if status == models.StatusResolu {
		now := time.Now().UTC().Truncate(time.Second)
		resolvedAt = &now
	}

	if _, err := s.db.ExecContext(ctx,
		`UPDATE incidents SET status = ?, resolved_at = ? WHERE id = ?`,
		status, nullableTime(resolvedAt), id); err != nil {
		return models.Incident{}, fmt.Errorf("changement de statut de l'incident %d : %w", id, err)
	}

	return s.Get(ctx, id)
}

// nullableTime convertit une date optionnelle en valeur SQL (NULL ou chaîne
// RFC 3339 UTC).
func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(timeLayout)
}

// Delete supprime un incident, ou renvoie ErrNotFound s'il n'existe pas.
func (s *IncidentService) Delete(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM incidents WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("suppression de l'incident %d : %w", id, err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("comptage des lignes supprimées : %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// scanner est l'interface commune à *sql.Row et *sql.Rows : les deux savent
// Scan, ce qui permet d'écrire la lecture d'une ligne une seule fois.
type scanner interface {
	Scan(dest ...any) error
}

// scanIncident lit une ligne SQL et la convertit en models.Incident.
// L'erreur sql.ErrNoRows est laissée intacte : les appelants la testent.
func scanIncident(s scanner) (models.Incident, error) {
	var (
		inc        models.Incident
		createdAt  string
		resolvedAt sql.NullString
	)
	if err := s.Scan(&inc.ID, &inc.Title, &inc.Description, &inc.Category,
		&inc.Priority, &inc.Status, &inc.Requester, &inc.Assignee, &createdAt, &resolvedAt); err != nil {
		return models.Incident{}, err
	}

	t, err := time.Parse(timeLayout, createdAt)
	if err != nil {
		return models.Incident{}, fmt.Errorf("date de création illisible %q : %w", createdAt, err)
	}
	inc.CreatedAt = t

	if resolvedAt.Valid && resolvedAt.String != "" {
		rt, err := time.Parse(timeLayout, resolvedAt.String)
		if err != nil {
			return models.Incident{}, fmt.Errorf("date de résolution illisible %q : %w", resolvedAt.String, err)
		}
		inc.ResolvedAt = &rt
	}
	return inc, nil
}
