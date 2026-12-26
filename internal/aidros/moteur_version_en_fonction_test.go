package aidros

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func poserMoteurVersionTest(t *testing.T, dossier, version string) string {
	t.Helper()
	if err := os.MkdirAll(dossier, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dossier, "strata-nemochonk.exe")
	if err := os.WriteFile(exe, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if version != "" {
		b, err := json.Marshal(map[string]string{"version": version})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dossier, "BUILD.json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return exe
}

func TestVersionDuProcessusMoteurLitLeFilsDuWrapper(t *testing.T) {
	exe := poserMoteurVersionTest(t, filepath.Join(t.TempDir(), "strata-0.1.94-hip"), "0.1.96")
	rows := []processusMoteurLu{
		{PID: 100, ParentPID: 1, Chemin: "python.exe"},
		{PID: 101, ParentPID: 100, Chemin: exe},
		{PID: 102, ParentPID: 100, Chemin: filepath.Join(filepath.Dir(exe), "strata-vision-hip.exe")},
	}
	version, chemin, avis := versionDuProcessusMoteur(100, rows)
	if avis != "" {
		t.Fatalf("avis inattendu : %s", avis)
	}
	if version != "0.1.96" {
		t.Errorf("version = %q, attendu 0.1.96 : le nom du dossier ne doit pas gouverner", version)
	}
	if chemin != exe {
		t.Errorf("chemin = %q, attendu %q", chemin, exe)
	}
}

func TestVersionDuProcessusMoteurIgnoreUnMoteurAutreArbre(t *testing.T) {
	exe := poserMoteurVersionTest(t, t.TempDir(), "0.1.90")
	rows := []processusMoteurLu{
		{PID: 100, ParentPID: 1, Chemin: "python.exe"},
		{PID: 200, ParentPID: 999, Chemin: exe},
	}
	version, chemin, avis := versionDuProcessusMoteur(100, rows)
	if version != "" || chemin != "" {
		t.Errorf("un moteur étranger au port a été lu : version=%q chemin=%q", version, chemin)
	}
	if !strings.Contains(avis, "indétermin") {
		t.Errorf("l'absence de moteur identifiable doit être explicite : avis=%q", avis)
	}
}

func TestVersionDuProcessusMoteurSignaleUneLectureImpossible(t *testing.T) {
	version, chemin, avis := versionDuProcessusMoteur(100, nil)
	if version != "" || chemin != "" {
		t.Errorf("une lecture impossible invente une version ou un chemin : version=%q chemin=%q", version, chemin)
	}
	if !strings.Contains(avis, "processus") || !strings.Contains(avis, "indétermin") {
		t.Errorf("la lecture impossible doit être explicitée : avis=%q", avis)
	}
}

func TestVersionDuProcessusMoteurSignaleLeBuildAbsent(t *testing.T) {
	exe := poserMoteurVersionTest(t, t.TempDir(), "")
	rows := []processusMoteurLu{
		{PID: 100, ParentPID: 1, Chemin: "python.exe"},
		{PID: 101, ParentPID: 100, Chemin: exe},
	}
	version, chemin, avis := versionDuProcessusMoteur(100, rows)
	if version != "" {
		t.Errorf("version inventée sans BUILD.json : %q", version)
	}
	if chemin != exe || !strings.Contains(avis, "BUILD.json") {
		t.Errorf("chemin=%q avis=%q, la cause doit nommer BUILD.json", chemin, avis)
	}
}

func TestVersionDuProcessusMoteurRefuseLAmbiguite(t *testing.T) {
	premier := poserMoteurVersionTest(t, t.TempDir(), "0.1.96")
	second := poserMoteurVersionTest(t, t.TempDir(), "0.1.97")
	rows := []processusMoteurLu{
		{PID: 100, ParentPID: 1, Chemin: "python.exe"},
		{PID: 101, ParentPID: 100, Chemin: premier},
		{PID: 102, ParentPID: 100, Chemin: second},
	}
	version, _, avis := versionDuProcessusMoteur(100, rows)
	if version != "" || !strings.Contains(avis, "ambigu") {
		t.Errorf("deux moteurs ont été tranchés sans preuve : version=%q avis=%q", version, avis)
	}
}

func TestPortDuPresetMoteurLitLePortDuPreset(t *testing.T) {
	if got := portDuPresetMoteur(map[string]string{"PORT": "18081"}); got != 18081 {
		t.Errorf("port = %d, attendu 18081", got)
	}
}

func TestExecutablesStrataExcluentLesOutils(t *testing.T) {
	for _, chemin := range []string{"strata.exe", "strata-nemochonk.exe", "strata"} {
		if !estExecutableMoteurStrata(chemin) {
			t.Errorf("%q doit être reconnu comme moteur", chemin)
		}
	}
	for _, chemin := range []string{"strata-device.exe", "strata-vision.exe", "strata-vision-hip.exe", "strata-control.exe", "python.exe"} {
		if estExecutableMoteurStrata(chemin) {
			t.Errorf("%q ne doit pas être pris pour le moteur", chemin)
		}
	}
}

func TestLaVersionEnFonctionEstRendueParLeStatut(t *testing.T) {
	b, err := os.ReadFile("web_api.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(b)
	for _, motif := range []string{"versionMoteurEnFonction(portDuPresetMoteur(cfg))", `"moteur_en_fonction"`, `"moteur_en_fonction_chemin"`} {
		if !strings.Contains(source, motif) {
			t.Errorf("handleStatus ne joint plus %s", motif)
		}
	}
}
