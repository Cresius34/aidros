package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestChatHistoryLimitNeDebordePas(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	_ = setActiveProject(defaultProjectSlug)
	ancienConv := conv
	conv = newHistTestConv()
	defer func() { conv = ancienConv }()

	for _, id := range []string{"archive-un", "archive-deux"} {
		if err := saveArchive(&convArchive{ID: id, Project: defaultProjectSlug, Title: id}); err != nil {
			t.Fatal(err)
		}
	}

	maxInt := int(^uint(0) >> 1)
	req := httptest.NewRequest(http.MethodGet, "/api/chat/history?offset=1&limit="+strconv.Itoa(maxInt), nil)
	rec := httptest.NewRecorder()
	handleChatHistory(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("statut %d, attendu 200", rec.Code)
	}
	var reponse struct {
		Conversations []convArchiveMeta `json:"conversations"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reponse); err != nil {
		t.Fatal(err)
	}
	if len(reponse.Conversations) != 1 {
		t.Fatalf("nombre de conversations = %d, attendu 1", len(reponse.Conversations))
	}
}
