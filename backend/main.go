// SecuTrack — serveur de suivi des incidents informatiques.
//
// Un seul binaire : il expose l'API REST JSON sous /api/ et sert les fichiers
// statiques du frontend. Front et API partagent donc la même origine, ce qui
// supprime toute configuration CORS.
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
	"github.com/kiop6789/SecuTrack/backend/handlers"
	"github.com/kiop6789/SecuTrack/backend/models"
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

	auditService := services.NewAuditService(db)
	incidentService := services.NewIncidentService(db)
	incidentHandler := handlers.NewIncidentHandler(incidentService, auditService)
	authHandler := handlers.NewAuthHandler(authService, auditService)
	auditHandler := handlers.NewAuditHandler(auditService)

	mux := http.NewServeMux()

	// Authentification : accessible sans session.
	mux.HandleFunc("POST /api/login", authHandler.Login)
	mux.HandleFunc("POST /api/logout", authHandler.Logout)
	mux.HandleFunc("GET /api/me", authHandler.Me)
	mux.HandleFunc("POST /api/me/password", authHandler.RequireAuth(authHandler.ChangePassword))

	// Listes de référence (source unique côté Go) : catégories, priorités,
	// statuts, règle SLA et techniciens assignables.
	mux.HandleFunc("GET /api/meta", authHandler.RequireAuth(incidentHandler.Meta))

	// Journal d'audit : Admin et RSSI uniquement.
	mux.HandleFunc("GET /api/audit", authHandler.RequireRole("Admin", "RSSI")(auditHandler.List))

	// Incidents : lecture pour tous les rôles authentifiés, écriture pour
	// Admin et RSSI seulement (la DSI consulte et exporte).
	mux.HandleFunc("GET /api/incidents", authHandler.RequireAuth(incidentHandler.List))
	mux.HandleFunc("POST /api/incidents", authHandler.RequireRole("Admin", "RSSI")(incidentHandler.Create))
	mux.HandleFunc("GET /api/incidents/{id}", authHandler.RequireAuth(incidentHandler.Get))
	mux.HandleFunc("PUT /api/incidents/{id}", authHandler.RequireRole("Admin", "RSSI")(incidentHandler.Update))
	mux.HandleFunc("DELETE /api/incidents/{id}", authHandler.RequireRole("Admin", "RSSI")(incidentHandler.Delete))

	// Export Excel : segment littéral "export", plus spécifique que {id}
	// dans le ServeMux de Go 1.22, donc il gagne pour /api/incidents/export.
	mux.HandleFunc("GET /api/incidents/export", authHandler.RequireAuth(incidentHandler.Export))

	// Suivi (commentaires horodatés) d'un incident.
	mux.HandleFunc("GET /api/incidents/{id}/followups", authHandler.RequireAuth(incidentHandler.ListFollowups))
	mux.HandleFunc("POST /api/incidents/{id}/followups", authHandler.RequireRole("Admin", "RSSI")(incidentHandler.AddFollowup))
	mux.HandleFunc("/api/incidents/{id}/followups", handlers.MethodNotAllowed("GET, POST"))

	// Clôture rapide d'un incident (bouton « Marquer comme résolu »).
	mux.HandleFunc("PATCH /api/incidents/{id}/status", authHandler.RequireRole("Admin", "RSSI")(incidentHandler.UpdateStatus))
	mux.HandleFunc("/api/incidents/{id}/status", handlers.MethodNotAllowed("PATCH"))

	// Ces deux motifs, sans méthode, captent tout ce que les routes ci-dessus
	// n'ont pas accepté (PATCH, DELETE sur la collection, etc.) et renvoient
	// un 405 JSON cohérent avec le reste de l'API.
	mux.HandleFunc("/api/incidents", handlers.MethodNotAllowed("GET, POST"))
	mux.HandleFunc("/api/incidents/{id}", handlers.MethodNotAllowed("GET, PUT, DELETE"))

	// Frontend statique. La page d'accueil est protégée : sans session valide,
	// redirection vers la page de connexion.
	staticFiles := http.FileServer(http.Dir(frontendDir))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if (r.URL.Path == "/" || r.URL.Path == "/index.html") && !authHandler.IsAuthenticated(r) {
			http.Redirect(w, r, "/login.html", http.StatusSeeOther)
			return
		}
		// Le journal d'audit est une page réservée à Admin et RSSI.
		if r.URL.Path == "/audit.html" {
			user, ok := authHandler.CurrentUser(r)
			if !ok {
				http.Redirect(w, r, "/login.html", http.StatusSeeOther)
				return
			}
			if !models.Contains([]string{"Admin", "RSSI"}, user.Role) {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
		}
		staticFiles.ServeHTTP(w, r)
	})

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
