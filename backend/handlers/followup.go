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

type followupRequest struct {
	Content string `json:"content"`
}

// ListFollowups : GET /api/incidents/{id}/followups
func (h *IncidentHandler) ListFollowups(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	followups, err := h.service.ListFollowups(r.Context(), id)
	switch {
	case errors.Is(err, services.ErrNotFound):
		writeError(w, http.StatusNotFound, "incident introuvable", nil)
	case err != nil:
		log.Printf("GET /api/incidents/%d/followups : %v", id, err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
	default:
		writeJSON(w, http.StatusOK, followups)
	}
}

// AddFollowup : POST /api/incidents/{id}/followups
// L'auteur du commentaire est l'utilisateur de la session, pas une donnée du
// corps de la requête.
func (h *IncidentHandler) AddFollowup(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentification requise", nil)
		return
	}

	var req followupRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "corps JSON invalide", nil)
		return
	}

	followup := models.Followup{Content: req.Content}
	followup.Normalize()
	if err := followup.Validate(); err != nil {
		var validationErrs models.ValidationErrors
		if errors.As(err, &validationErrs) {
			writeError(w, http.StatusBadRequest, "données invalides", validationErrs)
			return
		}
		writeError(w, http.StatusBadRequest, "données invalides", nil)
		return
	}

	created, err := h.service.AddFollowup(r.Context(), id, user.Username, followup.Content)
	switch {
	case errors.Is(err, services.ErrNotFound):
		writeError(w, http.StatusNotFound, "incident introuvable", nil)
	case err != nil:
		log.Printf("POST /api/incidents/%d/followups : %v", id, err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
	default:
		auditFromRequest(r, h.audit, "followup_added", strconv.FormatInt(id, 10), "")
		writeJSON(w, http.StatusCreated, created)
	}
}
