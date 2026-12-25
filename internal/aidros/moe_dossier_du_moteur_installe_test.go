package aidros

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Le 22/12, NemoChonk 0.1.88 s'installait jusqu'au bout (installation.log : « All set. »,
// run-nemochonk-compact.bat ecrit) et echouait juste apres, sur
// « open …\strata-0.1.84-hip\strata-nemochonk-compact.json : introuvable ». Le poseur
// nomme bien son dossier d'apres le manifeste (moe_portable_install.ps1:94, engine_version),
// mais Go relisait le chemin depuis strataSourceDir, donc depuis la constante epinglee.
// Deux portes, deux millésimes, même famille et même taille : la leçon du catalogue du 21/12,
// jouée une deuxième fois sur le fichier de défaut. Faute de preset écrit pour l'humain.

func TestLeDossierInstalleSuitLeManifeste(t *testing.T) {
	brut := []byte(`{"engine_version":"0.1.88"}`)
	got := strataDossierInstalle(brut, "hip", "13")
	if !strings.HasSuffix(got, "strata-0.1.88-hip") {
		t.Errorf("dossier installe %q : le millésime du manifeste attendu, pas celui du poste %s", got, moteurDuPoste())
	}
	if poste := strataSourceDir("hip", "13"); got == poste {
		t.Errorf("le dossier installe retombe sur le moteur du poste %q : un moteur demandé serait cherché à côté", poste)
	}

	if vide := strataDossierInstalle([]byte(`{}`), "hip", "13"); vide != strataDossierDuMoteur(moteurRepliMuet(), "hip", "13") {
		t.Errorf("manifeste sans engine_version : %q, le repli muet attendu (%s)", vide, moteurRepliMuet())
	}

	cuda := strataDossierInstalle([]byte(`{"engine_version":"0.1.88"}`), "cuda", "12")
	if !strings.HasSuffix(cuda, "strata-0.1.88-cuda12") {
		t.Errorf("dossier CUDA installe %q : le suffixe du toolkit attendu", cuda)
	}
}

// Le chemin lu après l'installation ne doit plus se construire sur la constante.
// Il se prouve en retirant ce qu'il nomme : la chaîne visée n'existe qu'à cet endroit.
func TestLInstallateurRelitLeDossierDeSonMillésime(t *testing.T) {
	src, err := sourceGo("backend_moe_strata.go")
	if err != nil {
		t.Fatalf("lire backend_moe_strata.go : %v", err)
	}
	installe := corpsFonction(t, src, "func moeStrataInstall(")
	if strings.Contains(installe, "strataSourceDir(r.Backend, r.Toolkit)") {
		t.Error("moeStrataInstall relit encore le dossier de la constante épinglée : le moteur posé sous son millésime serait cherché à côté, et aucun preset ne serait écrit")
	}
	if !strings.Contains(installe, "strataDossierInstalle(manifeste, r.Backend, r.Toolkit)") {
		t.Error("moeStrataInstall ne construit plus son chemin depuis le manifeste posé")
	}
	if !strings.Contains(src, "func strataDossierInstalle(manifeste []byte, backend, toolkit string) string {") {
		t.Error("strataDossierInstalle a disparu du fichier")
	}
}

// Le 24/12, le moteur que Strata installe lui-même vivait dans les composants du
// fabricant ; celui posé par Aidros n'y était pas. Le contrôle du fabricant ne le
// connaît donc pas, et seul le journal du poste le disait. L'avis descend jusqu'au
// panneau, et se tait quand le module est posé.
func TestLeComposantDuMoteurDuPosteSeDit(t *testing.T) {
	parallelTestHome(t)
	moteurPoseFixture(t, "strata-9.9.9-hip", "9.9.9", "", "", "strata.exe")

	avis := avisComposantDuMoteur("hip", "")
	if !strings.Contains(avis, "9.9.9") || !strings.Contains(avis, "strata_control") {
		t.Errorf("le moteur du poste est posé sans son composant : avis %q — le défaut mesuré le 24/12 ne remonterait pas à l'écran", avis)
	}

	module := filepath.Join(moeHome(), "strata-9.9.9-hip", "strata_control")
	if err := os.MkdirAll(module, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(module, "engine_component.py"),
		[]byte("REFERENCE_PREFIX = \"component:\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if avis := avisComposantDuMoteur("hip", ""); avis != "" {
		t.Errorf("le composant est posé : avis %q — un moteur complet ne doit pas être accusé", avis)
	}
}

// Le câble, du Go jusqu'au texte que l'humain lit : une clé rendue par le serveur
// et vue par personne est un tableau de bord muet.
func TestLavisDuComposantTraverseLePanneau(t *testing.T) {
	src, err := sourceGo("backend_moe_strata.go")
	if err != nil {
		t.Fatalf("lire backend_moe_strata.go : %v", err)
	}
	corps := corpsFonction(t, src, "func handleStrataMoe(")
	if !strings.Contains(corps, "avisComposantDuMoteur(e.Backend, dossier)") {
		t.Error("handleStrataMoe ne consulte plus le composant du moteur : le défaut resterait au journal")
	}
	if !strings.Contains(corps, `resp["avis_composant"]`) {
		t.Error("handleStrataMoe ne rend plus la clé avis_composant")
	}
	js := sourceJs(t, "10b-moe.js")
	if !strings.Contains(js, "s.avis_composant") {
		t.Error("10b-moe.js ne lit pas avis_composant : la donnée serait rendue et jamais affichée")
	}
}
