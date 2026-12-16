package models

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	valid := Incident{
		Title:       "Switch HS étage 2",
		Description: "Le switch ne répond plus.",
		Category:    "Réseau",
		Priority:    "Haute",
		Status:      "Ouvert",
	}

	tests := []struct {
		name      string
		mutate    func(*Incident)
		wantField string // "" = pas d'erreur attendue
	}{
		{"incident valide", func(i *Incident) {}, ""},
		{"titre vide", func(i *Incident) { i.Title = "" }, "title"},
		{"titre espaces", func(i *Incident) { i.Title = "   " }, "title"},
		{"titre trop long", func(i *Incident) { i.Title = strings.Repeat("a", MaxTitleLength+1) }, "title"},
		{"description vide", func(i *Incident) { i.Description = "" }, "description"},
		{"catégorie inconnue", func(i *Incident) { i.Category = "Pirate" }, "category"},
		{"catégorie sans accent refusée", func(i *Incident) { i.Category = "Reseau" }, "category"},
		{"priorité inconnue", func(i *Incident) { i.Priority = "Urgente" }, "priority"},
		{"statut inconnu", func(i *Incident) { i.Status = "Clos" }, "status"},
		{"statut Résolu accepté (accent)", func(i *Incident) { i.Status = "Résolu" }, ""},
		{"plusieurs erreurs à la fois", func(i *Incident) {
			i.Title = ""
			i.Category = "Autre catégorie"
		}, "title"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inc := valid
			tt.mutate(&inc)

			err := inc.Validate()
			if tt.wantField == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, attendu nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate() = nil, attendu une erreur sur %q", tt.wantField)
			}
			verrs, ok := err.(ValidationErrors)
			if !ok {
				t.Fatalf("type d'erreur %T, attendu ValidationErrors", err)
			}
			if _, found := verrs[tt.wantField]; !found {
				t.Fatalf("l'erreur %v ne mentionne pas le champ %q", verrs, tt.wantField)
			}
		})
	}
}

func TestValidateLongueurEnRunes(t *testing.T) {
	// "é" fait 2 octets mais 1 caractère : 120 caractères accentués doivent passer.
	inc := Incident{
		Title:       strings.Repeat("é", MaxTitleLength),
		Description: "ok",
		Category:    "Autre",
		Priority:    "Basse",
		Status:      "Ouvert",
	}
	if err := inc.Validate(); err != nil {
		t.Fatalf("120 caractères accentués devraient être acceptés, erreur : %v", err)
	}
}

func TestNormalize(t *testing.T) {
	inc := Incident{
		Title:       "  Titre  ",
		Description: "\tDescription \n",
		Category:    " Réseau ",
		Priority:    " Haute",
		Status:      "Ouvert ",
	}
	inc.Normalize()

	if inc.Title != "Titre" || inc.Description != "Description" {
		t.Fatalf("normalisation incorrecte : %+v", inc)
	}
	if inc.Category != "Réseau" || inc.Priority != "Haute" || inc.Status != "Ouvert" {
		t.Fatalf("valeurs des listes non nettoyées : %+v", inc)
	}
	if err := inc.Validate(); err != nil {
		t.Fatalf("après Normalize, Validate() = %v, attendu nil", err)
	}
}
