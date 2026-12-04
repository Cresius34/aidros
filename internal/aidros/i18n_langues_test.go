package aidros

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Les langues de l'interface se déclarent à trois endroits, et rien ne les
// croisait : le dictionnaire (00a-i18n-data.js), la liste des langues proposées
// (LANG_NAMES dans 00b-i18n.js) et la liste blanche des valeurs de préférence
// acceptées par le serveur (webPrefsAllowed, clé « lang », dans ce paquet).
//
// Les deux premiers ne vivent que dans du texte ; le troisième est ici, sous mes
// yeux : webPrefsAllowed est une variable de ce paquet, un test peut la lire
// directement au lieu de la re-chasser à la regex.
//
// Ce que chaque désaccord coûte, mesuré à l'endroit qui refuse :
//   - une langue au dictionnaire sans LANG_NAMES : elle n'apparaît pas dans le
//     sélecteur (00b-i18n.js:113, la liste se construit depuis LANG_NAMES) ;
//   - une langue dans LANG_NAMES sans dictionnaire : currentLang() l'écarte
//     (00b-i18n.js:30 exige I18N[l]), elle s'affiche et retombe sur le français ;
//   - une langue absente de webPrefsAllowed : saveWebPrefs la JETTE SILENCIEUSEMENT
//     (web_prefs.go:56, « if !allowed[v] { continue } »). Le sélecteur l'accepte,
//     localStorage la garde, le serveur ne la rend jamais : le choix se perd au
//     prochain appareil — exactement le défaut que les préférences serveur
//     devaient corriger.

const fichierLanguesUI = "ui/src/js/00b-i18n.js"

func languesSelecteur(t *testing.T) map[string]bool {
	t.Helper()
	brut, err := os.ReadFile(fichierLanguesUI)
	if err != nil {
		t.Fatalf("relire %s : %v", fichierLanguesUI, err)
	}
	liste := regexp.MustCompile(`(?s)var LANG_NAMES\s*=\s*\{(.*?)\};`).FindStringSubmatch(string(brut))
	if liste == nil {
		t.Fatalf("%s : LANG_NAMES introuvable, le filet ne voit plus la liste des langues", fichierLanguesUI)
	}
	out := map[string]bool{}
	for _, m := range regexp.MustCompile(`([a-z]{2})\s*:\s*'`).FindAllStringSubmatch(liste[1], -1) {
		out[m[1]] = true
	}
	if n := len(out); n < 2 {
		t.Fatalf("%d langue(s) lue(s) dans LANG_NAMES, attendu au moins 2 : le sélecteur a-t-il changé de forme ?", n)
	}
	return out
}

func languesAcceptees() map[string]bool {
	out := map[string]bool{}
	for langue := range webPrefsAllowed["lang"] {
		out[langue] = true
	}
	return out
}

func triees(liste map[string]bool) []string {
	var vus []string
	for k := range liste {
		vus = append(vus, k)
	}
	sort.Strings(vus)
	return vus
}

func TestLanguesDeclareesAuxTroisEndroits(t *testing.T) {
	dico := clesI18N(t)
	selecteur := languesSelecteur(t)
	acceptees := languesAcceptees()

	if n := len(acceptees); n < 2 {
		t.Fatalf("webPrefsAllowed[\"lang\"] ne connaît que %d langue(s) : le filet ne garde plus rien", n)
	}

	var silencieuses []string
	for _, langue := range triees(selecteur) {
		if !acceptees[langue] {
			silencieuses = append(silencieuses, langue)
		}
	}
	if len(silencieuses) > 0 {
		t.Errorf("%d langue(s) proposée(s) par le sélecteur sur %d, et refusée(s) par le serveur : le choix de l'humain reste en localStorage et ne passe jamais côté serveur, il disparaît au prochain appareil. web_prefs.go, webPrefsAllowed, clé « lang » : %v",
			len(silencieuses), len(selecteur), silencieuses)
	}

	var absentesDuDico []string
	for _, langue := range triees(selecteur) {
		if len(dico[langue]) == 0 {
			absentesDuDico = append(absentesDuDico, langue)
		}
	}
	if len(absentesDuDico) > 0 {
		t.Errorf("%d langue(s) dans LANG_NAMES sans bloc dans le dictionnaire : le sélecteur la propose, currentLang() l'écarte, l'écran retombe sur le français : %v",
			len(absentesDuDico), absentesDuDico)
	}

	var invisibles []string
	for _, langue := range triees(mapDictionnaire(dico)) {
		if !selecteur[langue] {
			invisibles = append(invisibles, langue)
		}
	}
	if len(invisibles) > 0 {
		t.Errorf("%d bloc(s) de langue dans le dictionnaire sans entrée dans LANG_NAMES : %d langues traduites que personne ne peut choisir — 00b-i18n.js, LANG_NAMES : %v",
			len(invisibles), len(invisibles), invisibles)
	}

	t.Logf("langues : %d au dictionnaire, %d au sélecteur, %d acceptées par le serveur — %s",
		len(dico), len(selecteur), len(acceptees), strings.Join(triees(selecteur), " "))
}

func mapDictionnaire(dico map[string]map[string]bool) map[string]bool {
	out := map[string]bool{}
	for langue := range dico {
		out[langue] = true
	}
	return out
}
