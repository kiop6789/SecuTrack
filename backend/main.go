// SecuTrack — serveur de suivi des incidents informatiques.
//
// Un seul binaire : il expose l'API REST JSON sous /api/ et sert les fichiers
// statiques du frontend. Front et API partagent donc la même origine, ce qui
// supprime toute configuration CORS.
//
// Variables d'environnement (toutes optionnelles, valeurs par défaut entre parenthèses) :
//
//	PORT          port d'écoute HTTP              (8080)
//	DB_PATH       chemin du fichier SQLite        (./data/secutrack.db)
//	FRONTEND_DIR  dossier des fichiers statiques  (../frontend)
package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/kiop6789/SecuTrack/backend/database"
	"github.com/kiop6789/SecuTrack/backend/handlers"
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

	incidentService := services.NewIncidentService(db)
	incidentHandler := handlers.NewIncidentHandler(incidentService)

	mux := http.NewServeMux()

	// Routes de l'API. La syntaxe "METHODE /chemin/{parametre}" existe depuis
	// Go 1.22 : ServeMux filtre lui-même la méthode et extrait {id}.
	mux.HandleFunc("GET /api/incidents", incidentHandler.List)
	mux.HandleFunc("POST /api/incidents", incidentHandler.Create)
	mux.HandleFunc("GET /api/incidents/{id}", incidentHandler.Get)
	mux.HandleFunc("PUT /api/incidents/{id}", incidentHandler.Update)
	mux.HandleFunc("DELETE /api/incidents/{id}", incidentHandler.Delete)

	// Ces deux motifs, sans méthode, captent tout ce que les routes ci-dessus
	// n'ont pas accepté (PATCH, DELETE sur la collection, etc.) et renvoient
	// un 405 JSON cohérent avec le reste de l'API.
	mux.HandleFunc("/api/incidents", handlers.MethodNotAllowed("GET, POST"))
	mux.HandleFunc("/api/incidents/{id}", handlers.MethodNotAllowed("GET, PUT, DELETE"))

	// Frontend statique : "/" est un motif préfixe, il capte tout le reste.
	mux.Handle("/", http.FileServer(http.Dir(frontendDir)))

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 5 * time.Second, // limite les connexions lentes
	}

	log.Printf("SecuTrack écoute sur http://localhost:%s (base : %s, frontend : %s)",
		port, dbPath, frontendDir)

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
// Indispensable pour diagnostiquer un 500 en direct pendant les tests.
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
