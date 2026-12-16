package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiop6789/SecuTrack/backend/database"
	"github.com/kiop6789/SecuTrack/backend/server"
	"github.com/kiop6789/SecuTrack/backend/services"
)

// client est un client HTTP avec son propre pot à cookies (une session).
type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T, base string) *client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar : %v", err)
	}
	return &client{t: t, base: base, http: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, payload any) (int, []byte) {
	c.t.Helper()

	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			c.t.Fatalf("encodage JSON : %v", err)
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		c.t.Fatalf("requête %s %s : %v", method, path, err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s : %v", method, path, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatalf("lecture de la réponse : %v", err)
	}
	return resp.StatusCode, data
}

func (c *client) login(username, password string) {
	c.t.Helper()
	code, body := c.do(http.MethodPost, "/api/login", map[string]string{
		"username": username, "password": password,
	})
	if code != http.StatusOK {
		c.t.Fatalf("login %s : HTTP %d (%s)", username, code, body)
	}
}

// newTestServer monte une base SQLite temporaire, crée les trois comptes et
// démarre le handler complet (routes + middlewares) derrière httptest.
func newTestServer(t *testing.T) string {
	t.Helper()

	db, err := database.Open(filepath.Join(t.TempDir(), "integration.db"))
	if err != nil {
		t.Fatalf("ouverture de la base : %v", err)
	}
	t.Cleanup(func() { db.Close() })

	auth := services.NewAuthService(db)
	if _, err := auth.SeedUsers(context.Background(), "admin1234", "rssi1234", "dsi12345"); err != nil {
		t.Fatalf("SeedUsers : %v", err)
	}

	ts := httptest.NewServer(server.New(db, filepath.Join("..", "..", "frontend")))
	t.Cleanup(ts.Close)

	return ts.URL
}

type incidentResponse struct {
	ID         int64   `json:"id"`
	Title      string  `json:"title"`
	Requester  string  `json:"requester"`
	Assignee   string  `json:"assignee"`
	Status     string  `json:"status"`
	ResolvedAt *string `json:"resolvedAt"`
}

func validPayload() map[string]any {
	return map[string]any{
		"title":       "Incident de test",
		"description": "Créé par un test d'intégration.",
		"category":    "Autre",
		"priority":    "Basse",
		"status":      "Ouvert",
	}
}

func TestRoutesProtegeesSansSession(t *testing.T) {
	base := newTestServer(t)
	anon := newClient(t, base)

	for _, path := range []string{"/api/incidents", "/api/meta", "/api/audit", "/api/me"} {
		if code, _ := anon.do(http.MethodGet, path, nil); code != http.StatusUnauthorized {
			t.Fatalf("GET %s sans session = %d, attendu 401", path, code)
		}
	}

	// La page d'accueil redirige vers /login.html (sans suivre la redirection).
	noFollow := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := noFollow.Get(base + "/")
	if err != nil {
		t.Fatalf("GET / : %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("GET / sans session = %d, attendu 303", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "/login.html" {
		t.Fatalf("redirection vers %q, attendu /login.html", loc)
	}
}

// TestDSIInterditEcritureEtAudit est le test réclamé par le formateur : la DSI
// reçoit 403 dès qu'elle tente d'écrire ou de lire le journal d'audit.
func TestDSIInterditEcritureEtAudit(t *testing.T) {
	base := newTestServer(t)

	admin := newClient(t, base)
	admin.login("admin", "admin1234")

	code, body := admin.do(http.MethodPost, "/api/incidents", validPayload())
	if code != http.StatusCreated {
		t.Fatalf("création admin = %d (%s)", code, body)
	}
	var incident incidentResponse
	if err := json.Unmarshal(body, &incident); err != nil {
		t.Fatalf("décodage incident : %v", err)
	}

	dsi := newClient(t, base)
	dsi.login("dsi", "dsi12345")

	if code, _ := dsi.do(http.MethodGet, "/api/incidents", nil); code != http.StatusOK {
		t.Fatalf("lecture DSI = %d, attendu 200", code)
	}

	cases := []struct {
		method  string
		path    string
		payload any
	}{
		{http.MethodPost, "/api/incidents", validPayload()},
		{http.MethodPut, fmt.Sprintf("/api/incidents/%d", incident.ID), validPayload()},
		{http.MethodDelete, fmt.Sprintf("/api/incidents/%d", incident.ID), nil},
		{http.MethodPatch, fmt.Sprintf("/api/incidents/%d/status", incident.ID), map[string]any{"status": "Résolu"}},
		{http.MethodPost, fmt.Sprintf("/api/incidents/%d/followups", incident.ID), map[string]any{"content": "interdit"}},
		{http.MethodGet, "/api/audit", nil},
	}

	for _, tc := range cases {
		if code, body := dsi.do(tc.method, tc.path, tc.payload); code != http.StatusForbidden {
			t.Fatalf("DSI %s %s = %d, attendu 403 (%s)", tc.method, tc.path, code, body)
		}
	}

	// L'admin, lui, peut supprimer l'incident.
	if code, body := admin.do(http.MethodDelete, fmt.Sprintf("/api/incidents/%d", incident.ID), nil); code != http.StatusNoContent {
		t.Fatalf("suppression admin = %d, attendu 204 (%s)", code, body)
	}
}

func TestParcoursAdminExportEtAudit(t *testing.T) {
	base := newTestServer(t)
	admin := newClient(t, base)
	admin.login("admin", "admin1234")

	payload := validPayload()
	payload["assignee"] = "rssi"
	payload["requester"] = "jdupont"

	code, body := admin.do(http.MethodPost, "/api/incidents", payload)
	if code != http.StatusCreated {
		t.Fatalf("création = %d (%s)", code, body)
	}
	var incident incidentResponse
	if err := json.Unmarshal(body, &incident); err != nil {
		t.Fatalf("décodage incident : %v", err)
	}
	if incident.Assignee != "rssi" || incident.Requester != "jdupont" {
		t.Fatalf("demandeur/assigné non enregistrés : %+v", incident)
	}

	// Clôture rapide.
	code, body = admin.do(http.MethodPatch, fmt.Sprintf("/api/incidents/%d/status", incident.ID),
		map[string]any{"status": "Résolu"})
	if code != http.StatusOK {
		t.Fatalf("PATCH statut = %d (%s)", code, body)
	}
	if err := json.Unmarshal(body, &incident); err != nil {
		t.Fatalf("décodage incident : %v", err)
	}
	if incident.ResolvedAt == nil {
		t.Fatal("resolvedAt doit être renseigné après passage à Résolu")
	}

	// Suivi.
	code, body = admin.do(http.MethodPost, fmt.Sprintf("/api/incidents/%d/followups", incident.ID),
		map[string]any{"content": "Diagnostic fait, en attente de pièce."})
	if code != http.StatusCreated {
		t.Fatalf("ajout de suivi = %d (%s)", code, body)
	}
	code, body = admin.do(http.MethodGet, fmt.Sprintf("/api/incidents/%d/followups", incident.ID), nil)
	if code != http.StatusOK || !strings.Contains(string(body), "Diagnostic fait") {
		t.Fatalf("suivi non relu : %d (%s)", code, body)
	}

	// Export Excel : un vrai fichier ZIP (magic bytes "PK").
	code, body = admin.do(http.MethodGet, "/api/incidents/export", nil)
	if code != http.StatusOK {
		t.Fatalf("export = %d", code)
	}
	if len(body) < 1000 || !bytes.HasPrefix(body, []byte("PK")) {
		t.Fatalf("export non xlsx : %d octets, début %q", len(body), body[:min(8, len(body))])
	}

	// Journal d'audit : les actions du parcours doivent être présentes.
	code, body = admin.do(http.MethodGet, "/api/audit", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /api/audit = %d", code)
	}
	for _, action := range []string{
		"login_success", "incident_created", "incident_status_changed", "followup_added", "export_excel",
	} {
		if !strings.Contains(string(body), action) {
			t.Fatalf("journal d'audit sans action %q", action)
		}
	}

	// Un assigné qui n'est pas un compte Admin/RSSI est refusé.
	invalid := validPayload()
	invalid["assignee"] = "inconnu"
	if code, _ := admin.do(http.MethodPost, "/api/incidents", invalid); code != http.StatusBadRequest {
		t.Fatalf("assigné inconnu = %d, attendu 400", code)
	}
}

func TestForceBrute(t *testing.T) {
	base := newTestServer(t)
	c := newClient(t, base)

	for i := 0; i < 5; i++ {
		code, _ := c.do(http.MethodPost, "/api/login", map[string]string{
			"username": "admin", "password": "faux",
		})
		if code != http.StatusUnauthorized {
			t.Fatalf("tentative %d = %d, attendu 401", i+1, code)
		}
	}

	code, _ := c.do(http.MethodPost, "/api/login", map[string]string{
		"username": "admin", "password": "admin1234",
	})
	if code != http.StatusTooManyRequests {
		t.Fatalf("après 5 échecs, tentative = %d, attendu 429", code)
	}
}
