// Package models décrit les objets métier de SecuTrack et leurs règles de validation.
package models

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Listes fermées : les valeurs sont stockées telles quelles, accents compris.
// Le backend et l'interface web utilisent exactement ces chaînes.
var (
	Categories = []string{"Réseau", "Matériel", "Compte", "Application", "Sécurité", "Autre"}
	Priorities = []string{"Basse", "Moyenne", "Haute", "Critique"}
	Statuses   = []string{"Ouvert", "En cours", "Résolu"}
)

// Longueurs maximales (comptées en caractères, pas en octets : "Réseau" = 6).
const (
	MaxTitleLength       = 120
	MaxDescriptionLength = 2000
	MaxNameLength        = 120 // demandeur et technicien assigné
)

// StatusResolu est le statut final : passer à ce statut horodate la
// résolution (champ resolvedAt), ce qui permet de calculer le MTTR.
const StatusResolu = "Résolu"

// SLAMinutes et SLAPriorities définissent le délai cible : un incident en
// priorité Haute ou Critique doit être résolu en 60 minutes. Exposés par
// /api/meta pour que le frontend n'ait pas de copie de cette règle.
const SLAMinutes = 60

var SLAPriorities = []string{"Haute", "Critique"}

// Incident est un incident informatique suivi par l'équipe.
// Les tags `json` définissent les noms de champs échangés avec le frontend.
type Incident struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	Priority    string    `json:"priority"`
	Status      string    `json:"status"`
	Requester   string    `json:"requester"` // demandeur (personne qui signale)
	Assignee    string    `json:"assignee"`  // technicien assigné (texte libre)
	CreatedAt   time.Time `json:"createdAt"`
	// ResolvedAt vaut nil tant que l'incident n'est pas résolu (null en JSON).
	ResolvedAt *time.Time `json:"resolvedAt"`
}

// ValidationErrors associe un champ à un message lisible.
// Il implémente error : un handler peut donc le renvoyer en 400 après un
// type switch, et il se sérialise directement en JSON détaillé.
type ValidationErrors map[string]string

func (v ValidationErrors) Error() string {
	parts := make([]string, 0, len(v))
	for field, msg := range v {
		parts = append(parts, field+": "+msg)
	}
	sort.Strings(parts) // message d'erreur stable, utile pour les tests
	return strings.Join(parts, "; ")
}

// Normalize retire les espaces superflus saisis par l'utilisateur.
// À appeler avant Validate : "  Réseau " devient "Réseau" et redevient valide.
func (in *Incident) Normalize() {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.Category = strings.TrimSpace(in.Category)
	in.Priority = strings.TrimSpace(in.Priority)
	in.Status = strings.TrimSpace(in.Status)
	in.Requester = strings.TrimSpace(in.Requester)
	in.Assignee = strings.TrimSpace(in.Assignee)
}

// Validate vérifie les champs obligatoires et l'appartenance aux listes fermées.
func (in *Incident) Validate() error {
	errs := ValidationErrors{}

	// TrimSpace dans Validate (et pas seulement dans Normalize) : la validation
	// doit refuser un titre fait d'espaces même si l'appelant a oublié d'appeler
	// Normalize. Validate reste sans effet de bord : c'est Normalize qui nettoie.
	switch {
	case strings.TrimSpace(in.Title) == "":
		errs["title"] = "obligatoire"
	case utf8.RuneCountInString(in.Title) > MaxTitleLength:
		errs["title"] = fmt.Sprintf("%d caractères maximum", MaxTitleLength)
	}

	switch {
	case strings.TrimSpace(in.Description) == "":
		errs["description"] = "obligatoire"
	case utf8.RuneCountInString(in.Description) > MaxDescriptionLength:
		errs["description"] = fmt.Sprintf("%d caractères maximum", MaxDescriptionLength)
	}

	if !Contains(Categories, in.Category) {
		errs["category"] = "valeur autorisée : " + strings.Join(Categories, ", ")
	}
	if !Contains(Priorities, in.Priority) {
		errs["priority"] = "valeur autorisée : " + strings.Join(Priorities, ", ")
	}
	if !Contains(Statuses, in.Status) {
		errs["status"] = "valeur autorisée : " + strings.Join(Statuses, ", ")
	}

	// Demandeur et technicien sont facultatifs, mais bornés.
	if utf8.RuneCountInString(in.Requester) > MaxNameLength {
		errs["requester"] = fmt.Sprintf("%d caractères maximum", MaxNameLength)
	}
	if utf8.RuneCountInString(in.Assignee) > MaxNameLength {
		errs["assignee"] = fmt.Sprintf("%d caractères maximum", MaxNameLength)
	}

	if len(errs) > 0 {
		return errs
	}
	return nil
}

// Contains indique si value appartient à une liste fermée. Exposé car les
// handlers l'utilisent aussi pour valider les filtres de la liste.
func Contains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}
