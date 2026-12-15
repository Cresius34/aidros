package aidros

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func jobMoteurVivant() bool {
	lcMu.Lock()
	defer lcMu.Unlock()
	return lcCur != nil && lcCur.Running
}

// arrêteLeJobMoteur demande l'arret du job, puis ATTEND QU'IL SOIT RANGE.
//
// Il rendait la main des que l'ANNULATION etait acceptee (engineCancelInstall
// rend vrai sur le simple appel de context.CancelFunc, engine_install.go:97-105 :
// il demande, il n'attend pas). Le job continuait donc de s'ecrire (journal du
// job, verrou, base) pendant que t.TempDir() menageait son dossier —
// « TempDir RemoveAll cleanup: unlinkat …: directory not empty », vu sur le
// runner ubuntu le 15/12, journal du job « test » de ci.yml.
//
// Attendre !jobMoteurVivant() est une PREUVE, pas un delai : cette lecture prend
// lcMu, et le defer de startLcJob (web_engine.go:88-97) tient ce verrou de
// « Running = false » jusqu'apres lcSave. lcSave, lcSaveLine, lcAppend, lcPhase,
// lcFail, lcDone ecrivent tous sous lcMu. Des que la lecture rend faux, plus
// aucune ecriture du job ne peut tomber dans le dossier.
func arrêteLeJobMoteur(t *testing.T, delai time.Duration) {
	t.Helper()
	limite := time.Now().Add(delai)
	demande := false
	for time.Now().Before(limite) {
		if !jobMoteurVivant() {
			return
		}
		if !demande && engineCancelInstall() {
			demande = true
		}
		time.Sleep(200 * time.Millisecond)
	}
	if jobMoteurVivant() {
		t.Errorf("le job du moteur est encore vivant apres %v : ses ecritures (journal du job, verrou, base) peuvent tomber pendant le menage du dossier temporaire du test", delai)
	}
}

func TestAucunJobMoteurNeSurvitAuMux(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)

	base := engineDownloadBase
	engineDownloadBase = httptest.NewServer(http.NotFoundHandler()).URL
	t.Cleanup(func() { engineDownloadBase = base })

	off := engineAutoInstallOff
	t.Cleanup(func() { engineAutoInstallOff = off })
	engineAutoInstallOff = false

	newWebMux()
	if !jobMoteurVivant() {
		t.Skip("aucun job moteur ne demarre sur cette machine : rien a attendre ici")
	}
	t0 := time.Now()
	arrêteLeJobMoteur(t, 20*time.Second)
	t.Logf("job arrete en %v", time.Since(t0).Round(10*time.Millisecond))

	if !isDir(home) {
		t.Errorf("le dossier temporaire a disparu sous nos pieds : %s", home)
	}
	// Le menage, joue ICI et pas seulement par t.TempDir() apres le test. Le
	// rouge du coureur (15/12, journal du job « test » de ci.yml) tombait la :
	// « TempDir RemoveAll cleanup: unlinkat /tmp/TestAucun…/001: directory not
	// empty », attribue à testing.go:1619 — donc sans nom de test, et sans que
	// le banc puisse le mordre. Le meme menage, dans le test, nomme le fautif.
	if err := os.RemoveAll(home); err != nil {
		t.Errorf("ménager le dossier du test échoue : %v — le job du moteur y écrivait encore en sortant", err)
	}
}

func TestInterrupteurMoteurAutoNestPasDuCodeMort(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AJEAN_HOME", home)

	base := engineDownloadBase
	engineDownloadBase = httptest.NewServer(http.NotFoundHandler()).URL
	t.Cleanup(func() { engineDownloadBase = base })

	off := engineAutoInstallOff
	t.Cleanup(func() { engineAutoInstallOff = off })

	engineAutoInstallOff = true
	engineAutoInstall()
	if jobMoteurVivant() {
		t.Error("l'interrupteur pose a vrai ne/arrete rien : la garde ne protete personne")
	}

	engineAutoInstallOff = false
	engineAutoInstall()
	if !jobMoteurVivant() {
		t.Error("interrupteur leve, aucun job ne demarre : engineAutoInstall ne se declenche plus, ce que la garde d avant protge n'existe plus")
	}
	arrêteLeJobMoteur(t, 20*time.Second)
}
