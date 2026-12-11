package aidros

import (
	"regexp"
	"strings"
	"testing"
)

// cluster_modeles_vue_test.go — la couture JS/Go des modèles chargés, le pendant
// de celle du processeur. Le 10/12 avait montré la doublure : la route rendait
// tout, l'écran ne montrait rien, parce qu'aucun filet ne nommait l'appel.

func corpsDeLaLigneDuNoeudPourModeles(t *testing.T, vue string) string {
	t.Helper()
	m := regexp.MustCompile(`(?s)function ligneMaterielNoeud\(n\)\s*\{.*?\n\}`).FindString(vue)
	if m == "" {
		t.Fatal("aucune fonction ligneMaterielNoeud dans la vue : la ligne matérielle du nœud n'existe plus")
	}
	return m
}

func corpsDeLaLigneDuCluster(t *testing.T, vue string) string {
	t.Helper()
	m := regexp.MustCompile(`(?s)function ligneMaterielCluster\(m\)\s*\{.*?\n\}`).FindString(vue)
	if m == "" {
		t.Fatal("aucune fonction ligneMaterielCluster dans la vue : la ligne matérielle du cluster n'existe plus")
	}
	return m
}

func TestLesModelesDuNoeudSontPeints(t *testing.T) {
	testHome(t)
	vue := sourceJs(t, "13c-cluster.js")
	corps := corpsDeLaLigneDuNoeudPourModeles(t, vue)

	for _, ceQuiDoitApparaitre := range []struct {
		nom   string
		forme string
	}{
		{"la lecture de la liste", "mat.modeles"},
		{"la lecture des fournisseurs", "mat.modeles_fournisseurs"},
		{"la clé de la ligne", "tp('cluster.models_line'"},
		{"la ligne rendue", "lignesModeles + cpu"},
	} {
		if !strings.Contains(corps, ceQuiDoitApparaitre.forme) {
			t.Errorf("la vue ne fait plus %s : %q introuvable dans ligneMaterielNoeud", ceQuiDoitApparaitre.nom, ceQuiDoitApparaitre.forme)
		}
	}

	if debarquade := strings.Index(corps, "tp('cluster.models_line'"); debarquade >= 0 {
		instruction := corps[debarquade:]
		if fin := strings.IndexAny(instruction, "\n;"); fin >= 0 {
			instruction = instruction[:fin]
		}
		if !strings.Contains(instruction, "modeles.join") {
			t.Errorf("la ligne des modèles se compose hors de la liste : %q", instruction)
		}
	}

	if !strings.Contains(corps, "if(!cartes && !cpu && !lignesModeles) return") {
		t.Error("la ligne du nœud ne rend plus son absence qu'en l'absence des trois rubriques : un nœud à seuls modèles sortirait vide")
	}
}

func TestLesModelesDuClusterSontPeints(t *testing.T) {
	testHome(t)
	vue := sourceJs(t, "13c-cluster.js")
	corps := corpsDeLaLigneDuCluster(t, vue)

	for _, ceQuiDoitApparaitre := range []struct {
		nom   string
		forme string
	}{
		{"le juge de la ligne vide", "!m.modeles_total"},
		{"la garde sur le compte", "if(m.modeles_total){"},
		{"la lecture des nœuds", "m.modeles_noeuds"},
		{"la lecture des fournisseurs", "m.modeles_fournisseurs"},
		{"la clé de la ligne", "tp('cluster.models_summary'"},
	} {
		if !strings.Contains(corps, ceQuiDoitApparaitre.forme) {
			t.Errorf("la vue ne fait plus %s : %q introuvable dans ligneMaterielCluster", ceQuiDoitApparaitre.nom, ceQuiDoitApparaitre.forme)
		}
	}

	garde := strings.Index(corps, "if(m.modeles_total){")
	cle := strings.Index(corps, "tp('cluster.models_summary'")
	switch {
	case garde < 0 && cle >= 0:
		t.Error("la ligne des modèles du cluster se compose sans garde sur m.modeles_total : un cluster sans modèle afficherait la ligne")
	case garde >= 0 && cle >= 0 && cle < garde:
		t.Errorf("la ligne des modèles se compose avant sa garde (clé à %d, garde à %d) : la valeur non comptée sortirait quand même", cle, garde)
	}
}

func TestLaVueNeLitPasDeCleDesModelesQueLaRouteNeRendPas(t *testing.T) {
	testHome(t)
	vue := sourceJs(t, "13c-cluster.js")

	hb := battementAvecProcesseur("modeleur", processeurDeTestAvecToutMesure())
	hb.Modeles = []string{"un/modele"}
	hb.FournisseurModeles = fournisseurModelesMoteur
	objet := carteDuNoeud("modeleur", hb)

	corps := corpsDeLaLigneDuNoeudPourModeles(t, vue)
	lues := map[string]bool{}
	for _, m := range regexp.MustCompile(`\bmat\.([a-z][a-z0-9_]*)\b`).FindAllStringSubmatch(corps, -1) {
		lues[m[1]] = true
	}
	if len(lues) < 3 {
		t.Fatalf("la ligne du nœud ne lit que %d rubriques de la vue : %v", len(lues), lues)
	}
	var absentes []string
	for cle := range lues {
		if _, presente := objet[cle]; !presente {
			absentes = append(absentes, cle)
		}
	}
	if len(absentes) > 0 {
		t.Errorf("la vue lit %d clés que la route ne rend pas sous ce nom : %v", len(absentes), absentes)
	}
}
