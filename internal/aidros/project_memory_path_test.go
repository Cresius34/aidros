package aidros

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func makeMemoryTestLink(link, target string) error {
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/c", "mklink", "/J", link, target).Run()
	}
	return os.Symlink(target, link)
}

func TestProjectMemoryDirCheckedRefuseLesCheminsHorsRacine(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	for _, slug := range []string{"..", "../outside", `..\outside`, "/tmp", `C:\outside`, "a/b", "a:b"} {
		if _, err := projectMemoryDirChecked(slug); err == nil {
			t.Errorf("slug %q accepté hors de la racine", slug)
		}
	}
	if _, err := projectMemoryDirChecked(defaultProjectSlug); err != nil {
		t.Fatalf("slug normal refusé : %v", err)
	}
}

func TestSafeMemPathRefuseUnSlugActifInvalide(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	setProjectOverride("../outside")
	defer setProjectOverride("")
	if _, err := safeMemPath("note.md"); err == nil {
		t.Fatal("chemin accepté avec un slug actif hors de la racine")
	}
	if err := setActiveProject("../outside"); err == nil {
		t.Fatal("slug actif invalide accepté")
	}
}

func TestMoveMemPageRefuseLaTraverseeEtLeProjetSourceInconnu(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	cible, err := createProject("Cible")
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(AidrosHome(), "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(outside, "secret.md")
	if err := os.WriteFile(secret, []byte("# secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{"../outside", "inconnu"} {
		if err := moveMemPage("secret.md", from, cible.Slug); err == nil {
			t.Errorf("déplacement accepté depuis %q", from)
		}
	}
	if got, err := os.ReadFile(secret); err != nil || string(got) != "# secret\n" {
		t.Fatalf("fichier extérieur modifié : %q (%v)", got, err)
	}
	if _, err := os.Stat(filepath.Join(projectMemoryDir(cible.Slug), "secret.md")); !os.IsNotExist(err) {
		t.Fatalf("page créée dans la cible malgré le refus : %v", err)
	}
}

func TestMoveMemPageRefuseUnDossierProjetLienSymbolique(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	source, err := createProject("Source")
	if err != nil {
		t.Fatal(err)
	}
	cible, err := createProject("Cible")
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(AidrosHome(), "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(outside, "secret.md")
	if err := os.WriteFile(secret, []byte("# secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := projectMemoryDir(source.Slug)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := makeMemoryTestLink(dir, outside); err != nil {
		t.Skipf("lien symbolique indisponible : %v", err)
	}
	if err := moveMemPage("secret.md", source.Slug, cible.Slug); err == nil {
		t.Fatal("dossier projet lié accepté comme source")
	}
	if got, err := os.ReadFile(secret); err != nil || string(got) != "# secret\n" {
		t.Fatalf("fichier extérieur modifié : %q (%v)", got, err)
	}
	if _, err := os.Stat(filepath.Join(projectMemoryDir(cible.Slug), "secret.md")); !os.IsNotExist(err) {
		t.Fatalf("page copiée dans la cible malgré le refus : %v", err)
	}
}

func TestAidrosProjectMemRefuseUnDossierProjetLienSymbolique(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	projet, err := createProject("Lien")
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(AidrosHome(), "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("# secret extérieur\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := projectMemoryDir(projet.Slug)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := makeMemoryTestLink(dir, outside); err != nil {
		t.Skipf("lien symbolique indisponible : %v", err)
	}
	got := aidrosProjectMem(projet.Slug, "secret.md")
	if strings.Contains(got, "secret extérieur") || !strings.Contains(got, "[erreur]") {
		t.Fatalf("lecture hors racine acceptée : %q", got)
	}
}

func TestMoveMemPageDeplaceUnePageNormale(t *testing.T) {
	testHome(t)
	ensureDefaultProject()
	if err := MemAdd("note.md", "# note\ncontenu\n"); err != nil {
		t.Fatal(err)
	}
	cible, err := createProject("Cible")
	if err != nil {
		t.Fatal(err)
	}
	if err := moveMemPage("note.md", defaultProjectSlug, cible.Slug); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(projectMemoryDir(defaultProjectSlug), "note.md")); !os.IsNotExist(err) {
		t.Fatalf("page source encore présente : %v", err)
	}
	withProject(cible.Slug, func() {
		if got := MemContent("note.md"); got != "# note\ncontenu\n" {
			t.Fatalf("contenu déplacé incorrect : %q", got)
		}
	})
}
