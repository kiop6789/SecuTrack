// Package handlers traduit le protocole HTTP (JSON, codes de statut) vers la
// couche services. Aucune requête SQL ici.
package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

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
}

func NewIncidentHandler(s *services.IncidentService) *IncidentHandler {
	return &IncidentHandler{service: s}
}

// List : GET /api/incidents
func (h *IncidentHandler) List(w http.ResponseWriter, r *http.Request) {
	incidents, err := h.service.List(r.Context())
	if err != nil {
		log.Printf("GET /api/incidents : %v", err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		return
	}
	writeJSON(w, http.StatusOK, incidents)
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

	created, err := h.service.Create(r.Context(), incident)
	if err != nil {
		log.Printf("POST /api/incidents : %v", err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		return
	}

	// 201 + Location : l'URL de la ressource créée, convention REST.
	w.Header().Set("Location", "/api/incidents/"+strconv.FormatInt(created.ID, 10))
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
	// L'id de l'URL fait foi : un id différent dans le corps est écrasé.
	// Sinon un client pourrait modifier une autre ressource que celle visée.
	incident.ID = id

	updated, err := h.service.Update(r.Context(), incident)
	switch {
	case errors.Is(err, services.ErrNotFound):
		writeError(w, http.StatusNotFound, "incident introuvable", nil)
	case err != nil:
		log.Printf("PUT /api/incidents/%d : %v", id, err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
	default:
		writeJSON(w, http.StatusOK, updated)
	}
}

// Delete : DELETE /api/incidents/{id}
func (h *IncidentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	err := h.service.Delete(r.Context(), id)
	switch {
	case errors.Is(err, services.ErrNotFound):
		writeError(w, http.StatusNotFound, "incident introuvable", nil)
	case err != nil:
		log.Printf("DELETE /api/incidents/%d : %v", id, err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
	default:
		w.WriteHeader(http.StatusNoContent) // 204 : succès, pas de corps
	}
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
