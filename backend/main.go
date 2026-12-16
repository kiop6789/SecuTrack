// SecuTrack — serveur de suivi des incidents informatiques.
//
// Un seul binaire : il expose l'API REST JSON sous /api/ et sert les fichiers
// statiques du frontend. Front et API partagent donc la même origine, ce qui
// supprime toute configuration CORS. Les routes sont assemblées dans le
// package server (testable avec httptest).
//
// Variables d'environnement (toutes optionnelles, valeurs par défaut entre parenthèses) :
//
//	PORT            port d'écoute HTTP              (8080)
//	DB_PATH         chemin du fichier SQLite        (./data/secutrack.db)
//	FRONTEND_DIR    dossier des fichiers statiques  (../frontend)
//	ADMIN_PASSWORD  mot de passe initial « admin »  (admin1234)
//	RSSI_PASSWORD   mot de passe initial « rssi »   (rssi1234)
//	DSI_PASSWORD    mot de passe initial « dsi »    (dsi12345)
//
// Les trois mots de passe ne servent qu'au premier démarrage (table users vide) ;
// ensuite ils sont hachés (bcrypt) dans la base.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/kiop6789/SecuTrack/backend/database"
	"github.com/kiop6789/SecuTrack/backend/server"
	"github.com/kiop6789/SecuTrack/backend/services"
)

func main() {
	port := envOr("PORT", "8080")
	dbPath := envOr("DB_PATH", "./data/secutrack.db")
	frontendDir := envOr("FRONTEND_DIR", "../frontend")

	db, err := database.Open(dbPath)
	if err != nil {
		log.Fatalf("base de données : %v", err)
	}
	defer db.Close()

	// Comptes initiaux : créés uniquement si la table users est vide.
	authService := services.NewAuthService(db)
	seedCtx, cancelSeed := context.WithTimeout(context.Background(), 10*time.Second)
	created, err := authService.SeedUsers(seedCtx,
		envOr("ADMIN_PASSWORD", "admin1234"),
		envOr("RSSI_PASSWORD", "rssi1234"),
		envOr("DSI_PASSWORD", "dsi12345"))
	cancelSeed()
	if err != nil {
		log.Fatalf("création des comptes : %v", err)
	}
	if created {
		log.Printf("comptes initiaux créés : admin (Admin), rssi (RSSI), dsi (DSI) — " +
			"mots de passe configurables via ADMIN_PASSWORD, RSSI_PASSWORD, DSI_PASSWORD")
	}

	handler := server.New(db, frontendDir)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           logRequests(handler),
		ReadHeaderTimeout: 5 * time.Second, // limite les connexions lentes
	}

	log.Printf("SecuTrack écoute sur http://localhost:%s (base : %s, frontend : %s)",
		port, dbPath, frontendDir)

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serveur HTTP : %v", err)
	}
}

// envOr lit une variable d'environnement avec valeur par défaut.
// Pas de fichier .env chargé par le programme : .env.example documente les
// variables, et l'application démarre sans configuration.
func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// logRequests trace chaque requête : méthode, chemin, code et durée.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status,
			time.Since(start).Round(time.Millisecond))
	})
}

// statusRecorder mémorise le code de statut écrit par le handler.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
