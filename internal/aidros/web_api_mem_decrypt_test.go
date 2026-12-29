package aidros

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMemDecryptRefuseLesCorpsInvalides(t *testing.T) {
	testHome(t)
	clearMemDEK()
	for _, body := range []string{"", "{", "null", "{} {}", "[]", strings.Repeat(" ", 32<<10)} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/mem/decrypt", strings.NewReader(body))
		handleMemDecrypt(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "corps JSON invalide") {
			t.Fatalf("corps %q : code %d, réponse %s", body, rec.Code, rec.Body.String())
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/mem/decrypt", strings.NewReader(`{}`))
	handleMemDecrypt(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "chiffrement n'est pas activ") {
		t.Fatalf("corps {} valide : code %d, réponse %s", rec.Code, rec.Body.String())
	}
}
