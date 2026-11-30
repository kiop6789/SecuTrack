// SecuTrack — serveur de suivi des incidents informatiques.
//
// Version de contrôle (étape 2.1) : elle ouvre la base, applique le schéma et
// affiche le nombre d'incidents. Le serveur HTTP arrive à l'étape 2.3.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/kiop6789/SecuTrack/backend/database"
)

const defaultDBPath = "./data/secutrack.db"

func main() {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = defaultDBPath
	}

	db, err := database.Open(dbPath)
	if err != nil {
		log.Fatalf("base de données : %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM incidents").Scan(&count); err != nil {
		log.Fatalf("lecture de la table incidents : %v", err)
	}

	fmt.Printf("Base SQLite prête : %s (%d incident(s) enregistré(s))\n", dbPath, count)
}
