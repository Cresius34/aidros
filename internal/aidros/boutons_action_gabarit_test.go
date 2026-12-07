package aidros

// Les boutons d'action du menu latéral se reconnaissent, ou ils ne sont pas des boutons.
//
// Le défaut, vu à l'œil sur la capture de l'humain le 7/12 : « le texte dans
// registry rend très mal ». La cause n'est pas le texte, c'est une classe. Les
// Treize règles CSS qui font un bouton de « Allumer le registre » et « Ouvrir la
// fenêtre d'appairage » sont toutes écrites `.slist>.switchrow.sw-action` :
// l'élément doit porter LES DEUX classes. Ces deux boutons-là ne portaient que
// `sw-action` et, de comble, étaient ENFANTS d'un `.switchrow` — la règle exige
// un même élément, jamais un parent. Résultat mesuré : aucune des treize règles
// ne les touchait, ils sortaient en gris, sans style, collés à une ligne d'état.
//
// Le filet ne peut pas se contenter de chercher la classe `sw-action` : trois
// boutons la portent hors d'un `.slist` (le bouton « Ajouter » d'un voisin, dans
// sa ligne de saisie), et les règles `.slist>` ne les atteignent pas davantage —
// leur ajouter `switchrow` leur imposerait un `display:flex` de 34 px au milieu
// d'une rangée de champs. La liste des exceptions est donc ÉCRITE, avec sa
// raison : un bouton nu qui surgit ailleurs rougit.

import (
	"regexp"
	"strings"
	"testing"
)

func TestBoutonsActionDuGabaritSontStylés(t *testing.T) {
	gabarit := sourceGabaritDeLInterface(t)
	css, _ := lireInterface(t)

	if n := strings.Count(css, ".slist>.switchrow.sw-action"); n < 8 {
		t.Fatalf("%d règles CSS .slist>.switchrow.sw-action : la table des boutons d'action a changé de forme, ce filet ne garde plus rien", n)
	}

	horsSlist := map[string]string{
		"peerAdd()": "le bouton « Ajouter » d'un voisin : il vit dans la ligne de saisie (.api-line), hors d'un .slist — les règles .slist> ne l'atteignent pas, lui imposer switchrow lui donnerait un display:flex de 34 px au milieu de ses champs",
	}

	var nus []string
	for _, m := range regexp.MustCompile(`(?s)<button[^>]*class="([^"]*)"[^>]*>`).FindAllStringSubmatch(gabarit, -1) {
		classes := m[1]
		if !strings.Contains(classes, "sw-action") {
			continue
		}
		if strings.Contains(classes, "switchrow") {
			continue
		}
		bouton := m[0]
		exception := false
		for appelee := range horsSlist {
			if strings.Contains(bouton, appelee) {
				exception = true
				break
			}
		}
		if !exception {
			nus = append(nus, regexp.MustCompile(`\s+`).ReplaceAllString(bouton, " "))
		}
	}
	if len(nus) > 0 {
		t.Errorf("%d bouton d'action sans la classe switchrow : aucune des règles .slist>.switchrow.sw-action ne le stylera, il sortira en gris sans allure de bouton : %v", len(nus), nus)
	}

	for appelee, raison := range horsSlist {
		if !strings.Contains(gabarit, appelee) {
			t.Errorf("l'exception %q ne correspond plus à rien dans le gabarit : la liste des boutons hors .slist est à reprendre (%s)", appelee, raison)
		}
	}

	boutonAppairage := regexp.MustCompile(`(?m)^.*data-i18n="cluster\.pair_help".*$`).FindString(gabarit)
	if boutonAppairage == "" {
		t.Fatal("rien n'explique plus à quoi sert la fenêtre d'appairage : son explication a quitté le gabarit")
	}
	if !strings.Contains(boutonAppairage, `id="cluster-pair"`) || !strings.Contains(boutonAppairage, `class="switchrow sw-action"`) {
		t.Error("l'explication de la fenêtre d'appairage ne siège plus DANS le bouton portant les deux classes switchrow sw-action : la règle .slist>.switchrow.sw-action ne le stylerait plus, il sortirait en gris sans allure de bouton")
	}
	if strings.Contains(boutonAppairage, `<div class="switchrow"`) {
		t.Error("une ligne .switchrow nue entoure encore les boutons du registre : ils en deviendraient ENFANTS et la règle .slist>.switchrow.sw-action, qui exige un seul et même élément, ne les atteindrait plus")
	}
}
