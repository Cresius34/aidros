package aidros

// Le 8/12, la carte « Mémoire sémantique » a disparu de l'interface sans un mot
// à l'écran : ni erreur, ni bandeau, ni requête. La cause n'était pas l'appel,
// pas la route, pas le masque — elle était l'ORDRE des fichiers dans le script
// assemblé. Ce fichier tient ce contrat, et lui seul.
//
// Le générateur (tools/assemble-ui) concatène ui/src/js/NN-*.js dans l'ordre des
// numéros. Il en fait UN SEUL script. Or un « let » ou un « const » de premier
// niveau n'est initialisé qu'À SA LIGNE : le lire avant, c'est la zone morte de
// temporalité, une ReferenceError. « 06-settings.js » définit loadAll et
// l'appelle tout nu, au premier niveau, bien avant la première ligne de
// « 11-memory.js ». Donc toute variable de 11-memory.js lue par un chargeur
// AVANT son premier await meurt en silence : loadAll enveloppe ses chargeurs
// dans Promise.allSettled, qui avale les rejets sans les montrer.
//
// Ce que ça coûtait, mesuré le 8/12 au soir et rejoué le 9/12 dans Node : avec
// « let », loadSemantic n'entrait JAMAIS (0 entrée effective, la carte restait
// display:none) ; avec « var », 1 entrée, la carte se montre. Le « var » est
// hoisté et initialisé à undefined : la lecture réussit, la garde ne mord pas
// au premier appel, le chargeur travaille.
//
// Le filet lit ui/index.html, le GÉNÉRÉ, et non ui/src/js : c'est le généré qui
// est embarqué et servi, et c'est l'assemblage qui crée l'ordre. Un test sur la
// seule source ne verrait pas le désordre.

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// leScriptAssemble relit le script unique tel qu'il part au navigateur.
func leScriptAssemble(t *testing.T) string {
	t.Helper()
	brut, err := os.ReadFile("ui/index.html")
	if err != nil {
		t.Fatalf("relire le servi ui/index.html : %v", err)
	}
	return string(brut)
}

// ligneDans rend le numéro de ligne d'un décalage, pour que l'ORDRE se mesure et
// ne se déduise pas d'une lecture. Le décalage, et non une ancre : la même ancre
// peut revenir ailleurs dans le servi, et le premier exemplaire vu n'est pas
// forcément celui de premier niveau que l'amorce représente.
func ligneDans(texte string, decalage int) int {
	return strings.Count(texte[:decalage], "\n") + 1
}

// TestLesVariablesLuesAuPremierAppelSontHoistables tient l'ordre que l'assemblage
// impose. Il refuse deux choses, et les deux ont coûté une séance :
//   - une variable de 11-memory.js lue avant le premier await de loadSemantic,
//     déclarée en « let » ou « const » : zone morte, chargeur tué, rejet avalé,
//     carte absente sans un mot ;
//   - l'appel nu de loadAll qui a disparu du premier niveau : sans lui la carte
//     ne se chargerait plus qu'au battement du minuteur, et le « var » ne
//     gardait plus rien.
func TestLesVariablesLuesAuPremierAppelSontHoistables(t *testing.T) {
	servi := leScriptAssemble(t)

	// 1. L'AMORCE. loadAll() part tout nu, au premier niveau du script, dans
	// 06-settings.js. C'est elle qui appelle loadSemantic avant que 11-memory.js
	// ait été évalué : sans elle, rien de ce qui suit ne sert à rien.
	amorce := regexp.MustCompile(`(?m)^\t*loadAll\(\);`).FindStringIndex(servi)
	if amorce == nil {
		t.Fatal("aucun appel nu de loadAll() au premier niveau : la carte ne se chargerait qu'au battement du minuteur")
	}
	ligneAmorce := ligneDans(servi, amorce[0])

	// 2. LES VARIABLES LUES AVANT LE PREMIER AWAIT. Le corps de loadSemantic,
	// jusqu'à son premier await : tout ce qui précède s'exécute en synchrone,
	// donc au moment de l'amorce. Un identifiant de 11-memory.js qui y apparaît
	// doit être hoistable.
	corps := regexp.MustCompile(`(?s)async function loadSemantic\(\)\s*\{(.{0,400}?)(?:await|jfetch)`).FindStringSubmatch(servi)
	if corps == nil {
		t.Fatal("loadSemantic introuvable dans le servi, ou sans await : le filet ne peut plus délimiter la partie synchrone")
	}
	var avantAwait []string
	for _, mot := range []string{"SEM_EN_COURS", "SEM_DEPART_DEMANDE", "SEM_DERNIER", "SEM_CFG", "SEM_DONNEES", "SEM_TIMER"} {
		if strings.Contains(corps[1], mot) {
			avantAwait = append(avantAwait, mot)
		}
	}
	if len(avantAwait) == 0 {
		t.Error("aucune variable de la carte lue avant le premier await de loadSemantic : le filet ne garde plus rien, vérifier que la partie synchrone est bien là")
	}
	for _, mot := range avantAwait {
		// La déclaration de premier niveau, telle qu'elle est dans le servi. Un
		// mot-clé est exigé : sans lui, une simple affectation de premier niveau
		// (« SEM_EN_COURS=false; ») se lirait comme une déclaration, et le filet
		// rougirait sur du code qui n'a rien d'illégal. Le chevron autorise le « = » :
		// une déclaration peut aligner plusieurs noms (« var A=false,B=0; »), et le
		// second nom n'est joignable qu'en traversant le premier « = ».
		// FindStringSubmatchIndex, et non Index(decl[0]) : le texte déclaré se retrouve aussi dans des
		// affectations indentées, ce qui rendrait la ligne d'une affectation pour
		// la ligne de la déclaration.
		loc := regexp.MustCompile(`(?m)^(let|const|var)\s+[^\n;{]*\b` + mot + `\b\s*=`).FindStringSubmatchIndex(servi)
		if loc == nil {
			t.Errorf("%s : aucune déclaration de premier niveau dans le servi : la carte lirait une variable inconnue", mot)
			continue
		}
		motCle := servi[loc[2]:loc[3]]
		ligneDecl := ligneDans(servi, loc[0])
		if motCle != "var" && ligneDecl < ligneAmorce {
			continue // « let » déclaré avant l'amorce : hors zone morte, il a raison.
		}
		if motCle != "var" {
			t.Errorf("%s est déclaré en %s ligne %d, et loadAll() part ligne %d : lu avant son premier await, le chargeur meurt en zone morte, Promise.allSettled avale le rejet et la carte reste cachée sans un mot — déclarer en var", mot, motCle, ligneDecl, ligneAmorce)
		}
	}

	// 3. L'ORDRE EST CE QUI FAIT LE RISQUE. 11-memory.js est assemblé APRÈS
	// 06-settings.js : c'est la concatenation qui crée la zone morte. Si un
	// renommage de fichier change l'ordre, le « var » ne suffit plus à rien
	// d'être lu : le filet le dit, pour ne pas laisser croire que la correction
	// tient sans l'ordre.
	if strings.Index(servi, "async function loadAll()") > strings.Index(servi, "async function loadSemantic()") {
		t.Error("loadAll est assemblé après loadSemantic : l'ordre des fichiers JS a changé, vérifier que les chargeurs existent avant l'amorce")
	}

	if t.Failed() {
		t.Logf("amorce loadAll() ligne %d ; variables lues avant le premier await : %s",
			ligneAmorce, strings.Join(avantAwait, ", "))
		return
	}
	t.Logf("amorce loadAll() ligne %d ; variables lues avant le premier await : %s ; toutes hoistables",
		ligneAmorce, strings.Join(avantAwait, ", "))
}
