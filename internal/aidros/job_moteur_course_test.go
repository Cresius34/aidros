package aidros

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func jobMoteurVivant() bool {
	lcMu.Lock()
	defer lcMu.Unlock()
	return lcCur != nil && lcCur.Running
}

func arrêteLeJobMoteur(t *testing.T, delai time.Duration) {
	t.Helper()
	limite := time.Now().Add(delai)
	for time.Now().Before(limite) {
		if !jobMoteurVivant() {
			return
		}
		if engineCancelInstall() {
			return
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
