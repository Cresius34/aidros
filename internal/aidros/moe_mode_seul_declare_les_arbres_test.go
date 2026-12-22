package aidros

import (
	"strings"
	"testing"
)

func TestLeModeSeulDeclareLesArbresPosesALaMain(t *testing.T) {
	r6 := string(strataInstallScript)

	seul := corpsScriptPose(t, r6, "if($EngineOnly){\n    $buildPath=Join-Path $enginePath 'BUILD.json'")
	for _, aide := range []string{"AccepteArbrePose ", "AcceptePythonPose "} {
		if !strings.Contains(seul, aide) {
			t.Errorf("le mode moteur seul ne pose plus %s : un dossier posé à la main resterait éternellement refusé", aide)
		}
	}
	if avant, fin := strings.Index(seul, "AccepteArbrePose "), strings.Index(seul, "exit 0"); avant > fin {
		t.Errorf("le mode seul pose ses marqueurs (%d) après son exit (%d) : ils ne seraient jamais écrits", avant, fin)
	}
	if n := strings.Count(seul, "engine.sha256"); n != 0 {
		t.Errorf("le mode seul écrit le sha du moteur %d fois hors de sa propre extraction : il mesurerait ce qu'il n'a pas vérifié", n)
	}

	if !strings.Contains(r6, "if($lu -notmatch 'Python 3'){return}") {
		t.Error("le python posé à la main n'est plus interrogé : son marqueur dirait ce que personne n'a lu")
	}
	if !strings.Contains(r6, "if((Get-Content -LiteralPath (Join-Path $dossier 'VERSION') -Raw).Trim() -ne $versionAttendue){return}") {
		t.Error("la source posée à la main n'est plus confrontée au millésime épinglé : un arbre d'un autre temps serait accepté")
	}
	if n := strings.Count(r6, "Dossier source non gere conserve"); n != 1 {
		t.Errorf("le refus de la source apparaît %d fois dans r6, attendu 1", n)
	}
}

func corpsScriptPose(t *testing.T, script, enTete string) string {
	t.Helper()
	debut := strings.Index(script, enTete)
	if debut < 0 {
		t.Fatalf("en-tête %q introuvable dans le poseur incrusté", enTete)
	}
	fin := strings.Index(script[debut:], "\n}\r\n")
	if fin < 0 {
		fin = strings.Index(script[debut:], "\n}\n")
	}
	if fin < 0 {
		t.Fatalf("fin de bloc introuvable après %q", enTete)
	}
	return script[debut : debut+fin]
}
