package aidros

import (
	"strings"
	"testing"
)

func TestLeCatalogueNommeLePlusRecentDeChaqueForme(t *testing.T) {
	f := &feedStrata{}
	f.ShapeEngines.Packages = []paquetStrata{
		{Shape: "NemoChonk", Version: "0.1.90", Backend: "hip", Platform: "windows-x86_64", Archs: []string{"gfx1201"}},
		{Shape: "NemoChonk", Version: "0.1.91", Backend: "hip", Platform: "windows-x86_64", Archs: []string{"gfx1201"}},
		{Shape: "Q4 Lite", Version: "0.1.88", Backend: "hip", Platform: "windows-x86_64", Archs: []string{"gfx1201"}},
		{Shape: "NemoChonk", Version: "0.2.00", Backend: "hip", Platform: "linux-x86_64", Archs: []string{"gfx1201"}},
		{Shape: "NemoChonk", Version: "0.9.99", Backend: "cuda", Platform: "windows-x86_64", Archs: []string{"sm_89"}},
		{Shape: "NemoChonk", Version: "0.8.88", Backend: "cuda", Platform: "windows-x86_64", Archs: []string{"gfx1201"}},
		{Shape: "NemoChonk", Version: "0.1.93", Backend: "hip", Platform: "windows-x86_64", Archs: []string{"gfx1030"}},
	}

	got := derniersDuCatalogue(f, "windows-x86_64", "hip", "gfx1201")
	if len(got) != 2 {
		t.Fatalf("%d formes, 2 attendues : %v", len(got), got)
	}
	if got["nemochonk"] != "0.1.91" {
		t.Errorf("nemochonk : %q, 0.1.91 attendu — le plus récent de la carte passerait avant ou après par erreur", got["nemochonk"])
	}
	if got["q4lite"] != "0.1.88" {
		t.Errorf("q4lite : %q, 0.1.88 attendu", got["q4lite"])
	}

	if vide := derniersDuCatalogue(nil, "windows-x86_64", "hip", "gfx1201"); len(vide) != 0 {
		t.Errorf("feed absent : %v, une carte vide attendue — labsence ne doit pas devenir un zero", vide)
	}
	if vide := derniersDuCatalogue(f, "", "hip", "gfx1201"); len(vide) != 0 {
		t.Errorf("plateforme absente : %v, une carte vide attendue", vide)
	}

	aliment := feedDeTest(t)
	catalogue := derniersDuCatalogue(aliment, "windows-x86_64", "hip", "gfx1201")
	for forme, version := range catalogue {
		for _, p := range aliment.ShapeEngines.Packages {
			if normaliseForme(p.Shape) != forme || p.Platform != "windows-x86_64" || p.Backend != "hip" {
				continue
			}
			if !paquetNommeLaCarte(p, "gfx1201") {
				continue
			}
			if cmpVersion(p.Version, version) > 0 {
				t.Errorf("le catalogue rend %q pour %s alors que le fabricant nomme %q pour cette carte", version, forme, p.Version)
			}
		}
	}
}

func TestLInterfaceAnnonceCeQueLeCatalogueNomme(t *testing.T) {
	modeles := sourceJs(t, "07-models.js")

	if !strings.Contains(modeles, "beMoeCatalogue = lc.catalogue") {
		t.Error("la cle catalogue de l'interface n'est plus lue : la notification ne saurait plus rien, le reste de la fonction ne jugerait rien")
	}
	note := corpsFonction(t, modeles, "function moeNoteCatalogue(")
	for _, attendu := range []string{"beMoeCatalogue", "moeFormeDuMoteur(m)", "moeVersionCompare", "moe.catalogue_plus_recent", "moe.catalogue_control_plus_recent", "m.control"} {
		if !strings.Contains(note, attendu) {
			t.Errorf("moeNoteCatalogue ne contient plus %q : l'humain ne saurait plus que le catalogue du fabricant nomme plus recent que son moteur pose", attendu)
		}
	}
	if n := strings.Count(note, "return"); n < 4 {
		t.Errorf("moeNoteCatalogue ne rend %d fois, 4 attendues : labsence du catalogue ne serait plus une absence", n)
	}
	for _, sens := range []string{
		"moeVersionCompare(String((m.mill||'')), String(neuf)) < 0",
		"moeVersionCompare(String(m.control), control) < 0",
	} {
		if !strings.Contains(note, sens) {
			t.Errorf("la comparaison ne se lit plus %q : un moteur deja a jour serait annonce comme en retard, et inversement", sens)
		}
	}
	if !strings.Contains(note, "if(control && String(m.control || '')") {
		t.Error("le controleur pose ne se lit plus avant la comparaison : labsence d'un controleur serait annoncee comme un retard")
	}
	for _, voie := range []string{".replace('{0}', neuf)", ".replace('{0}', control)"} {
		if !strings.Contains(note, voie) {
			t.Errorf("l'avis ne contient plus %q : il dirait qu'un plus recent existe sans nommer lequel", voie)
		}
	}
	if !strings.Contains(modeles, "let beMoeCatalogue = null;") {
		t.Error("beMoeCatalogue n'est plus initialise a null : la ligne du catalogue serait une liste vide lue comme une reponse")
	}

	i18n := sourceJs(t, "00a-i18n-data.js")
	for _, cle := range []string{"moe.catalogue_plus_recent", "moe.catalogue_control_plus_recent"} {
		if n := strings.Count(i18n, `"`+cle+`"`); n != 7 {
			t.Errorf("%s : %d langues, 7 attendues", cle, n)
		}
	}
	if !strings.Contains(i18n, `"moe.catalogue_plus_recent": "le catalogue du fabricant nomme {0}"`) {
		t.Error("labsence d'un moteur plus recent se dirait sans nommer ce que le catalogue propose")
	}
	if !strings.Contains(i18n, `"moe.catalogue_control_plus_recent": "le catalogue nomme le contrôleur {0}"`) {
		t.Error("labsence d'un controleur plus recent se dirait sans nommer ce que le catalogue propose")
	}
}
