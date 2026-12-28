package aidros

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMemScopeRefuseProjetInconnuSansExecuter(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	called := false
	err := memScope("projet-inexistant", func() { called = true })
	if err == nil {
		t.Fatal("projet inconnu accepté")
	}
	if called {
		t.Fatal("la fonction a été exécutée sur le projet actif")
	}
	if got := activeProjectSlug(); got != defaultProjectSlug {
		t.Fatalf("projet actif changé : %q", got)
	}
}

func TestMemScopeVideGardeLeProjetActif(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	called := false
	if err := memScope("", func() { called = true }); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("slug vide : fonction non exécutée")
	}
}

func TestMemHandlersRefusentProjetInconnu(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	if err := MemAdd("active.md", "# active\n"); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"project":"projet-inexistant","name":"intrus.md","content":"# intrus"}`))
	handleMemSave(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("save projet inconnu = %d", rec.Code)
	}
	if got := MemContent("intrus.md"); got != "" {
		t.Fatalf("page écrite dans le projet actif : %q", got)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"project":"projet-inexistant","name":"active.md"}`))
	handleMemDelete(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("delete projet inconnu = %d", rec.Code)
	}
	if got := MemContent("active.md"); got != "# active\n" {
		t.Fatalf("page active supprimée : %q", got)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/?project=projet-inexistant&name=active.md", nil)
	handleMem(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("lecture projet inconnu = %d", rec.Code)
	}
}
