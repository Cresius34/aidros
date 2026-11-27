package aidros

// temporaires_marque_test.go — les fichiers temporaires s'écrivent sous le nom neuf et
// se RAMASSENT sous les deux.
//
// POURQUOI CE FILET. Ces préfixes servent à deux choses : ÉCRIRE un fichier, et BALAYER
// les reliquats d'un process tué. Le premier usage se voit tout de suite (un fichier
// change de nom, personne s'en plaint). Le second ne fait AUCUNE panne quand on
// l'oublie : le dossier `ajean-cu-*` abandonné dans /tmp par un Chrome tué n'est plus
// jamais ramassé, et rien ne le dit. Le code tourne, le disque se remplit. Une fuite ne
// rougit jamais toute seule.
//
// Aucun test ne nommait ces préfixes avant celui-ci (mesuré : `git grep` des sept noms
// dans *_test.go, muet). La suite entière serait restée verte sur un renommage qui
// laisse une fuite derrière lui.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSweepProfilChromeRamasseLesDeuxNoms : le VRAI balayage, joué sur de vrais dossiers
// posés dans le vrai dossier temporaire, avec un âge assez vieux pour mordre.
//
// ⚠ sweepStaleCUDirs lit os.TempDir(), pas un t.TempDir() : on ne peut pas le lui faire
// lire sur un dossier à nous. On pose donc nos dossiers là où il regarde, et on les
// RETIRE nous-mêmes (defer) pour ne pas laisser de traces sur le poste.
func TestSweepProfilChromeRamasseLesDeuxNoms(t *testing.T) {
	tmp := os.TempDir()
	vieux := time.Now().Add(-2 * time.Hour)

	poses := []string{
		aidrosProfilChromeNom + "test-neuf",
		ajeanProfilChromeAvant + "test-vieux",
		"aidros-cu-sans-rapport-trop-jeune", // ne doit PAS partir : trop récent
	}
	for _, n := range poses {
		p := filepath.Join(tmp, n)
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatalf("mkdir %s : %v", p, err)
		}
		defer os.RemoveAll(p)
		if err := os.Chtimes(p, vieux, vieux); err != nil {
			t.Fatalf("chtimes %s : %v", p, err)
		}
	}
	// Le troisième ne doit pas être vieux : c'est le contre-exemple qui empêche le test
	// d'être vert si le balayage supprimait TOUT ce qui porte notre préfixe.
	jeune := filepath.Join(tmp, poses[2])
	if err := os.Chtimes(jeune, time.Now(), time.Now()); err != nil {
		t.Fatalf("chtimes %s : %v", jeune, err)
	}

	sweepStaleCUDirs()

	// Les deux générations, assez vieilles, doivent avoir disparu.
	for _, n := range poses[:2] {
		if _, err := os.Stat(filepath.Join(tmp, n)); !os.IsNotExist(err) {
			t.Errorf("%s est encore là après le balayage : le renommage a laissé une fuite — "+
				"le balayage n'admet plus ce préfixe (err=%v)", n, err)
		}
	}
	// Le trop jeune doit être intact : le balayage ne doit pas tout raser.
	if _, err := os.Stat(jeune); err != nil {
		t.Errorf("%s : le balayage a supprimé un profil trop récent : %v", jeune, err)
	}
}

// TestGardeProfilChromeNommeLesDeux : la garde, sur des noms réels et sur des
// contre-exemples. Sans les contre-exemples, elle serait verte en acceptant n'importe
// quoi — donc en supprimant n'importe quel dossier du dossier temporaire.
func TestGardeProfilChromeNommeLesDeux(t *testing.T) {
	for _, nom := range []string{
		aidrosProfilChromeNom + "abc123",  // écrit aujourd'hui
		ajeanProfilChromeAvant + "abc123", // écrit hier, doit être ramassé aussi
	} {
		if !sousNomProfilChrome(nom) {
			t.Errorf("le balayage ne reconnaît pas %q : ce profil abandonné resterait sur le disque à chaque tour", nom)
		}
	}
	// Contre-exemples. Sans eux, la garde serait verte en acceptant n'importe quoi —
	// donc en rasant le dossier temporaire de l'humain. « aidros-cu » SANS le tiret du
	// suffixe est le plus fin : il ressemble, et ne doit pas être pris.
	for _, nom := range []string{"chrome-profile-x", "aidros-cu", "ajean-cu", "Cache", "aidros-workspace", ""} {
		if sousNomProfilChrome(nom) {
			t.Errorf("le balayage reconnaît %q, qui n'est pas un profil Chrome abandonné : il serait supprimé", nom)
		}
	}
}

// TestGlobsSortiesEtMajAdmettentLancien : la sortie entière d'un shell trop long et le
// téléchargement d'une mise à jour coupée s'écrivent sous le nom neuf et se RAMASSENT
// sous les deux.
func TestGlobsSortiesEtMajAdmettentLancien(t *testing.T) {
	// 1. Les deux constantes de glob EXISTENT et portent les deux noms, en DUR.
	if cmdOutputGlob != "aidros-sortie-*.txt" {
		t.Errorf("la sortie de shell s'écrit %q, attendu %q", cmdOutputGlob, "aidros-sortie-*.txt")
	}
	if cmdOutputGlobAvant != "ajean-sortie-*.txt" {
		t.Errorf("le glob d'avant vaut %q, attendu %q : les sorties d'hier ne seraient plus ramassées",
			cmdOutputGlobAvant, "ajean-sortie-*.txt")
	}

	// 2. Le glob d'avant est RÉELLEMENT CONSULTÉ. Une constante déclarée et jamais lue
	// est une promesse, pas un ramassage (la leçon des deux fonctions que personne
	// n'appelait, le 26/11). Lu dans le source, comme marque_os_test.go.
	//
	// ⚠ Ces fichiers sont lus PAR LEUR NOM. S'ils bougent un jour, ce n'est pas le filet
	//   qui est faux : c'est son t.Fatalf qui doit dire le chemin OBTENU.
	for _, c := range []struct {
		fichier, motif, quoi string
	}{
		{"chat_tools_output.go", "filepath.Glob(filepath.Join(os.TempDir(), cmdOutputGlobAvant))",
			"le glob des sorties d'hier"},
		{"sys_update.go", `".ajean-update*.tmp"`,
			"le glob des téléchargements de mise à jour d'hier"},
	} {
		chemin := filepath.Join("..", "..", "internal", "aidros", c.fichier)
		b, err := os.ReadFile(chemin)
		if err != nil {
			t.Fatalf("source introuvable : %s : %v", chemin, err)
		}
		if !strings.Contains(string(b), c.motif) {
			t.Errorf("%s : %s n'est pas consulté — le renommage laisse une fuite sans un mot",
				chemin, c.quoi)
		}
	}
}
