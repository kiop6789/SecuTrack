// Package server assemble le handler HTTP de SecuTrack : API REST, contrôle
// des rôles et fichiers statiques du frontend. Séparé de main pour être testé
// avec net/http/httptest.
package server

import (
	"database/sql"
	"net/http"

	"github.com/kiop6789/SecuTrack/backend/handlers"
	"github.com/kiop6789/SecuTrack/backend/models"
	"github.com/kiop6789/SecuTrack/backend/services"
)

// New construit le handler complet de l'application.
func New(db *sql.DB, frontendDir string) http.Handler {
	authService := services.NewAuthService(db)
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

	// Frontend statique. La page d'accueil et le journal sont protégés.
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

	return mux
}
