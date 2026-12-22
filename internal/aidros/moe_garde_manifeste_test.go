package aidros

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// La garde refuse le millésime que l'installeur embarqué ne peut pas poser.
// Elle lit le manifeste, pas la constante : c'est le manifeste que le script r6
// lit (moe_portable_install.ps1:87 et :159). Une garde qui lirait la constante
// divergerait du geste jugé dès qu'un des deux bougerait.

func TestManifesteEmbarqueNommeSonMillésime(t *testing.T) {
	m := moteurDuManifesteEmbarque()
	if m == "" {
		t.Fatalf("le manifeste embarqué ne rend pas engine_version ; strataWindowsManifest fait %d octets", len(strataWindowsManifest))
	}
	if m != strataVersion {
		t.Errorf("manifeste embarqué %q, constante strataVersion %q : les deux doivent dire le même millésime", m, strataVersion)
	}
}

func TestLecteurDuManifesteRendLabsence(t *testing.T) {
	avant := strataWindowsManifest
	defer func() { strataWindowsManifest = avant }()

	for _, brut := range []string{"", "{", `{"engine_version":""}`, `{"engine_version":"  "}`, `{"engine_version":null}`} {
		strataWindowsManifest = []byte(brut)
		if got := moteurDuManifesteEmbarque(); got != "" {
			t.Errorf("manifeste %q : rendu %q, attendu l'absence", brut, got)
		}
	}

	strataWindowsManifest = []byte(`{"engine_version":"0.1.99"}`)
	if got := moteurDuManifesteEmbarque(); got != "0.1.99" {
		t.Errorf("manifeste 0.1.99 : rendu %q", got)
	}
}

func TestGardeAccepteCeQueLeManifestePose(t *testing.T) {
	if err := gardeMoteurDemande("0.1.84", "0.1.84"); err != nil {
		t.Errorf("le millésime du manifeste refusé : %v", err)
	}
	if err := gardeMoteurDemande("", "0.1.84"); err != nil {
		t.Errorf("aucun millésime demandé (le cas d'avant) refusé : %v", err)
	}
}

func TestGardeRefuseUnAutreMillésimeEtNommeLesDeux(t *testing.T) {
	err := gardeMoteurDemande("0.1.87", "0.1.84")
	if err == nil {
		t.Fatal("0.1.87 demandé sur un manifeste 0.1.84 : accepté, le script r6 jetterait plus loin")
	}
	msg := err.Error()
	demande := strings.Index(msg, "0.1.87")
	embarque := strings.Index(msg, "0.1.84")
	if demande < 0 {
		t.Errorf("le message ne nomme pas le millésime demandé : %q", msg)
	}
	if embarque < 0 {
		t.Errorf("le message ne nomme pas le millésime de l'installeur : %q", msg)
	}
	if demande >= 0 && embarque >= 0 && demande > embarque {
		t.Errorf("les deux millésimes sont à l'envers (le demandé doit être d'abord) : %q", msg)
	}
}

func TestGardeNePrometPasCeQuiNEstPasFait(t *testing.T) {
	msg := gardeMoteurDemande("0.1.87", "0.1.84").Error()
	for _, promesse := range []string{"a venir", "bientot", "prochaine version", "bientôt"} {
		if strings.Contains(msg, promesse) {
			t.Errorf("le refus promet %q : un refus nomme un fait, pas une intention", promesse)
		}
	}
}

func TestManifesteSansVersionRefuseSansInventer(t *testing.T) {
	err := gardeMoteurDemande("0.1.87", "")
	if err == nil {
		t.Fatal("manifeste sans engine_version : accepté, alors que le script r6 ne saurait rien poser")
	}
	msg := err.Error()
	if !strings.Contains(msg, "manifeste") {
		t.Errorf("le refus ne nomme pas le manifeste en cause : %q", msg)
	}
	if strings.Contains(msg, strataVersion) {
		t.Errorf("le refus cite la constante %q comme si elle était la source : %q", strataVersion, msg)
	}
}

// Le filet de routage : une garde définie et jamais appelée ne refuse rien.
// Le script r6 écrit dans data/moe/logs/installation.log et jette son propre
// message ; la garde doit donc parler AVANT runStrataInstallStep.
func TestLeFluxAppelleLaGardeAvantLeScript(t *testing.T) {
	brut, err := os.ReadFile(filepath.Join("backend_moe_strata.go"))
	if err != nil {
		t.Fatalf("backend_moe_strata.go : %v", err)
	}
	src := string(brut)
	debut := strings.Index(src, "func moeStrataInstall(")
	if debut < 0 {
		t.Fatal("moeStrataInstall introuvable")
	}
	corps := src[debut:]
	appel := strings.Index(corps, "gardeMoteurDemande(r.Moteur, moteurDuManifeste(manifeste))")
	if appel < 0 {
		t.Fatal("moeStrataInstall n'appelle pas gardeMoteurDemande avec le manifeste embarqué")
	}
	script := strings.Index(corps, "runStrataInstallStep(moeHome(), script, args...)")
	if script < 0 {
		t.Fatal("l'appel au script r6 est introuvable : le filet doit être resserré")
	}
	if appel > script {
		t.Errorf("la garde parle après le script (appel %d > script %d) : le message de r6 masquerait le refus", appel, script)
	}
	if n := strings.Count(corps, "gardeMoteurDemande(r.Moteur, moteurDuManifeste(manifeste))"); n != 1 {
		t.Errorf("la garde est appelée %d fois dans le flux, attendu 1", n)
	}
}
