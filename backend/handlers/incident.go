// Package handlers traduit le protocole HTTP (JSON, codes de statut) vers la
// couche services. Aucune requête SQL ici.
package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kiop6789/SecuTrack/backend/models"
	"github.com/kiop6789/SecuTrack/backend/services"
)

const maxBodyBytes = 1 << 20 // 1 Mio : garde-fou contre un corps démesuré

// ErrorResponse est le corps JSON de toutes les erreurs de l'API.
// Un seul format => le frontend n'a qu'un seul cas à traiter.
type ErrorResponse struct {
	Error   string            `json:"error"`
	Details map[string]string `json:"details,omitempty"`
}

// IncidentHandler regroupe les handlers des cinq routes.
type IncidentHandler struct {
	service *services.IncidentService
	audit   *services.AuditService
}

func NewIncidentHandler(s *services.IncidentService, audit *services.AuditService) *IncidentHandler {
	return &IncidentHandler{service: s, audit: audit}
}

// List : GET /api/incidents (filtres optionnels : status, priority, category,
// from, to, q)
func (h *IncidentHandler) List(w http.ResponseWriter, r *http.Request) {
	filter, err := parseListFilter(r)
	if err != nil {
		var validationErrs models.ValidationErrors
		if errors.As(err, &validationErrs) {
			writeError(w, http.StatusBadRequest, "filtres invalides", validationErrs)
			return
		}
		writeError(w, http.StatusBadRequest, "filtres invalides", nil)
		return
	}

	incidents, err := h.service.List(r.Context(), filter)
	if err != nil {
		log.Printf("GET /api/incidents : %v", err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		return
	}
	writeJSON(w, http.StatusOK, incidents)
}

// parseListFilter lit les paramètres de requête de GET /api/incidents.
// Renvoie models.ValidationErrors si une valeur est hors liste ou une date
// illisible : le handler la traduit en 400 avec le détail par paramètre.
func parseListFilter(r *http.Request) (services.ListFilter, error) {
	q := r.URL.Query()
	var f services.ListFilter
	errs := models.ValidationErrors{}

	f.Status = q.Get("status")
	if f.Status != "" && !models.Contains(models.Statuses, f.Status) {
		errs["status"] = "valeur autorisée : " + strings.Join(models.Statuses, ", ")
	}
	f.Priority = q.Get("priority")
	if f.Priority != "" && !models.Contains(models.Priorities, f.Priority) {
		errs["priority"] = "valeur autorisée : " + strings.Join(models.Priorities, ", ")
	}
	f.Category = q.Get("category")
	if f.Category != "" && !models.Contains(models.Categories, f.Category) {
		errs["category"] = "valeur autorisée : " + strings.Join(models.Categories, ", ")
	}

	// Un assigné inconnu n'est pas une erreur de filtre : il renvoie simplement
	// une liste vide. La validation du technicien se fait à l'écriture.
	f.Assignee = strings.TrimSpace(q.Get("assignee"))

	if v := q.Get("overdue"); v != "" {
		switch v {
		case "1", "true":
			f.Overdue = true
		default:
			errs["overdue"] = "valeur attendue : 1"
		}
	}

	if v := q.Get("from"); v != "" {
		t, err := parseFilterDate(v, false)
		if err != nil {
			errs["from"] = "date invalide (AAAA-MM-JJ ou RFC 3339)"
		} else {
			f.From = t
		}
	}
	if v := q.Get("to"); v != "" {
		t, err := parseFilterDate(v, true)
		if err != nil {
			errs["to"] = "date invalide (AAAA-MM-JJ ou RFC 3339)"
		} else {
			f.To = t
		}
	}
	if !f.From.IsZero() && !f.To.IsZero() && f.From.After(f.To) {
		errs["from"] = "la date de début doit précéder la date de fin"
	}

	f.Query = strings.TrimSpace(q.Get("q"))

	if len(errs) > 0 {
		return f, errs
	}
	return f, nil
}

// parseFilterDate accepte une date seule (AAAA-MM-JJ, interprétée dans le
// fuseau local du serveur) ou un instant RFC 3339. endOfDay transforme une
// date seule en 23:59:59 pour que la borne "to" inclue toute la journée.
func parseFilterDate(raw string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	t, err := time.ParseInLocation("2006-01-02", raw, time.Local)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDay {
		t = t.Add(24*time.Hour - time.Second)
	}
	return t, nil
}

// Get : GET /api/incidents/{id}
func (h *IncidentHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	incident, err := h.service.Get(r.Context(), id)
	switch {
	case errors.Is(err, services.ErrNotFound):
		writeError(w, http.StatusNotFound, "incident introuvable", nil)
	case err != nil:
		log.Printf("GET /api/incidents/%d : %v", id, err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
	default:
		writeJSON(w, http.StatusOK, incident)
	}
}

// Create : POST /api/incidents
func (h *IncidentHandler) Create(w http.ResponseWriter, r *http.Request) {
	incident, ok := decodeAndValidate(w, r)
	if !ok {
		return
	}
	if !h.assigneeValid(w, r, incident.Assignee) {
		return
	}

	created, err := h.service.Create(r.Context(), incident)
	if err != nil {
		log.Printf("POST /api/incidents : %v", err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		return
	}

	// 201 + Location : l'URL de la ressource créée, convention REST.
	w.Header().Set("Location", "/api/incidents/"+strconv.FormatInt(created.ID, 10))
	auditFromRequest(r, h.audit, "incident_created", strconv.FormatInt(created.ID, 10), created.Title)
	writeJSON(w, http.StatusCreated, created)
}

// Update : PUT /api/incidents/{id}
func (h *IncidentHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	incident, ok := decodeAndValidate(w, r)
	if !ok {
		return
	}
	if !h.assigneeValid(w, r, incident.Assignee) {
		return
	}
	// L'id de l'URL fait foi : un id différent dans le corps est écrasé.
	// Sinon un client pourrait modifier une autre ressource que celle visée.
	incident.ID = id

	before, _ := h.service.Get(r.Context(), id)
	updated, err := h.service.Update(r.Context(), incident)
	switch {
	case errors.Is(err, services.ErrNotFound):
		writeError(w, http.StatusNotFound, "incident introuvable", nil)
	case err != nil:
		log.Printf("PUT /api/incidents/%d : %v", id, err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
	default:
		auditFromRequest(r, h.audit, "incident_updated", strconv.FormatInt(id, 10),
			fmt.Sprintf("statut %s → %s ; priorité %s → %s",
				before.Status, updated.Status, before.Priority, updated.Priority))
		writeJSON(w, http.StatusOK, updated)
	}
}

// Delete : DELETE /api/incidents/{id}
func (h *IncidentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	before, _ := h.service.Get(r.Context(), id)
	err := h.service.Delete(r.Context(), id)
	switch {
	case errors.Is(err, services.ErrNotFound):
		writeError(w, http.StatusNotFound, "incident introuvable", nil)
	case err != nil:
		log.Printf("DELETE /api/incidents/%d : %v", id, err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
	default:
		auditFromRequest(r, h.audit, "incident_deleted", strconv.FormatInt(id, 10), before.Title)
		w.WriteHeader(http.StatusNoContent) // 204 : succès, pas de corps
	}
}

type statusRequest struct {
	Status string `json:"status"`
}

// UpdateStatus : PATCH /api/incidents/{id}/status
// Permet la clôture rapide depuis la liste (« Marquer comme résolu ») sans
// ouvrir le formulaire complet. Le corps est {"status":"Résolu"}.
func (h *IncidentHandler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	var req statusRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "corps JSON invalide", nil)
		return
	}

	req.Status = strings.TrimSpace(req.Status)
	if !models.Contains(models.Statuses, req.Status) {
		writeError(w, http.StatusBadRequest, "données invalides",
			models.ValidationErrors{"status": "valeur autorisée : " + strings.Join(models.Statuses, ", ")})
		return
	}

	before, _ := h.service.Get(r.Context(), id)
	updated, err := h.service.UpdateStatus(r.Context(), id, req.Status)
	switch {
	case errors.Is(err, services.ErrNotFound):
		writeError(w, http.StatusNotFound, "incident introuvable", nil)
	case err != nil:
		log.Printf("PATCH /api/incidents/%d/status : %v", id, err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
	default:
		auditFromRequest(r, h.audit, "incident_status_changed", strconv.FormatInt(id, 10),
			fmt.Sprintf("statut %s → %s", before.Status, updated.Status))
		writeJSON(w, http.StatusOK, updated)
	}
}

// Meta : GET /api/meta — listes de référence fournies par le backend.
// C'est la source unique : le frontend n'a plus de copie des catégories,
// priorités, statuts, ni de la règle SLA.
func (h *IncidentHandler) Meta(w http.ResponseWriter, r *http.Request) {
	assignees, err := h.service.AssignableUsernames(r.Context())
	if err != nil {
		log.Printf("GET /api/meta : %v", err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"categories":    models.Categories,
		"priorities":    models.Priorities,
		"statuses":      models.Statuses,
		"slaPriorities": models.SLAPriorities,
		"slaMinutes":    models.SLAMinutes,
		"assignees":     assignees,
	})
}

// assigneeValid vérifie que le technicien assigné est un compte Admin ou RSSI.
// Renvoie false quand une réponse 400/500 a déjà été écrite.
func (h *IncidentHandler) assigneeValid(w http.ResponseWriter, r *http.Request, assignee string) bool {
	if assignee == "" {
		return true
	}

	ok, err := h.service.IsAssignable(r.Context(), assignee)
	if err != nil {
		log.Printf("vérification du technicien : %v", err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		return false
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "données invalides",
			models.ValidationErrors{"assignee": "compte inconnu (Admin ou RSSI attendu)"})
		return false
	}
	return true
}

// MethodNotAllowed renvoie un 405 JSON avec l'en-tête Allow.
// Go 1.22 sait produire un 405 tout seul, mais en texte brut : on préfère
// garder un corps JSON unique pour toute l'API.
func MethodNotAllowed(allowed string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allowed)
		writeError(w, http.StatusMethodNotAllowed, "méthode non autorisée", nil)
	}
}

// parseID lit l'id dans le chemin et répond 400 s'il est invalide.
// Renvoie ok=false quand la réponse d'erreur a déjà été écrite.
func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := r.PathValue("id") // rempli par le ServeMux de Go 1.22+ pour {id}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "identifiant invalide", nil)
		return 0, false
	}
	return id, true
}

// decodeAndValidate lit le corps JSON, normalise puis valide l'incident.
// Renvoie ok=false quand une réponse 400 JSON a déjà été écrite.
func decodeAndValidate(w http.ResponseWriter, r *http.Request) (models.Incident, bool) {
	var incident models.Incident

	// MaxBytesReader coupe la lecture au-delà de 1 Mio.
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err := dec.Decode(&incident); err != nil {
		writeError(w, http.StatusBadRequest, "corps JSON invalide", nil)
		return models.Incident{}, false
	}

	incident.Normalize()
	if err := incident.Validate(); err != nil {
		var validationErrs models.ValidationErrors
		if errors.As(err, &validationErrs) {
			writeError(w, http.StatusBadRequest, "données invalides", validationErrs)
			return models.Incident{}, false
		}
		writeError(w, http.StatusBadRequest, "données invalides", nil)
		return models.Incident{}, false
	}
	return incident, true
}

// writeJSON écrit un corps JSON avec le bon Content-Type.
// nil => pas de corps (utile pour 204).
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		// Le statut est déjà envoyé : on ne peut plus répondre, on trace.
		log.Printf("écriture de la réponse JSON : %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string, details map[string]string) {
	writeJSON(w, status, ErrorResponse{Error: message, Details: details})
}
