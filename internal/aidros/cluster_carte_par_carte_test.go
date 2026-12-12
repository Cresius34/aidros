package aidros

import (
	"regexp"
	"strings"
	"testing"
)

// Filets de l'affichage CARTE PAR CARTE (mission 07 du cahier, INTERFACE l.719-728
// et BACKENDS l.680 « Chaque fournisseur de métriques doit être identifiable »).
//
// L'unité ④ (vue matérielle) et l'unité ⑤ (fournisseur) avaient rendu la donnée :
// la route liste bien les cartes, chacune avec son fournisseur. Relu le 10/12 sur
// la route en service, puis dans le JS : « fournisseur » sortait de
// carteDeLaGPU et comptait 0 occurrence dans 13c-cluster.js. Le Hub affichait un
// compteur de cartes, jamais les cartes. Ces filets jugent donc DEUX choses qu'aucun
// filet ne tenait :
//
//   - l'affichage est CÂBLÉ : le JS appelle une ligne pour chaque carte de
//     mat.cartes. Sans ce filet, on pouvait retirer tout le détail et garder la
//     tête de liste verte, comme le 10/12 où la donnée rendue ne s'affichait pas ;
//   - la couture des CHAMPS OPTIONNELS : le contrat ne rend « charge_pct » et
//     « temperature_c » que si la carte les a mesurés (pointeurs nil, contrat
//     l.132-133). Sur cette machine, la voie de relevé les pose À ZÉRO
//     (web_devices.go:518 : « Windows n'expose la température d'aucun GPU par
//     WMI ») : un JS qui les lirait sans garde afficherait « 0 % » et « 0 °C »
//     comme des mesures. La règle du 9/12 — l'absence doit rester absence —
//     vaut à l'écran comme dans la route.

// les deux champs que la route ne rend que mesurés, et qui arrivent à zéro sur
// ce poste : lus sans garde, ils peignent une mesure inventée.
var champsOptionnelsDeLaCarte = []string{"charge_pct", "temperature_c", "pilote"}

func ligneDeLaCarteJS(t *testing.T, vue string) string {
	t.Helper()
	m := regexp.MustCompile(`(?s)function ligneDeLaCarte\(c\)\s*\{.*?\n\}`).FindString(vue)
	if m == "" {
		t.Fatal("aucune fonction ligneDeLaCarte dans la vue : la carte par carte n'a plus de quoi se peindre")
	}
	return m
}

// TestLeDetailDeChaqueCarteEstPeint : la carte par carte doit être PEINTE, pas
// seulement rendue. Le 10/12, la route rendait tout et l'écran ne montrait qu'un
// compte ; aucun filet ne voyait la différence parce qu'aucun ne nommait l'appel.
func TestLeDetailDeChaqueCarteEstPeint(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	carte, _ := carteAvecNoeudBattu(t, "poste-a-cartes", []*int{intPtr(6000)})
	vue := sourceJs(t, "13c-cluster.js")

	ligneDeLaCarteJS(t, vue)

	if !strings.Contains(vue, "mat.cartes.map(ligneDeLaCarte)") {
		t.Error("la vue ne peint plus une ligne par carte de mat.cartes : le détail des cartes retombe dans l'absence")
	}
	if !strings.Contains(vue, "ligneMaterielNoeud(n)") {
		t.Error("la ligne matérielle du nœud n'est plus appelée depuis la ligne du nœud")
	}

	mat := materielDe(t, carte, "poste-a-cartes")
	cartes, ok := mat[cleCartes].([]any)
	if !ok || len(cartes) != 1 {
		t.Fatalf("la route rend %v cartes pour ce nœud, attendu 1", mat[cleCartes])
	}
}

// TestLaVueLitSeulementCeQueLaRouteRend : la couture JS/Go. Chaque champ que
// la ligne de la carte lit sur « c. » doit sortir de la carte sous ce nom exact,
// jouée comme du JSON (les types de la vue, pas ceux de Go).
func TestLaVueLitSeulementCeQueLaRouteRend(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	carte, _ := carteAvecNoeudBattu(t, "coude-de-la-carte", []*int{intPtr(6000)})
	corps := ligneDeLaCarteJS(t, sourceJs(t, "13c-cluster.js"))

	mat := materielDe(t, carte, "coude-de-la-carte")
	cartes, ok := mat[cleCartes].([]any)
	if !ok || len(cartes) == 0 {
		t.Fatalf("pas de liste de cartes pour ce nœud battu : %v", mat[cleCartes])
	}
	objet, ok := cartes[0].(map[string]any)
	if !ok {
		t.Fatalf("la carte ne se relit pas comme un objet : %T", cartes[0])
	}

	lues := map[string]bool{}
	// L'identifiant se lit ENTIERS, majuscules comprises : un motif [a-z_]+
	// s'arrête au premier camelCase et capture le préfixe. Mesuré à la contre-
	// épreuve du 10/12 — renommer c.fournisseur en c.fournisseurCasse laissait le
	// filet VERT en lisant « fournisseur », alors que la vue lit un champ que la
	// route ne rend pas et peindrait « undefined » à l'écran.
	for _, m := range regexp.MustCompile(`\bc\.([a-zA-Z][a-zA-Z0-9_]*)\b`).FindAllStringSubmatch(corps, -1) {
		lues[m[1]] = true
	}
	if len(lues) < 5 {
		t.Errorf("la ligne de la carte ne lit plus que %d champs, attendu au moins 5 (carte, VRAM, fournisseur)", len(lues))
	}

	var absentes []string
	for champ := range lues {
		if _, presente := objet[champ]; presente {
			continue
		}
		if !estOptionnelDeLaCarte(champ) {
			absentes = append(absentes, champ)
		}
	}
	if len(absentes) > 0 {
		t.Errorf("la vue lit %d champs que la carte ne rend pas sous ce nom : %v", len(absentes), absentes)
	}
	t.Logf("champs lus sur la carte : %d, tous rendus par la route ou gardés comme optionnels", len(lues))
}

func estOptionnelDeLaCarte(champ string) bool {
	for _, o := range champsOptionnelsDeLaCarte {
		if o == champ {
			return true
		}
	}
	return false
}

// TestLesChampsOptionnelsNeSontJamaisLusSansGarde : la règle de l'absence, à
// l'écran. Sur ce poste la voie de relevé pose la température et la charge À ZÉRO
// pour une non-mesure ; la route les tait (pointeurs nil), et le JS doit se taire
// avec elle. Sans la garde, l'écran annonce « 0 % » et « 0 °C » comme des mesures.
func TestLesChampsOptionnelsNeSontJamaisLusSansGarde(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	carte, _ := carteAvecNoeudBattu(t, "poste-sans-temperature", []*int{intPtr(6000)})
	corps := ligneDeLaCarteJS(t, sourceJs(t, "13c-cluster.js"))

	cartes := materielDe(t, carte, "poste-sans-temperature")[cleCartes].([]any)
	objet := cartes[0].(map[string]any)

	for _, champ := range champsOptionnelsDeLaCarte {
		if _, presente := objet[champ]; presente {
			t.Fatalf("la route rend %q pour une carte que la fixture n'a pas mesurée : la garde n'aurait plus d'objet", champ)
		}
		garde := "if(c." + champ
		if !strings.Contains(corps, garde) {
			t.Errorf("la vue lit c.%s sans le garder : une carte non mesurée afficherait une valeur inventée", champ)
		}
	}

	// Chaque texte qui nomme un champ non mesuré doit être COMPOSÉ DANS LA GARDE
	// de ce champ, pas à côté d'elle : une garde présente et un texte placé
	// ailleurs peindrait la valeur inventée quand même.
	for _, paire := range [][2]string{
		{"charge_pct", "cluster.card_load"},
		{"temperature_c", "cluster.card_temp"},
		{"assurance", "cluster.card_assurance"},
	} {
		champ, cle := paire[0], paire[1]
		garde := "if(c." + champ
		depart := strings.Index(corps, garde)
		if depart < 0 {
			t.Errorf("la vue compose %s sans garde sur %s : une carte non mesurée afficherait une valeur inventée", cle, champ)
			continue
		}
		instruction := corps[depart:]
		if fin := strings.IndexAny(instruction, "\n;"); fin >= 0 {
			instruction = instruction[:fin]
		}
		if !strings.Contains(instruction, "tp('"+cle+"'") {
			t.Errorf("%s se compose hors de la garde sur %s : la valeur non mesurée sortirait quand même à l'écran", cle, champ)
		}
	}
}
