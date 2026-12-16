package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/kiop6789/SecuTrack/backend/models"
)

// Export : GET /api/incidents/export
//
// Exporte en vrai classeur .xlsx (OOXML) la liste des incidents, en
// respectant les mêmes filtres que GET /api/incidents.
//
// Le fichier est construit en mémoire puis envoyé avec un en-tête
// Content-Disposition : le navigateur le télécharge, rien n'est écrit sur le
// disque du serveur.
func (h *IncidentHandler) Export(w http.ResponseWriter, r *http.Request) {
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
		log.Printf("GET /api/incidents/export : %v", err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		return
	}

	buf, err := buildWorkbook(incidents)
	if err != nil {
		log.Printf("construction du classeur Excel : %v", err)
		writeError(w, http.StatusInternalServerError, "erreur interne", nil)
		return
	}

	filename := "secutrack-incidents-" + time.Now().Format("2006-01-02") + ".xlsx"
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	auditFromRequest(r, h.audit, "export_excel", "incidents", fmt.Sprintf("%d incident(s)", len(incidents)))
	w.WriteHeader(http.StatusOK)

	if _, err := w.Write(buf.Bytes()); err != nil {
		log.Printf("envoi du fichier Excel : %v", err)
	}
}

// buildWorkbook construit le classeur en mémoire : en-têtes en gras, largeur
// des colonnes, une ligne par incident.
func buildWorkbook(incidents []models.Incident) (*bytes.Buffer, error) {
	file := excelize.NewFile()
	defer func() { _ = file.Close() }()

	const sheet = "Incidents"
	if err := file.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}

	headerStyle, err := file.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, err
	}

	headers := []string{"ID", "Titre", "Description", "Catégorie", "Priorité", "Statut", "Créé le (UTC)"}
	for i, header := range headers {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return nil, err
		}
		if err := file.SetCellValue(sheet, cell, header); err != nil {
			return nil, err
		}
	}
	if err := file.SetCellStyle(sheet, "A1", "G1", headerStyle); err != nil {
		return nil, err
	}

	widths := []float64{6, 38, 60, 16, 12, 12, 22}
	for i, width := range widths {
		col, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, err
		}
		if err := file.SetColWidth(sheet, col, col, width); err != nil {
			return nil, err
		}
	}

	for i, incident := range incidents {
		row := i + 2
		values := []any{
			incident.ID,
			incident.Title,
			incident.Description,
			incident.Category,
			incident.Priority,
			incident.Status,
			incident.CreatedAt.UTC().Format(time.RFC3339),
		}
		for j, value := range values {
			cell, err := excelize.CoordinatesToCellName(j+1, row)
			if err != nil {
				return nil, err
			}
			if err := file.SetCellValue(sheet, cell, value); err != nil {
				return nil, err
			}
		}
	}

	return file.WriteToBuffer()
}
