package handlers

import (
	"bytes"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/kiop6789/SecuTrack/backend/models"
)

func TestBuildWorkbook(t *testing.T) {
	incidents := []models.Incident{
		{
			ID: 1, Title: "Switch HS", Description: "Le switch ne répond plus.",
			Category: "Réseau", Priority: "Haute", Status: "Ouvert",
			CreatedAt: time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC),
		},
		{
			ID: 2, Title: "Compte bloqué", Description: "Utilisateur verrouillé.",
			Category: "Compte", Priority: "Moyenne", Status: "Résolu",
			CreatedAt: time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC),
		},
	}

	buf, err := buildWorkbook(incidents)
	if err != nil {
		t.Fatalf("buildWorkbook : %v", err)
	}
	if buf.Len() == 0 {
		t.Fatal("le classeur généré est vide")
	}

	// Relecture du .xlsx : un fichier illisible ne serait pas détecté par
	// la simple capture du statut HTTP.
	file, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("classeur .xlsx illisible : %v", err)
	}
	defer file.Close()

	rows, err := file.GetRows("Incidents")
	if err != nil {
		t.Fatalf("lecture de la feuille Incidents : %v", err)
	}
	if len(rows) != len(incidents)+1 {
		t.Fatalf("%d lignes, attendu %d (1 en-tête + %d incidents)", len(rows), len(incidents)+1, len(incidents))
	}
	if rows[0][0] != "ID" || rows[0][1] != "Titre" || rows[0][6] != "Créé le (UTC)" {
		t.Fatalf("en-têtes inattendus : %v", rows[0])
	}
	if rows[1][1] != "Switch HS" || rows[1][3] != "Réseau" || rows[1][5] != "Ouvert" {
		t.Fatalf("ligne 1 inattendue : %v", rows[1])
	}
	if rows[2][5] != "Résolu" {
		t.Fatalf("accents perdus dans le classeur : %q", rows[2][5])
	}
}
