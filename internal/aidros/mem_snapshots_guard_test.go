package aidros

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestoreSnapshotRefuseIdentifiantsInvalides(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	if err := setActiveProject(defaultProjectSlug); err != nil {
		t.Fatal(err)
	}
	if err := MemAdd("active.md", "# active\n"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(snapshotsRoot(), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "..", "../autre", "/tmp"} {
		if err := restoreSnapshot(id); err == nil {
			t.Fatalf("ID %q accepté", id)
		}
		if got := MemContent("active.md"); got != "# active\n" {
			t.Fatalf("page altérée après ID %q : %q", id, got)
		}
	}
}

func TestRestoreSnapshotRefuseSnapshotVide(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	if err := setActiveProject(defaultProjectSlug); err != nil {
		t.Fatal(err)
	}
	if err := MemAdd("active.md", "# active\n"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(snapshotsRoot(), "vide"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := restoreSnapshot("vide"); err == nil {
		t.Fatal("snapshot vide accepté")
	}
	if got := MemContent("active.md"); got != "# active\n" {
		t.Fatalf("page altérée : %q", got)
	}
}

func TestHandleMemSnapshotsRefuseCorpsInvalide(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	if err := setActiveProject(defaultProjectSlug); err != nil {
		t.Fatal(err)
	}
	if err := MemAdd("active.md", "# active\n"); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"", `{}`, `{invalide`} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		handleMemSnapshots(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("corps %q = %d", body, rec.Code)
		}
		if got := MemContent("active.md"); got != "# active\n" {
			t.Fatalf("page altérée après corps %q : %q", body, got)
		}
	}
}
