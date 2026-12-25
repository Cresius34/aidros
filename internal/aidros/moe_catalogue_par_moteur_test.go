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
		if poses[i].Mill != moteurDuPoste() && poses[i].Complet {
			autre = &poses[i]
			break
		}
	}
	if autre == nil {
		t.Skipf("aucun moteur posé complet autre que celui du poste %s", moteurDuPoste())
	}

	épingle, errÉpingle := strataCatalogueGet()
	if errÉpingle != nil {
		t.Skipf("catalogue du moteur du poste indisponible : %v", errÉpingle)
	}

	choisi, errChoisi := strataCatalogueDuMoteurDans(autre.Mill, "hip", autre.Dossier)
	if errChoisi != nil {
		t.Fatalf("catalogue du moteur %s indisponible : %v — le panneau retomberait sur le moteur du poste sans le dire",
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
	t.Logf("moteur %s : %d familles, %d que le moteur du poste %s ne connaît pas, %d avec au moins une taille",
		autre.Mill, len(famChoisies), nouvelles, moteurDuPoste(), avecTailles)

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

	// Ce que ce filet juge est la PROVENANCE de la liste : elle se lit dans le
	// moteur choisi. La preuve passe par une famille que l'autre catalogue ne
	// connaît pas. Quand le moteur du poste les connaît déjà toutes — mesuré le
	// 25/12 : 0.1.93 et 0.1.94 publient les mêmes familles — l'état du disque ne
	// permet plus de montrer la différence. C'est un état, pas un verdict : un saut
	// nommé, jamais un vert offert.
	if nouvelles == 0 {
		t.Skipf("le catalogue du moteur %s ne rend aucune famille que celui du moteur du poste %s ne connaisse déjà : %d familles des deux côtés, %d avec une taille — rien à montrer sur ce disque",
			autre.Mill, moteurDuPoste(), len(famChoisies), avecTailles)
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

// TestUnMillessimeInconnuRetombeSurLeMoteurDuPoste : le paramètre moteur vient de
// l'URL. Un millésime qui n'est pas sur le disque doit relire le moteur du poste,
// jamais fabriquer un chemin : sinon une requête inventée traverserait data/moe.
//
// Le moteur du poste se relit en premier : saute s'il n'y a rien à lire. Ensuite
// une erreur sur un millésime inconnu est un échec, pas un saut — c'est
// précisément ce que la garde doit empêcher.
func TestUnMillessimeInconnuRetombeSurLeMoteurDuPoste(t *testing.T) {
	epingle, errEpingle := strataCatalogueGet()
	if errEpingle != nil {
		t.Skipf("catalogue du moteur du poste indisponible : %v", errEpingle)
	}
	famEpinglees := idsDeFamilles(strataFamilies(epingle, "hip"))
	if len(famEpinglees) == 0 {
		t.Skip("le moteur du poste ne rend aucune famille : rien à comparer")
	}

	for _, mill := range []string{"9.9.9", "../../Windows", "strata-" + moteurDuPoste() + "-hip"} {
		inconnu, err := strataCatalogueDuMoteur(mill, "hip")
		if err != nil {
			t.Errorf("millésime %q : %v — la retombée sur le moteur du poste a echoue, la garde de la liste posee ne tient pas", mill, err)
			continue
		}
		if n := len(idsDeFamilles(strataFamilies(inconnu, "hip"))); n != len(famEpinglees) {
			t.Errorf("millésime %q : %d famille(s), %d attendues comme celles du moteur du poste : il a lu autre chose",
				mill, n, len(famEpinglees))
		}
	}

	if cat, _ := strataCatalogueDuMoteur("", "hip"); len(idsDeFamilles(strataFamilies(cat, "hip"))) != len(famEpinglees) {
		t.Error("millésime vide : le catalogue rendu n'est pas celui du moteur du poste")
	}
}

func idsDeFamilles(src []moeFamily) map[string]bool {
	out := map[string]bool{}
	for _, f := range src {
		out[f.ID] = true
	}
	return out
}
