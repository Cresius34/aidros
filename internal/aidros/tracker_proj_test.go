package aidros

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTrackerProjRefuseProjetInconnu(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	if _, err := trackerProj("projet-inexistant"); err == nil {
		t.Fatal("projet inconnu accepté")
	}
	got, err := trackerProj("")
	if err != nil || got != activeProjectSlug() {
		t.Fatalf("slug vide = %q, %v", got, err)
	}
}

func TestTrackerHandlersRefusentProjetInconnu(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	if err := setActiveProject(defaultProjectSlug); err != nil {
		t.Fatal(err)
	}
	if _, err := trackerAdd("actif", "2026-12-28", "original"); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"project":"projet-inexistant","name":"intrus","when":"2026-12-28","text":"ne pas ecrire"}`))
	handleTrackerAdd(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ajout projet inconnu = %d", rec.Code)
	}
	if _, ok := trackerLoadIn(defaultProjectSlug, "intrus"); ok {
		t.Fatal("tracker créé dans le projet actif")
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"project":"projet-inexistant","slug":"actif"}`))
	handleTrackerDelete(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("suppression projet inconnu = %d", rec.Code)
	}
	if s, ok := trackerLoadIn(defaultProjectSlug, "actif"); !ok || len(s.Events) != 1 {
		t.Fatalf("tracker actif altéré : %+v, %v", s, ok)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/?project=projet-inexistant", nil)
	handleTracker(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("lecture projet inconnu = %d", rec.Code)
	}
}
