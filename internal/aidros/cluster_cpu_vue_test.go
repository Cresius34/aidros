package aidros

import (
	"regexp"
	"strings"
	"testing"
)

// cluster_cpu_vue_test.go — la Couture JS/Go du processeur, le pendant du filet
// des cartes (cluster_carte_par_carte_test.go). Le 10/12 avait montré la
// doublure : la route rendait tout, l'écran ne montrait rien, et aucun filet ne
// voyait la différence parce qu'aucun ne nommait l'appel.
//
// Ces filets tiennent trois choses : le processeur est PEINT (un appel, pas une
// donnée rendue), la vue ne lit QUE ce que la route rend (sous le nom exact, joué
// comme du JSON), et chaque texte d'un champ non mesuré se compose DANS la garde
// de ce champ — une garde présente et un texte placé ailleurs peindrait la valeur
// inventée quand même.

var champsOptionnelsDuProcesseur = []string{"charge_pct", "frequence_mhz"}

func ligneDuCpuJS(t *testing.T, vue string) string {
	t.Helper()
	m := regexp.MustCompile(`(?s)function ligneDuCpuNoeud\(n\)\s*\{.*?\n\}`).FindString(vue)
	if m == "" {
		t.Fatal("aucune fonction ligneDuCpuNoeud dans la vue : le processeur n'a plus de quoi se peindre")
	}
	return m
}

func processeurDeTestAvecToutMesure() *CPUResource {
	return &CPUResource{
		SchemaVersion:   schemaVersion,
		NodeID:          "poste-cpu",
		Fournisseur:     fournisseurProcesseurRegistre + "+" + fournisseurProcesseurRuntime,
		Nom:             "AMD Ryzen 9 7950X3D 16-Core Processor",
		JeuInstructions: "AMD64",
		Assurance:       assuranceConstruitNonTeste,
		CoeursLogiques:  32,
		FrequenceMHz:    intPtr(4200),
		CoeursPhysiques: intPtr(16),
		ChargePct:       intPtr(37),
	}
}

// battementAvecProcesseur : la fixture du 10/12 (battementDeTest) plus un
// processeur entier mesure. Un pointeur ne se « combine » pas avec un | : la
// seconde ecriture de ce fichier l'inventait, le compilateur l'a dit.
func battementAvecProcesseur(id string, cpu *CPUResource) NodeHeartbeat {
	hb := battementDeTest(id, []*int{intPtr(6000)})
	hb.Cpu = cpu
	return hb
}

// corpsDeLaLigneDuNoeud : le corps de ligneMaterielNoeud seul. Le 28/11 avait
// montre le piege : une forme cherchee dans TOUT le fichier est satisfaite par
// n'importe lequel de ses endroits. Chercher « ligneDuCpuNoeud(n) » dans toute la
// vue est satisfait par la DEFINITION de la fonction, pas par son appel — casser
// l'appel laissait le filet VERT.
func corpsDeLaLigneDuNoeud(t *testing.T, vue string) string {
	t.Helper()
	m := regexp.MustCompile(`(?s)function ligneMaterielNoeud\(n\)\s*\{.*?\n\}`).FindString(vue)
	if m == "" {
		t.Fatal("aucune fonction ligneMaterielNoeud dans la vue : la ligne materielle du noeud n'existe plus")
	}
	return m
}

// TestLeProcesseurDuNoeudEstPeint : la donnée rendue ne suffit pas, il faut
// l'appel qui la peint.
func TestLeProcesseurDuNoeudEstPeint(t *testing.T) {
	testHome(t)
	vue := sourceJs(t, "13c-cluster.js")
	ligneDuCpuJS(t, vue)

	corps := corpsDeLaLigneDuNoeud(t, vue)
	if !strings.Contains(corps, "ligneDuCpuNoeud(n)") {
		t.Error("la ligne du noeud n'appelle plus la ligne du processeur : le CPU rendu retombe dans l'absence a l'ecran")
	}
	if !strings.Contains(corps, "mat.cpu") {
		t.Error("la ligne du noeud ne lit plus mat.cpu : la cle rendue par la route n'a plus de lecteur")
	}

	mat := carteDuNoeud("poste-cpu", battementAvecProcesseur("poste-cpu", processeurDeTestAvecToutMesure()))
	if _, ok := mat[cleCpu].(map[string]any); !ok {
		t.Fatalf("la vue ne rend pas d'objet %q : %v", cleCpu, mat[cleCpu])
	}
}

// TestLaVueDuProcesseurLitSeulementCeQueLaRouteRend : chaque champ que la ligne
// du CPU lit sur « c. » doit sortir de la carte sous ce nom exact. Le motif lit
// les MAJUSCULES comprises (la leçon de la contre-epreuve du 10/12).
func TestLaVueDuProcesseurLitSeulementCeQueLaRouteRend(t *testing.T) {
	testHome(t)
	mat := carteDuNoeud("poste-cpu", battementAvecProcesseur("poste-cpu", processeurDeTestAvecToutMesure()))
	objet, ok := mat[cleCpu].(map[string]any)
	if !ok {
		t.Fatalf("pas d'objet %q : %v", cleCpu, mat[cleCpu])
	}

	corps := ligneDuCpuJS(t, sourceJs(t, "13c-cluster.js"))
	lues := map[string]bool{}
	for _, m := range regexp.MustCompile(`\bc\.([a-zA-Z][a-zA-Z0-9_]*)\b`).FindAllStringSubmatch(corps, -1) {
		lues[m[1]] = true
	}
	if len(lues) < 5 {
		t.Fatalf("la ligne du CPU ne lit que %d champs : %v", len(lues), lues)
	}
	var absentes []string
	for champ := range lues {
		if _, presente := objet[champ]; !presente {
			absentes = append(absentes, champ)
		}
	}
	if len(absentes) > 0 {
		t.Errorf("la vue lit %d champs que le processeur ne rend pas sous ce nom : %v", len(absentes), absentes)
	}
}

// TestLesChampsOptionnelsDuProcesseurNeSontJamaisLusSansGarde : la frequence et
// la charge ne sortent de la route que si elles sont mesurees (pointeurs nil).
// Lus sans garde, ils peindraient « 0 MHz » et « 0 % » comme des mesures.
func TestLesChampsOptionnelsDuProcesseurNeSontJamaisLusSansGarde(t *testing.T) {
	testHome(t)
	corps := ligneDuCpuJS(t, sourceJs(t, "13c-cluster.js"))

	hb := battementDeTest("poste-sans-charge", []*int{intPtr(6000)})
	hb.Cpu = &CPUResource{
		SchemaVersion: schemaVersion, NodeID: "poste-sans-charge",
		Fournisseur: fournisseurProcesseurRegistre, Nom: "Ryzen", JeuInstructions: "AMD64",
		CoeursLogiques: 32,
	}
	mat := carteDuNoeud("poste-sans-charge", hb)
	objet, ok := mat[cleCpu].(map[string]any)
	if !ok {
		t.Fatalf("pas d'objet %q : %v", cleCpu, mat[cleCpu])
	}

	for _, champ := range champsOptionnelsDuProcesseur {
		if _, presente := objet[champ]; presente {
			t.Fatalf("la route rend %q pour un processeur que la fixture n'a pas mesure : la garde n'aurait plus d'objet", champ)
		}
		garde := "if(c." + champ
		if !strings.Contains(corps, garde) {
			t.Errorf("la vue lit c.%s sans le garder : un processeur non mesure afficherait une valeur inventee", champ)
		}
	}

	for _, paire := range [][2]string{
		{"charge_pct", "cluster.cpu_load"},
		{"frequence_mhz", "cluster.cpu_speed"},
		{"assurance", "cluster.cpu_assurance"},
	} {
		champ, cle := paire[0], paire[1]
		depart := strings.Index(corps, "if(c."+champ)
		if depart < 0 {
			t.Errorf("la vue compose %s sans garde sur %s", cle, champ)
			continue
		}
		instruction := corps[depart:]
		if fin := strings.IndexAny(instruction, "\n;"); fin >= 0 {
			instruction = instruction[:fin]
		}
		if !strings.Contains(instruction, "tp('"+cle+"'") {
			t.Errorf("%s se compose hors de la garde sur %s : la valeur non mesuree sortirait quand meme", cle, champ)
		}
	}
}
