package aidros

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProjectDeleteRefuseLesCorpsInvalidesEtLeSlugVide(t *testing.T) {
	testHome(t)
	for _, body := range []string{"", "{", "null", "{} {}", "[]", strings.Repeat(" ", 32<<10)} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/project/delete", strings.NewReader(body))
		handleProjectDelete(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "corps JSON invalide") {
			t.Fatalf("corps %q : code %d, réponse %s", body, rec.Code, rec.Body.String())
		}
	}

	for _, body := range []string{`{}`, `{"slug":"   "}`} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/project/delete", strings.NewReader(body))
		handleProjectDelete(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "slug de projet requis") {
			t.Fatalf("corps %q : code %d, réponse %s", body, rec.Code, rec.Body.String())
		}
	}
}
