package aidros

import (
	"strings"
	"testing"
)

// Le 25/12 au soir, la modale proposait NemoChonk sous le millésime 0.1.94 et affichait
// les familles d'un autre moteur : deux arbres posés portent ce millésime, et le selecteur
// comme l'installateur ne nommaient que le millésime. Le dossier pose est desormais
// l'identite du moteur, comme dans l'editeur de preset (07-models.js le faisait deja).

func TestLeSelecteurEnvoieLeDossierDuMoteur(t *testing.T) {
	js := sourceJs(t, "10b-moe.js")

	for _, attendu := range []string{
		"moeBackend = '', moeMoteur = '', moeDossier = '';",
		"moeDossier = sel.value",
		"'dossier='+encodeURIComponent(moeDossier)",
		"body.dossier=moeDossier",
	} {
		if !strings.Contains(js, attendu) {
			t.Errorf("10b-moe.js ne contient plus %q : le selecteur ne designerait plus le moteur par son dossier", attendu)
		}
	}

	identite := corpsFonction(t, js, "function moeIdentiteMoteur(")
	for _, attendu := range []string{"m.dossier", "m.mill"} {
		if !strings.Contains(identite, attendu) {
			t.Errorf("moeIdentiteMoteur ne contient plus %q : le dossier du moteur pose ne se lirait plus dans le tableau recu", attendu)
		}
	}

	choisi := corpsFonction(t, js, "function moeMoteurChoisi(")
	if !strings.Contains(choisi, "moeIdentiteMoteur(m)===moeDossier") {
		t.Error("moeMoteurChoisi ne retrouve plus le moteur par son dossier : la note parlerait d'un homonyme")
	}

	options := corpsFonction(t, js, "function moeOptionsMoteurs(")
	if !strings.Contains(options, "escHtml(moeIdentiteMoteur(m))") {
		t.Error("la valeur des options du selecteur n'est plus l'identite du moteur : deux homonymes seraient confondus")
	}

	demander := corpsFonction(t, js, "async function moeDemander(")
	if !strings.Contains(demander, "if(moeDossier) q.push") {
		t.Error("moeDemander n'envoie plus le dossier choisi : l'API relirait un des moteurs homonymes au hasard")
	}

	ligne := corpsFonction(t, js, "function moeCatalogueLine(")
	if !strings.Contains(ligne, "s.catalogue_dossier") {
		t.Error("la ligne du catalogue ne nomme plus le dossier lu : on ne saurait plus de quel moteur vient la table")
	}
}

func TestLaPanelNommeLeDossierDuCatalogueLu(t *testing.T) {
	src, err := sourceGo("backend_moe_strata.go")
	if err != nil {
		t.Fatalf("lire backend_moe_strata.go : %v", err)
	}
	corps := corpsFonction(t, src, "func handleStrataMoe(")
	if !strings.Contains(corps, `resp["catalogue_dossier"] = pose.Dossier`) {
		t.Error("le panneau ne rend plus le dossier dont il a lu le catalogue : la table affichée serait sans origine")
	}
	if !strings.Contains(corps, "moteurStrataTrouve(moteur, e.Backend, dossier)") {
		t.Error("handleStrataMoe ne resout plus le moteur par son dossier")
	}
}

func TestLeMillessimeHomonymeNeSeRepliePasEnSilence(t *testing.T) {
	poses := []moteurStrataPose{
		{Mill: "0.1.94", Dossier: "strata-0.1.93-nemochonk-hip", Backend: "hip", Forme: "nemochonk", Complet: true},
		{Mill: "0.1.94", Dossier: "strata-0.1.94-hip", Backend: "hip", Forme: "nemochonk", Complet: true},
		{Mill: "0.1.84", Dossier: "strata-0.1.84-hip", Backend: "hip", Complet: true},
		{Mill: "0.1.95", Dossier: "strata-0.1.95-hip", Backend: "hip", Complet: false},
	}

	if avis := avisMoteurNonResolu("", "hip", "", poses); avis != "" {
		t.Errorf("aucune demande : avis %q — le repli sur l'epinglee doit rester muet", avis)
	}
	if avis := avisMoteurNonResolu("9.9.9", "hip", "", poses); avis != "" {
		t.Errorf("millésime absent : avis %q — un millésime inconnu retombe sur l'epinglee, la garde du 21/12 l'ecrit", avis)
	}
	if avis := avisMoteurNonResolu("0.1.84", "hip", "", poses); avis != "" {
		t.Errorf("millésime unique et complet : avis %q — un moteur seul ne doit pas etre refuse", avis)
	}

	avis := avisMoteurNonResolu("0.1.94", "hip", "", poses)
	if avis == "" {
		t.Fatal("millésime porte par deux arbres poses : avis muet — le catalogue de l'un des deux serait lu sans le dire")
	}
	for _, nom := range []string{"strata-0.1.93-nemochonk-hip", "strata-0.1.94-hip"} {
		if !strings.Contains(avis, nom) {
			t.Errorf("l'avis %q ne nomme pas %s : l'humain ne saurait lequel des deux choisir", avis, nom)
		}
	}

	if avis := avisMoteurNonResolu("", "hip", "strata-0.1.94-hip", poses); avis != "" {
		t.Errorf("dossier complet : avis %q — un dossier pose ne doit pas etre refuse", avis)
	}
	if avis := avisMoteurNonResolu("", "hip", "strata-0.1.99-hip", poses); !strings.Contains(avis, "strata-0.1.99-hip") {
		t.Errorf("dossier absent : avis %q — il doit nommer le dossier que personne n'a pose", avis)
	}
	if avis := avisMoteurNonResolu("0.1.95", "hip", "", poses); !strings.Contains(avis, "complet") {
		t.Errorf("millésime d'un arbre sans executable : avis %q — il doit dire l'incomplet, pas se taire", avis)
	}
}
