package aidros

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func moteurPoseFixture(t *testing.T, dossier, mill, archs, shape, exe string) {
	t.Helper()
	src := filepath.Join(moeHome(), dossier)
	for _, p := range []string{
		filepath.Join(src, "python", "python.exe"),
		filepath.Join(src, "serve", "server.py"),
		filepath.Join(src, "engine", exe),
		filepath.Join(src, "engine", "strata-device.exe"),
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("fixture, jamais execute"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	meta := map[string]any{"version": mill, "backend": "hip", "source": "release"}
	if archs != "" {
		meta["archs"] = archs
	}
	if shape != "" {
		meta["shape"] = shape
	}
	if err := strataWriteJSON(filepath.Join(src, "engine", "BUILD.json"), meta); err != nil {
		t.Fatal(err)
	}
}

func moteurPoseParNom(t *testing.T, mill string) moteurStrataPose {
	t.Helper()
	for _, m := range moteursStrataPoses() {
		if m.Mill == mill {
			return m
		}
	}
	t.Fatalf("moteur %s absent de la liste", mill)
	return moteurStrataPose{}
}

func TestLesMoteursPosesDuDisqueSontNomes(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-"+strataVersion+"-hip", strataVersion, "", "", "strata.exe")
	moteurPoseFixture(t, "strata-nemochonk-9-9-9-hip", "9.9.9", "gfx1030;gfx1032;gfx1201", "nemochonk", "strata-nemochonk.exe")

	poses := moteursStrataPoses()
	if len(poses) != 2 {
		t.Fatalf("%d moteurs poses, 2 attendus : %+v", len(poses), poses)
	}
	if poses[0].Mill != "9.9.9" {
		t.Errorf("le plus recent devrait sortir en premier, got %s", poses[0].Mill)
	}
	if poses[1].Mill != strataVersion {
		t.Errorf("le plus ancien devrait sortir en second, got %s", poses[1].Mill)
	}

	neuf := moteurPoseParNom(t, "9.9.9")
	if !neuf.Complet {
		t.Error("le moteur neuf devrait etre dit complet")
	}
	if neuf.Forme != "nemochonk" {
		t.Errorf("forme %q, nemochonk attendu", neuf.Forme)
	}
	if neuf.Piece != "strata-nemochonk.exe" {
		t.Errorf("piece %q, l'exe le plus lourd hors outils attendu", neuf.Piece)
	}
	if len(neuf.Arches) != 3 || neuf.Arches[2] != "gfx1201" {
		t.Errorf("archs %v, la forme chaine a points-virgules devait etre decoupee", neuf.Arches)
	}
	if neuf.Defaut {
		t.Error("un moteur plus recent que le repli muet du manifeste ne peut pas etre le defaut")
	}

	repli := moteurPoseParNom(t, moteurRepliMuet())
	if !repli.Defaut {
		t.Error("le moteur du millésime que le manifeste embarque doit etre marque defaut")
	}
	if repli.Forme != "" {
		t.Errorf("forme %q, ce paquet-la ne publie pas de forme", repli.Forme)
	}
}

func TestUnDossierSansBuildJsonNEstPasUnMoteur(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-0-0-1-hip", "0.0.1", "", "", "strata.exe")
	if err := os.Remove(filepath.Join(moeHome(), "strata-0-0-1-hip", "engine", "BUILD.json")); err != nil {
		t.Fatal(err)
	}
	moteurPoseFixture(t, "strata-0-0-2-hip", "0.0.2", "", "", "strata.exe")

	poses := moteursStrataPoses()
	if len(poses) != 1 || poses[0].Mill != "0.0.2" {
		t.Fatalf("seul le moteur lisible doit sortir, got %+v", poses)
	}
}

func TestUnMoteurSansPythonResteListeMaisEstDit(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-0-0-3-hip", "0.0.3", "", "", "strata.exe")
	if err := os.Remove(filepath.Join(moeHome(), "strata-0-0-3-hip", "python", "python.exe")); err != nil {
		t.Fatal(err)
	}

	m := moteurPoseParNom(t, "0.0.3")
	if m.Complet {
		t.Error("python absent : le moteur doit etre dit incomplet, pas absent")
	}
}

func TestUnMoteurSansExeNEstPasDitComplet(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-0-0-4-hip", "0.0.4", "", "", "strata.exe")
	if err := os.Remove(filepath.Join(moeHome(), "strata-0-0-4-hip", "engine", "strata.exe")); err != nil {
		t.Fatal(err)
	}

	m := moteurPoseParNom(t, "0.0.4")
	if m.Complet {
		t.Error("l'exe du moteur est parti : il ne peut pas etre dit complet")
	}
	if m.Piece != "" {
		t.Errorf("piece %q, aucun exe ne devrait etre nomme", m.Piece)
	}
}

func TestLesArchesDontLaFormeNestPasLueNeFontPasEchouerLeLecteur(t *testing.T) {
	parallelTestHome(t)
	src := filepath.Join(moeHome(), "strata-0-0-5-hip")
	if err := os.MkdirAll(filepath.Join(src, "engine"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "engine", "strata.exe"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := strataWriteJSON(filepath.Join(src, "engine", "BUILD.json"),
		map[string]any{"version": "0.0.5", "archs": 12}); err != nil {
		t.Fatal(err)
	}

	m := moteurPoseParNom(t, "0.0.5")
	if len(m.Arches) != 0 {
		t.Errorf("archs %v, une valeur numerique ne doit rien inventer", m.Arches)
	}
	if m.Complet {
		t.Error("ni python ni serveur : incomplet")
	}
}

func TestLeTableauDesMoteursSeRendVideEtNonNul(t *testing.T) {
	brut, err := json.Marshal(strataPanelResponse(moeEnv{}, []strataPanelFamily{}, nil, nil, nil, nil, ""))
	if err != nil {
		t.Fatal(err)
	}
	var rendu map[string]any
	if err = json.Unmarshal(brut, &rendu); err != nil {
		t.Fatal(err)
	}
	moteurs, present := rendu["moteurs"]
	if !present {
		t.Fatal("la cle moteurs est absente de la reponse du panneau")
	}
	if moteurs == nil {
		t.Error("moteurs rendu null : le JS devrait tester l'absence, un tableau vide se teste")
	}
	if liste, ok := moteurs.([]any); !ok || len(liste) != 0 {
		t.Errorf("moteurs %v, un tableau vide attendu", moteurs)
	}
}

func TestLaReponseDuPanneauPorteLesMoteursRecus(t *testing.T) {
	brut, err := json.Marshal(strataPanelResponse(moeEnv{}, []strataPanelFamily{}, nil, nil, nil, nil, "",
		moteurStrataPose{Mill: "9.9.9", Forme: "nemochonk", Complet: true}))
	if err != nil {
		t.Fatal(err)
	}
	var rendu struct {
		Moteurs []struct {
			Mill    string `json:"mill"`
			Forme   string `json:"forme"`
			Complet bool   `json:"complet"`
			Defaut  bool   `json:"defaut"`
		} `json:"moteurs"`
	}
	if err = json.Unmarshal(brut, &rendu); err != nil {
		t.Fatal(err)
	}
	if len(rendu.Moteurs) != 1 {
		t.Fatalf("%d moteurs rendus, 1 attendu", len(rendu.Moteurs))
	}
	n := rendu.Moteurs[0]
	if n.Mill != "9.9.9" || n.Forme != "nemochonk" || !n.Complet || n.Defaut {
		t.Errorf("moteur rendu %+v, recu tel quel attendu", n)
	}
}
