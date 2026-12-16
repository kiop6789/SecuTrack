package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kiop6789/SecuTrack/backend/services"
)

func TestDemandeurEtAssigne(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)

	inc := validIncident("Poste en panne")
	inc.Requester = "jdupont"
	inc.Assignee = "m.martin"

	created, err := svc.Create(ctx, inc)
	if err != nil {
		t.Fatalf("Create : %v", err)
	}

	got, err := svc.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get : %v", err)
	}
	if got.Requester != "jdupont" || got.Assignee != "m.martin" {
		t.Fatalf("demandeur/assigné perdus : %+v", got)
	}

	got.Assignee = "s.bernard"
	updated, err := svc.Update(ctx, got)
	if err != nil {
		t.Fatalf("Update : %v", err)
	}
	if updated.Assignee != "s.bernard" || updated.Requester != "jdupont" {
		t.Fatalf("mise à jour incorrecte : %+v", updated)
	}
}

func TestFollowups(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)

	created, err := svc.Create(ctx, validIncident("Switch HS"))
	if err != nil {
		t.Fatalf("Create : %v", err)
	}

	empty, err := svc.ListFollowups(ctx, created.ID)
	if err != nil {
		t.Fatalf("ListFollowups (vide) : %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatal("ListFollowups doit renvoyer un slice vide non nil")
	}

	if _, err := svc.AddFollowup(ctx, created.ID, "rssi", "Premier diagnostic : port 12 HS."); err != nil {
		t.Fatalf("AddFollowup 1 : %v", err)
	}
	if _, err := svc.AddFollowup(ctx, created.ID, "admin", "Switch remplacé, test en cours."); err != nil {
		t.Fatalf("AddFollowup 2 : %v", err)
	}

	list, err := svc.ListFollowups(ctx, created.ID)
	if err != nil {
		t.Fatalf("ListFollowups : %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("%d suivis, attendu 2", len(list))
	}
	if list[0].Author != "rssi" || list[1].Author != "admin" {
		t.Fatalf("auteurs ou ordre incorrects : %+v", list)
	}
	if list[0].Content != "Premier diagnostic : port 12 HS." {
		t.Fatalf("contenu altéré : %q", list[0].Content)
	}

	// Un incident inconnu doit renvoyer ErrNotFound, pas un slice vide.
	if _, err := svc.ListFollowups(ctx, 999); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("ListFollowups incident inconnu : %v, attendu ErrNotFound", err)
	}
	if _, err := svc.AddFollowup(ctx, 999, "rssi", "orphelin"); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("AddFollowup incident inconnu : %v, attendu ErrNotFound", err)
	}
}
