package aidros

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEngineRepairRefuseLesCorpsInvalides(t *testing.T) {
	lcMu.Lock()
	previous := lcCur
	lcCur = &lcJob{Running: true}
	lcMu.Unlock()
	defer func() {
		lcMu.Lock()
		lcCur = previous
		lcMu.Unlock()
	}()

	for _, body := range []string{"", "{", "null", "{} {}", "[]", strings.Repeat(" ", 32<<10)} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/engine/repair", strings.NewReader(body))
		handleEngineRepair(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("corps %q : code %d, attendu 400 — %s", body, rec.Code, rec.Body.String())
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/engine/repair", strings.NewReader(`{}`))
	handleEngineRepair(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("corps {} valide : code %d, attendu 409 avec un job running — %s", rec.Code, rec.Body.String())
	}
}
