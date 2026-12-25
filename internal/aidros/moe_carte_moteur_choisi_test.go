package aidros

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func versionDuPanneau(t *testing.T, mill string, poses ...moteurStrataPose) string {
	t.Helper()
	brut, err := json.Marshal(strataPanelResponse(moeEnv{}, []strataPanelFamily{}, nil, nil, nil, nil, mill, poses...))
	if err != nil {
		t.Fatal(err)
	}
	var rendu struct {
		Version string `json:"version"`
	}
	if err = json.Unmarshal(brut, &rendu); err != nil {
		t.Fatal(err)
	}
	return rendu.Version
}

func TestLaCarteDuMoteurNommeLeMillNomme(t *testing.T) {
	if got := versionDuPanneau(t, "0.1.88"); got != "Strata 0.1.88" {
		t.Errorf("version %q, %q attendu : la carte doit rendre le moteur choisi", got, "Strata 0.1.88")
	}
}

func TestLaCarteGardeLeRepliQuandAucunMillNestNomme(t *testing.T) {
	if got := versionDuPanneau(t, ""); got != "Strata "+moteurRepliMuet() {
		t.Errorf("version %q, le repli muet du manifeste attendu quand personne ne parle", got)
	}
}

func TestLeMoteurChoisiGagnePuisCeluiQuiTourne(t *testing.T) {
	poses := []moteurStrataPose{{Mill: "0.1.87"}, {Mill: "0.1.88", Forme: "nemochonk"}}
	if got := versionMoteurChoisi("0.1.87", poses, "0.1.72", strataVersion); got != "0.1.87" {
		t.Errorf("choisi rendu %q, le selecteur a parle", got)
	}
	if got := versionMoteurChoisi("0.1.99", poses, "0.1.72", strataVersion); got != "0.1.72" {
		t.Errorf("mill absent du disque : rendu %q, le moteur en service attendu", got)
	}
	if got := versionMoteurChoisi("", poses, "", strataVersion); got != strataVersion {
		t.Errorf("rien de choisi ni de servi : rendu %q, le secours attendu", got)
	}
}

func TestLeMillChoisiSeLitAussiVideDansLaListeVide(t *testing.T) {
	if got := versionMoteurChoisi("0.1.88", nil, "", strataVersion); got != strataVersion {
		t.Errorf("aucun moteur pose : rendu %q, le secours attendu, un mill invente ne suffit pas", got)
	}
}

func TestLeMoteurEnServiceSeLitDansSonPropreBuildJson(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-0.1.72-hip", "0.1.72", "", "", "strata.exe")
	src := "moe/strata-0.1.72-hip"

	if got := versionDuDossierMoteur(src); got != "0.1.72" {
		t.Errorf("dossier rendu %q, le BUILD.json du moteur pose attendu", got)
	}
	if got := versionDuDossierMoteur("moe/strata-0.0.1-hip"); got != "" {
		t.Errorf("dossier absent : rendu %q, l'absence attendue, jamais un mill invente", got)
	}
	if got := versionDuDossierMoteur(""); got != "" {
		t.Errorf("source vide : rendu %q, l'absence attendue", got)
	}

	sansCle := filepath.Join(moeHome(), "strata-sans-cle-hip", "engine")
	if err := os.MkdirAll(sansCle, 0700); err != nil {
		t.Fatal(err)
	}
	if err := strataWriteJSON(filepath.Join(sansCle, "BUILD.json"), map[string]any{"backend": "hip"}); err != nil {
		t.Fatal(err)
	}
	if got := versionDuDossierMoteur("moe/strata-sans-cle-hip"); got != "" {
		t.Errorf("BUILD.json sans cle version : rendu %q, l'absence attendue, jamais la chaine <nil>", got)
	}
}

func TestLesDetailsDuPresetNommentSonMoteur(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-0.1.72-hip", "0.1.72", "", "", "strata.exe")

	d := moeStrataDetails(map[string]string{
		"MOE_SOURCE": "moe/strata-0.1.72-hip", "MOE_CONFIG": "moe/strata-0.1.72-hip/strata.json",
		"MOE_VRAM_RESERVE": "1024", "MOE_BACKEND": "hip",
	})
	if d.Version != "Strata 0.1.72" {
		t.Errorf("details du preset %q, le moteur de son propre dossier attendu, pas celui du poste %s", d.Version, moteurDuPoste())
	}
}

func TestLaVersionDuPresetSeRelitDansSonDossier(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-0.1.72-hip", "0.1.72", "", "", "strata.exe")

	if got := versionMoteurStrata(map[string]string{"MOE_SOURCE": "moe/strata-0.1.72-hip"}, strataVersion); got != "0.1.72" {
		t.Errorf("preset rendu %q, son propre moteur attendu, pas l'epinglee de l'application", got)
	}
	if got := versionMoteurStrata(map[string]string{"MOE_SOURCE": "moe/strata-0.0.1-hip"}, strataVersion); got != strataVersion {
		t.Errorf("moteur du preset introuvable : rendu %q, l'epinglee attendue", got)
	}
}

func TestLeMoteurServiSeChercheParmiLesPresetsActifs(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-0.1.72-hip", "0.1.72", "", "", "strata.exe")
	moteurPoseFixture(t, "strata-0.1.84-hip", "0.1.84", "", "", "strata.exe")

	presets := map[string]map[string]string{
		"ancien": {"MOE_SOURCE": "moe/strata-0.1.72-hip"},
		"serve":  {"MOE_SOURCE": "moe/strata-0.1.84-hip"},
	}
	if got := versionMoteurServi(presets, map[string]bool{"ancien": false, "serve": false}); got != "" {
		t.Errorf("aucun preset actif : rendu %q, l'absence attendue, un preset inactif ne sert rien", got)
	}
	if got := versionMoteurServi(presets, map[string]bool{"ancien": false, "serve": true}); got != "0.1.84" {
		t.Errorf("moteur servi rendu %q, celui du preset actif attendue", got)
	}
	if got := versionMoteurServi(presets, map[string]bool{"ancien": true, "serve": true}); got != "0.1.72" && got != "0.1.84" {
		t.Errorf("deux actifs : rendu %q, l'un des deux moteurs poses attendu", got)
	}
}

func TestLaCarteDuPanneauPorteLeMoteurChoisiJusquAuJS(t *testing.T) {
	if got := versionDuPanneau(t, "0.1.88", moteurStrataPose{Mill: "0.1.88", Forme: "nemochonk", Complet: true}); got != "Strata 0.1.88" {
		t.Errorf("version %q attendue : le JS relit la cle version pour l'afficher", got)
	}
}
