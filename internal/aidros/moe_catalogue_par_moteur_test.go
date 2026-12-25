package aidros

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestLeCatalogueVientDuMoteurChoisi : la réclamation de Julien, jouée sur le disque.
// Basculer le sélecteur sur un moteur posé doit changer la liste des familles, parce
// que le catalogue se lit dans le setup.py de CE moteur. Sur ce poste, le 0.1.87
// (NemoChonk) déclare une famille que le 0.1.84 épinglé ne déclare pas.
//
// Le filet saute si le poste ne possède qu'un seul moteur, ou si son serveur de
// catalogue ne répond pas : ce serait alors un état du poste, pas un verdict.
func TestLeCatalogueVientDuMoteurChoisi(t *testing.T) {
	poses := moteursStrataPoses()
	if len(poses) < 2 {
		t.Skipf("%d moteur(s) posé(s) : rien à comparer sur ce poste", len(poses))
	}

	var autre *moteurStrataPose
	for i := range poses {
		if poses[i].Mill != strataVersion && poses[i].Complet {
			autre = &poses[i]
			break
		}
	}
	if autre == nil {
		t.Skipf("aucun moteur posé complet autre que l'épinglée %s", strataVersion)
	}

	épingle, errÉpingle := strataCatalogueGet()
	if errÉpingle != nil {
		t.Skipf("catalogue du moteur épinglé indisponible : %v", errÉpingle)
	}

	choisi, errChoisi := strataCatalogueDuMoteurDans(autre.Mill, "hip", autre.Dossier)
	if errChoisi != nil {
		t.Fatalf("catalogue du moteur %s indisponible : %v — le panneau retomberait sur l'épinglée sans le dire",
			autre.Dossier, errChoisi)
	}

	famEpinglees := idsDeFamilles(strataFamilies(épingle, "hip"))
	famChoisies := idsDeFamilles(strataFamilies(choisi, "hip"))
	if len(famChoisies) == 0 {
		t.Fatalf("le moteur %s ne rend aucune famille : la modale serait vide", autre.Mill)
	}

	nouvelles := 0
	for id := range famChoisies {
		if !famEpinglees[id] {
			nouvelles++
		}
	}
	if nouvelles == 0 {
		t.Errorf("le catalogue du moteur %s ne rend aucune famille absente de celui de l'épinglée %s : basculer le sélecteur ne changerait rien à la liste des modèles",
			autre.Mill, strataVersion)
	}

	// Une famille sans quantité ne peut pas être choisie : elle sortirait à l'écran
	// comme une ligne morte. Ce qui compte n'est pas le nom de la famille, ce sont
	// les tailles que le panneau pourra proposer.
	panneau := strataPanelFamilies(moeStrataEnvironment("hip"), choisi, nil,
		strataFamilies(choisi, "hip"), nil, nil, nil)
	avecTailles := 0
	for _, f := range panneau {
		if len(f.Fits) > 0 {
			avecTailles++
		}
	}
	if avecTailles == 0 {
		t.Fatalf("le moteur %s rend %d familles mais aucune avec une taille : la modale n'aurait rien à proposer",
			autre.Mill, len(panneau))
	}
	if forme := autreFormeDe(autre); forme != "" {
		qs, pourquoi := strataQuantsFor(choisi, forme, "hip")
		if len(qs) == 0 {
			t.Errorf("la famille %s du moteur %s ne rend aucune taille : %s", forme, autre.Mill, pourquoi)
		}
	}
	t.Logf("moteur %s : %d familles, %d que l'épinglée %s ne connaît pas, %d avec au moins une taille",
		autre.Mill, len(famChoisies), nouvelles, strataVersion, avecTailles)

	var homonymes []string
	for _, p := range poses {
		if p.Mill == autre.Mill {
			homonymes = append(homonymes, p.Dossier)
		}
	}
	if len(homonymes) > 1 {
		_, err := strataCatalogueDuMoteur(autre.Mill, "hip")
		if err == nil {
			t.Errorf("deux moteurs posés portent %s (%v) : le millésime seul rend un catalogue sans le dire, la modale afficherait la table d'un autre moteur",
				autre.Mill, homonymes)
		} else if !strings.Contains(err.Error(), homonymes[0]) || !strings.Contains(err.Error(), homonymes[1]) {
			t.Errorf("le refus d'un millésime ambigu ne nomme pas les deux dossiers (%v) : %q", homonymes, err.Error())
		}
	}
}

// autreFormeDe rend l'identifiant de la première famille que le disque neuf apporte
// en plus. Vide si le moteur ne rend aucune famille.
func autreFormeDe(m *moteurStrataPose) string {
	cat, err := strataCatalogueDepuis(filepath.Join(moeHome(), m.Dossier))
	if err != nil || cat == nil {
		return ""
	}
	épingle, errÉpingle := strataCatalogueGet()
	if errÉpingle != nil {
		return ""
	}
	connues := idsDeFamilles(strataFamilies(épingle, "hip"))
	for _, f := range cat.Families {
		if !connues[f.Family] {
			return f.Family
		}
	}
	return ""
}

// TestUnMillessimeInconnuRetombeSurLEpingle : le paramètre moteur vient de l'URL.
// Un millésime qui n'est pas sur le disque doit relire le moteur épinglé, jamais
// fabriquer un chemin : sinon une requête inventée traverserait data/moe.
//
// L'épinglée se relit en premier : saute s'il n'y a rien à lire. Ensuite une erreur
// sur un millésime inconnu est un échec, pas un saut — c'est précisément ce que la
// garde doit empêcher.
func TestUnMillessimeInconnuRetombeSurLEpingle(t *testing.T) {
	epingle, errEpingle := strataCatalogueGet()
	if errEpingle != nil {
		t.Skipf("catalogue de l'épinglée indisponible : %v", errEpingle)
	}
	famEpinglees := idsDeFamilles(strataFamilies(epingle, "hip"))
	if len(famEpinglees) == 0 {
		t.Skip("le moteur épinglé ne rend aucune famille : rien à comparer")
	}

	for _, mill := range []string{"9.9.9", "../../Windows", "strata-0.1.84-hip"} {
		inconnu, err := strataCatalogueDuMoteur(mill, "hip")
		if err != nil {
			t.Errorf("millésime %q : %v — la retombée sur le moteur epingle a echoue, la garde de la liste posee ne tient pas", mill, err)
			continue
		}
		if n := len(idsDeFamilles(strataFamilies(inconnu, "hip"))); n != len(famEpinglees) {
			t.Errorf("millésime %q : %d famille(s), %d attendues comme l'epinglee : il a lu autre chose",
				mill, n, len(famEpinglees))
		}
	}

	if cat, _ := strataCatalogueDuMoteur("", "hip"); len(idsDeFamilles(strataFamilies(cat, "hip"))) != len(famEpinglees) {
		t.Error("millésime vide : le catalogue rendu n'est pas celui du moteur epingle")
	}
}

func idsDeFamilles(src []moeFamily) map[string]bool {
	out := map[string]bool{}
	for _, f := range src {
		out[f.ID] = true
	}
	return out
}
