package aidros

import (
	"regexp"
	"strings"
	"testing"
)

var gardeAppelé = regexp.MustCompile(`typeof\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*[!=]==?\s*['"]function['"]\s*\)\s*[A-Za-z_$][A-Za-z0-9_$]*\s*\(`)

var définitionsConnues = []*regexp.Regexp{
	regexp.MustCompile(`(?m)^\s*(?:async\s+)?function\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*\(`),
	regexp.MustCompile(`(?m)^\s*(?:const|let|var)\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*=`),
	regexp.MustCompile(`(?m)^\s*window\.([A-Za-z_$][A-Za-z0-9_$]*)\s*=`),
	regexp.MustCompile(`(?m)^\s*class\s+([A-Za-z_$][A-Za-z0-9_$]*)\b`),
	regexp.MustCompile(`(?m)^\s*(?:import|export\s+default)\s+.*\b([A-Za-z_$][A-Za-z0-9_$]*)\b\s*[=(]`),
}

func TestChaqueFonctionGardéeParTypofEstDéfinie(t *testing.T) {
	sources := sourcesJavaScript(t)

	appels := map[string]string{}
	définitions := map[string]bool{}
	for chemin, texte := range sources {
		for _, re := range définitionsConnues {
			for _, m := range re.FindAllStringSubmatch(texte, -1) {
				définitions[m[1]] = true
			}
		}
		if strings.Contains(chemin, ".min.js") {
			continue
		}
		for _, m := range gardeAppelé.FindAllStringSubmatch(texte, -1) {
			if _, vu := appels[m[1]]; !vu {
				appels[m[1]] = chemin
			}
		}
	}

	if n := len(appels); n < 10 {
		t.Fatalf("%d garde(s) `typeof X === 'function'` suivi de son appel trouvé(s), attendu au moins 10 : le motif ne mord plus, le filet ne garde rien", n)
	}

	var orphelines []string
	for nom, où := range appels {
		if !définitions[nom] {
			orphelines = append(orphelines, nom+" ("+où+")")
		}
	}
	if len(orphelines) > 0 {
		t.Errorf("%d fonction(s) appelée(s) sous garde `typeof X === 'function'` sans définition nulle part : %s. Le garde avale l'absence en silence : le bouton s'affiche et ne fait rien.",
			len(orphelines), strings.Join(orphelines, ", "))
	}
}

func TestLeGardeDuBoutonInstallerLeMoteurParle(t *testing.T) {
	sources := sourcesJavaScript(t)

	var modèle string
	for chemin, texte := range sources {
		if strings.HasSuffix(chemin, "07-models.js") {
			modèle = texte
		}
	}
	if modèle == "" {
		t.Fatal("07-models.js introuvable : le filet ne garde plus rien")
	}

	corps := regexp.MustCompile(`(?s)function\s+beWarnInstall\s*\(\s*\)\s*\{[\s\S]{0,900}?\n\}`).FindString(modèle)
	if corps == "" {
		t.Fatal("beWarnInstall introuvable : le bouton « Installer le moteur » n'a plus de fonction")
	}
	for _, attendue := range []string{"closeModal", "lc-details", "engRepair"} {
		if !strings.Contains(corps, attendue) {
			t.Errorf("beWarnInstall ne nomme plus %s : la chaîne du bouton est coupée", attendue)
		}
	}
}
