package handlers

import (
	"context"
	"log"
	"net/http"
	"strconv"

	"github.com/kiop6789/SecuTrack/backend/services"
)

// AuditHandler expose le journal d'audit (Admin et RSSI uniquement).
type AuditHandler struct {
	service *services.AuditService
}

func NewAuditHandler(s *services.AuditService) *AuditHandler {
	return &AuditHandler{service: s}
}

// List : GET /api/audit (paramètre optionnel limit, 200 par défaut, 500 max).
func (h *AuditHandler) List(w http.ResponseWriter, r *http.Request) {
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "limite invalide", nil)
			return
		}
		limit = n
	}

	entries, err := h.service.List(r.Context(), limit)
	if err != nil {
		log.Printf("GET /api/audit : %v", err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

// logAudit écrit une entrée sans faire échouer l'action en cours : le journal
// ne doit pas casser le service, mais une panne d'écriture est tracée.
func logAudit(audit *services.AuditService, ctx context.Context, actor, role, action, target, details string) {
	if audit == nil {
		return
	}
	if err := audit.Log(ctx, actor, role, action, target, details); err != nil {
		log.Printf("audit (%s) : %v", action, err)
	}
}

// auditFromRequest facilite l'appel depuis les handlers d'incidents : l'auteur
// vient du contexte de la session, jamais du corps de la requête.
func auditFromRequest(r *http.Request, audit *services.AuditService, action, target, details string) {
	user, ok := userFromContext(r.Context())
	if !ok {
		logAudit(audit, r.Context(), "inconnu", "-", action, target, details)
		return
	}
	logAudit(audit, r.Context(), user.Username, user.Role, action, target, details)
}
