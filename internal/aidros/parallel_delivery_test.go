package aidros

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// Exercise the served embedded page, rather than the template on disk. A stale
// generated UI or a wrong entry point must not pass a portable delivery check.
func TestParallelDeliveryServesMemoryControlsAndRevision(t *testing.T) {
	parallelTestHome(t)
	w := httptest.NewRecorder()
	handleIndex(w, httptest.NewRequest("GET", "http://127.0.0.1/", nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("page non servie sans cache : %d %v", w.Code, w.Header())
	}
	body := w.Body.String()
	for _, marker := range []string{displayVersion(), uiBadgeMarker, uiBadgeLabel, `id="tabs"`, `id="tab-mobius"`, `id="satellite-frame"`, `id="moe-windows-options"`, `id="moe-backend"`, `id="moe-verify"`, "function moeVerify"} {
		if !strings.Contains(body, marker) {
			t.Errorf("interface embarquée incomplète : %s absent", marker)
		}
	}
	// Le lien du dépôt est désormais servi par les DEUX entrées (ordre du
	// 17/12/2026) : ce qui distingue le point d'entrée normal n'est plus
	// l'absence de la ligne, c'est l'absence du <title> nominatif.
	BuildFlavor = ""
	w = httptest.NewRecorder()
	handleIndex(w, httptest.NewRequest("GET", "http://127.0.0.1/", nil))
	if !strings.Contains(w.Body.String(), uiBadgeMarker) {
		t.Error("le lien du dépôt manque dans le point d'entrée normal")
	}
	if strings.Contains(w.Body.String(), "<title>Aidros "+displayVersion()+" · ") {
		t.Error("le point d'entrée normal porte le titre nominatif du build portable")
	}
}

func TestParallelDeliveryStatusIdentifiesRunningExecutable(t *testing.T) {
	parallelTestHome(t)
	w := httptest.NewRecorder()
	handleEmbeddingSettings(w, httptest.NewRequest("GET", "http://127.0.0.1/api/embeddings", nil))
	var status struct {
		Version    string `json:"version"`
		Executable string `json:"executable"`
		UIRevision int    `json:"memory_ui_revision"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Version != displayVersion() || status.Executable == "" || status.UIRevision != parallelMemoryRevision {
		t.Fatalf("instance non identifiable : %+v", status)
	}
	if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Error("statut de version susceptible d'être mis en cache")
	}
}
