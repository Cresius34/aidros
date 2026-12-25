package aidros

// poseur_marqueurs_test.go — le poseur du moteur admet-il les deux noms de ses marqueurs ?
//
// POURQUOI CE FILET, et pourquoi il lit la VARIABLE et non le fichier.
// moe_portable_install.ps1 est incrusté par //go:embed (backend_moe_strata.go:82) et posé
// sur le disque à l'installation (ligne 699, avec un BOM ajouté par le Go). Aucun test Go
// ne le jouait (mesuré : `git grep moe_portable_install` dans *_test.go, MUET) : avant
// celui-ci, on pouvait écrire un seul nom dans le poseur et la suite entière restait verte.
//
// Ce qui est en jeu est plus cher qu'une fuite : le poseur JETTE l'installation sur un
// poste d'avant si un marqueur lui manque. Mesuré dans le fichier :
//   « Dossier source non gere conserve. Choisir un dossier TEST propre. »
//   « Python existant non gere conserve. »
// Un poste qui a déjà son moteur, son Python, ses sources, et qui voit son installation
// REFUSÉE. La panne n'est pas douce, elle est un refus, et elle arrive chez l'humain.
//
// ⚠ strataInstallScript est le contenu INCrusté À LA COMPILATION : ce filet vérifie donc
//   ce que l'exe en service EMPORTERA, pas seulement ce qui est sur le disque. Un chemin
//   en dur n'aurait rien garanti de tel — et un filet qui lit un fichier par son nom peut
//   mourir d'un `git mv` (la leçon de filets-lisent-nom-fichier).

import (
	"strings"
	"testing"
)

// Les six paires de marqueurs du poseur, telles qu'il les nomme entre apostrophes.
var pairesMarqueursPoseur = [][2]string{
	{".aidros-source-sha256", ".ajean-source-sha256"},
	{".aidros-installing", ".ajean-installing"},
	{".aidros-engine-sha256", ".ajean-engine-sha256"},
	{".aidros-engine-unpack", ".ajean-engine-unpack"},
	{".aidros-python", ".ajean-python"},
	{".aidros-python-installing", ".ajean-python-installing"},
}

// TestPoseurAdmetLesDeuxNomsDeMarqueurs : chaque marqueur est écrit sous le nom NEUF et
// ADMIS sous l'ANCIEN. Le nom d'hier doit rester présent dans le script, sinon un poste
// d'avant — dont les marqueurs sont les siens, gravés par un poseur d'hier — relance une
// installation qui se termine en refus.
func TestPoseurAdmetLesDeuxNomsDeMarqueurs(t *testing.T) {
	if len(strataInstallScript) == 0 {
		t.Fatal("le poseur incrusté est vide : le //go:embed ne trouve plus son fichier")
	}
	script := string(strataInstallScript)

	for _, p := range pairesMarqueursPoseur {
		neuf, avant := "'"+p[0]+"'", "'"+p[1]+"'"
		if !strings.Contains(script, neuf) {
			t.Errorf("le poseur ne nomme plus %s : un poste d'AUJOURD'HUI réécrirait tout son moteur", p[0])
		}
		if !strings.Contains(script, avant) {
			t.Errorf("le poseur a perdu %s : sur un poste d'avant, son marqueur d'hier se lit comme ABSENT — installation REFUSÉE ou moteur re-dépacké", p[1])
		}
	}

	// Les deux fonctions qui implémentent la règle. Sans elles, le script retombe sur un
	// Test-Path d'un seul nom, et le cas « poste d'avant » se casse en silence.
	for _, fn := range []string{"function ResoutMarqueur(", "function MarqueurLa(", "function ResoutNomFichier("} {
		if !strings.Contains(script, fn) {
			t.Errorf("%s absente du poseur : la règle « écrire le neuf, lire les deux » n'est plus implémentée là où elle protège l'installation", fn)
		}
	}

	// ⭐ LE CONTRAT Go ↔ POSEUR. Le Go ÉCRIT le wrapper sous un nom (backend_moe_strata.go,
	// nomWrapperSetup), le poseur le CHERCHE et l'APPELLE. Les deux vivent dans des mondes
	// que le compilateur ne recoupe pas : le Go est compilé, le .ps1 est un fichier posé.
	// Un désaccord ne se voit qu'à l'installation, chez l'humain. C'est le même trou que
	// bump-llamacpp (51c9e45) : une chaîne lue par un outillage que personne ne compile.
	if !strings.Contains(script, "'"+nomWrapperSetup+"'") {
		t.Errorf("le poseur ne nomme pas %q : le Go vient d'écrire ce fichier et le poseur le chercherait ailleurs", nomWrapperSetup)
	}
	if !strings.Contains(script, "'"+nomWrapperSetupAvant+"'") {
		t.Errorf("le poseur a perdu %q : un poste d'avant dont le wrapper n'a jamais été remplacé ne serait plus trouvé", nomWrapperSetupAvant)
	}
	// L'argument du manifeste : le poseur le PASSE, le wrapper le CONSOMME. Les deux noms
	// côté wrapper, puisque le poseur posé peut être celui d'hier ; le nom NEUF côté
	// poseur, puisque c'est lui qui est récrit à chaque installation.
	if !strings.Contains(script, "--aidros-manifest") {
		t.Errorf("le poseur ne passe plus --aidros-manifest : le wrapper refuserait de démarrer")
	}
	if !strings.Contains(string(strataSetupWrapper), "--aidros-manifest") {
		t.Error("le wrapper incrusté n'accepte plus --aidros-manifest : le poseur d'aujourd'hui l'appellerait en vain")
	}
	if !strings.Contains(string(strataSetupWrapper), "--ajean-manifest") {
		t.Error("le wrapper incrusté n'accepte plus --ajean-manifest : un poseur d'hier, laissé en place par une installation coupée, l'appellerait en vain")
	}
	// Le fichier d'ÉTAT que le wrapper écrit : il survit à l'installation, contrairement au
	// wrapper et au poseur, qui sont récrits. Il doit donc admets l'ancien.
	if !strings.Contains(string(strataSetupWrapper), "ajean-settings.json") {
		t.Error("le wrapper ne nomme plus le fichier de réglages d'hier : un poste qui a installé avec le binaire d'hier perdrait ses réglages")
	}

	// Les trois REFUS du poseur, nommés : ce sont eux qui tombent sur l'humain. Le filet
	// les garde pour qu'on ne les retire pas à la légère en croyant simplifier. Le refus
	// du sha d'un control d'avant en est sorti le 25/12/2026 : il condamnait le poste à
	// chaque publication, alors que l'arbre marqué est le nôtre et se re-déplie.
	for _, refus := range []string{
		"Dossier source non gere conserve.",
		"Depliage des sources termine sans marqueur a jour.",
		"Python existant non gere conserve.",
	} {
		if !strings.Contains(script, refus) {
			t.Errorf("le refus %q a disparu du poseur : vérifier qu'il n'a pas été remplacé par un silence", refus)
		}
	}
}

// TestPoseurResteSansAccentsDansLeCode : le poseur est posé SANS que le Go n'ajoute le BOM
// avant nos lignes (le BOM est ajouté par le Go à la ligne 699, donc l'EXÉCUTION est
// protégée), mais le fichier source, lui, est en UTF-8 sans BOM. Mes lignes dans ce fichier
// sont donc en ASCII PUR : un accent y est une loterie de jeu de caractères selon la console
// qui le lit. Vérifié sur les octets, pas sur l'intention.
func TestPoseurResteSansAccentsDansLeCode(t *testing.T) {
	if len(strataInstallScript) == 0 {
		t.Fatal("le poseur incrusté est vide")
	}
	// Les deux accents PRÉEXISTANTS du fichier (deux « « », 4 octets) sont tolérés et
	// nommés : ce qui ne doit pas grandir, c'est le nombre d'octets hors ASCII de MES
	// lignes. Mesuré le 27/11 avant mon lot : 4. Si un jour ce nombre bouge, relire qui
	// a écrit quoi — un accent dans un fichier posé sans BOM se rend « DATÃ‰ » à l'écran.
	horsAscii := 0
	for _, b := range strataInstallScript {
		if b > 127 {
			horsAscii++
		}
	}
	if horsAscii > 4 {
		t.Errorf("%d octets hors ASCII dans le poseur (4 = les deux accents préexistants, mesuré le 27/11) : un caractère hors ASCII dans un fichier posé sans BOM se rend mal à l'écran selon la console", horsAscii)
	}
}
