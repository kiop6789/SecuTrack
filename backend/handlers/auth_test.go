package handlers

import (
	"net/http"
	"testing"
)

func TestLoginLimiter(t *testing.T) {
	l := newLoginLimiter()

	for i := 0; i < loginMaxAttempts-1; i++ {
		l.fail("user:admin")
	}
	if d := l.blocked("user:admin"); d != 0 {
		t.Fatalf("bloqué trop tôt : %s", d)
	}

	l.fail("user:admin")
	if d := l.blocked("user:admin"); d <= 0 {
		t.Fatal("la clé doit être bloquée après 5 échecs")
	}

	// Une autre clé (autre utilisateur ou autre IP) n'est pas affectée.
	if d := l.blocked("ip:10.0.0.2"); d != 0 {
		t.Fatal("le blocage ne doit pas toucher une autre clé")
	}

	// reset libère la clé (connexion réussie).
	l.reset("user:admin")
	if d := l.blocked("user:admin"); d != 0 {
		t.Fatal("reset doit libérer la clé")
	}
}

func TestLoginLimiterFenetre(t *testing.T) {
	l := newLoginLimiter()

	// 5 échecs d'affilée → blocage.
	for i := 0; i < loginMaxAttempts; i++ {
		l.fail("user:rssi")
	}
	if d := l.blocked("user:rssi"); d <= 0 {
		t.Fatal("blocage attendu")
	}

	// Après le blocage, un nouvel échec ne doit pas prolonger indéfiniment
	// le compteur : la clé reste bloquée jusqu'à l'échéance.
	before := l.blocked("user:rssi")
	l.fail("user:rssi")
	after := l.blocked("user:rssi")
	if after <= 0 {
		t.Fatalf("blocage perdu : %s → %s", before, after)
	}
}

func TestClientIP(t *testing.T) {
	for _, tc := range []struct {
		remoteAddr string
		want       string
	}{
		{"192.168.1.10:54321", "192.168.1.10"},
		{"[::1]:8080", "::1"},
		{"sans-port", "sans-port"},
	} {
		r := &http.Request{RemoteAddr: tc.remoteAddr}
		if got := clientIP(r); got != tc.want {
			t.Fatalf("clientIP(%q) = %q, attendu %q", tc.remoteAddr, got, tc.want)
		}
	}
}
