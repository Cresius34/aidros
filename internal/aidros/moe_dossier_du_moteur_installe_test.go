package aidros

import (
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
		t.Errorf("dossier installe %q : le millésime du manifeste attendu, pas celui de l'épinglée %s", got, strataVersion)
	}
	if epingle := strataSourceDir("hip", "13"); got == epingle {
		t.Errorf("le dossier installe retombe sur l'épinglée %q : un moteur demandé serait cherché à côté", epingle)
	}

	if vide := strataDossierInstalle([]byte(`{}`), "hip", "13"); vide != strataSourceDir("hip", "13") {
		t.Errorf("manifeste sans engine_version : %q, le repli attendu sur l'épinglée %q", vide, strataSourceDir("hip", "13"))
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
