package aidros

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatHistoryClearRefuseLesCorpsAmbigus(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	_ = setActiveProject(defaultProjectSlug)
	ancienConv := conv
	conv = newHistTestConv()
	defer func() { conv = ancienConv }()

	if err := saveArchive(&convArchive{ID: "archive-a-supprimer", Project: defaultProjectSlug, Title: "archive"}); err != nil {
		t.Fatal(err)
	}

	corpsRefuses := []string{"", "{", "{}", "null", `{"scope":"inconnu"}`, `{"scope":""} trailing`}
	for _, corps := range corpsRefuses {
		req := httptest.NewRequest(http.MethodPost, "/api/chat/history/clear", strings.NewReader(corps))
		rec := httptest.NewRecorder()
		handleChatHistoryClear(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("corps %q : statut %d, attendu 400", corps, rec.Code)
		}
		if _, ok := loadArchive("archive-a-supprimer"); !ok {
			t.Fatalf("corps %q : l'archive a été supprimée", corps)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/chat/history/clear", strings.NewReader(`{"scope":""}`))
	rec := httptest.NewRecorder()
	handleChatHistoryClear(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("scope explicite vide : statut %d, attendu 200", rec.Code)
	}
	if _, ok := loadArchive("archive-a-supprimer"); ok {
		t.Fatal("scope explicite vide : l'archive n'a pas été supprimée")
	}
}
