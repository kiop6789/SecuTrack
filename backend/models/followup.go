package models

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Followup est un commentaire de suivi, horodaté, rattaché à un incident.
// C'est l'équivalent du « suivi » d'un ticket GLPI : qui a écrit quoi, quand.
type Followup struct {
	ID         int64     `json:"id"`
	IncidentID int64     `json:"incidentId"`
	Author     string    `json:"author"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Normalize retire les espaces superflus du commentaire.
func (f *Followup) Normalize() {
	f.Content = strings.TrimSpace(f.Content)
}

// Validate vérifie que le commentaire est non vide et borné.
func (f *Followup) Validate() error {
	errs := ValidationErrors{}

	switch {
	case strings.TrimSpace(f.Content) == "":
		errs["content"] = "obligatoire"
	case utf8.RuneCountInString(f.Content) > MaxDescriptionLength:
		errs["content"] = fmt.Sprintf("%d caractères maximum", MaxDescriptionLength)
	}

	if len(errs) > 0 {
		return errs
	}
	return nil
}
