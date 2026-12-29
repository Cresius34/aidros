package aidros

import (
	"os"
	"strings"
	"testing"
)

func TestMemSaveRefuseUnNomInvalideSansSupprimerLaPage(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	if err := MemAdd("ancienne.md", "# ancienne\n"); err != nil {
		t.Fatal(err)
	}
	if err := MemSave("mauvais/nom.md", "ancienne.md", "nouveau"); err == nil {
		t.Fatal("nom de destination invalide accepté")
	}
	if got := MemContent("ancienne.md"); got != "# ancienne\n" {
		t.Fatalf("ancienne page perdue après refus : %q", got)
	}
}

func TestMemSaveEchecEcritureVerrouilleeConserveLaPage(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	clearMemDEK()
	if err := MemAdd("ancienne.md", "# ancienne\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := EnableMemEncryption("pw"); err != nil {
		t.Fatal(err)
	}
	clearMemDEK()
	if err := MemSave("nouvelle.md", "ancienne.md", "nouveau"); err == nil {
		t.Fatal("écriture acceptée avec la mémoire verrouillée")
	}
	p, err := safeMemPath("ancienne.md")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p)
	if err != nil || !looksEncrypted(raw) {
		t.Fatalf("ancienne page altérée après échec : %v", err)
	}
	nouvelle, err := safeMemPath("nouvelle.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(nouvelle); !os.IsNotExist(err) {
		t.Fatalf("destination créée malgré l'échec : %v", err)
	}
}

func TestMemSaveRenommeApresEcritureReussie(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	clearMemDEK()
	if err := MemAdd("ancienne.md", "# ancienne\n"); err != nil {
		t.Fatal(err)
	}
	if err := MemSave("nouvelle.md", "ancienne.md", "# nouvelle\n"); err != nil {
		t.Fatal(err)
	}
	if got := MemContent("nouvelle.md"); got != "# nouvelle\n" {
		t.Fatalf("nouvelle page incorrecte : %q", got)
	}
	if got := MemContent("ancienne.md"); got != "" {
		t.Fatalf("ancienne page encore présente : %q", got)
	}
	index := MemContent(memIndexFile)
	if !strings.Contains(index, "](nouvelle.md)") || strings.Contains(index, "](ancienne.md)") {
		t.Fatalf("index non renommé : %q", index)
	}
}

func TestMemSaveCaseOnlyRenameNeSupprimePasLeFichier(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	clearMemDEK()
	if err := MemAdd("Note.md", "# ancienne\n"); err != nil {
		t.Fatal(err)
	}
	if err := MemSave("note.md", "Note.md", "# nouveau\n"); err != nil {
		t.Fatal(err)
	}
	if got := MemContent("note.md"); got != "# nouveau\n" {
		t.Fatalf("destination incorrecte : %q", got)
	}
	oldPath, err := safeMemPath("Note.md")
	if err != nil {
		t.Fatal(err)
	}
	newPath, err := safeMemPath("note.md")
	if err != nil {
		t.Fatal(err)
	}
	if sameMemFile(oldPath, newPath) {
		if got := MemContent("Note.md"); got != "# nouveau\n" {
			t.Fatalf("fichier réécrit non lisible par son ancien nom : %q", got)
		}
	} else if got := MemContent("Note.md"); got != "" {
		t.Fatalf("ancienne page distincte encore présente : %q", got)
	}
}
