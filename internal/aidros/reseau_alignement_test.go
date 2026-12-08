package aidros

import (
	"regexp"
	"strings"
	"testing"
)

// Filets de l'alignement et des masques, poses le 7/12 au soir sur trois constats
// de Julien, chacun mesure avant d'etre corrige :
//
//   - « quand on change Encodage par de CPU a GPU, l'option que je t'ai dit
//     d'afficher s'affiche et disparait instantanement » : la cause est dans
//     renderSemantic, qui reliait la config ENREGISTREE pour decider du masque. Un
//     onchange affiche, l'appel qui suit re-masque. Personne ne clique dans un test :
//     le filet juge donc la SOURCE de la valeur, et exige que le masque suive le
//     champ, jamais cfg.
//
//   - « Coeurs CPU ne devrait s'afficher seulement si CPU est selectionne » : les
//     deux lignes se masquent par la MEME fonction, sinon les deux regles derivent
//     l'une de l'autre sans que rien le dise.
//
//   - « alligner le contenu de Parler a un autre Aidros et le contenu de Noeuds du
//     cluster » : mesure en pixels sur la capture de Julien, a l'echelle 2 de l'OCR
//     (44 contre 24 = 10 px CSS). La cause est une PORTEE de selecteur : le
//     rembourrage vit sur .slist>.switchrow, un enfant DIRECT, alors que les lignes
//     d'un voisin et d'un noeud tombent dans #peers-list / #cluster-list, un niveau
//     plus bas. Le depot connaissait deja ce trou pour le seul panneau « Moteurs »
//     (commentaire de styles.css). D'ou ces filets : ils nomment la PAIRE (conteneur,
//     regle) et la teinte du filet, pas seulement le rembourrage.

// carteMemoireAuGabarit isole la carte « Memoire semantique », comme le font deja
// les filets du 6/12 : juger tout le gabarit, c'est laisser une autre carte
// satisfaire le motif.
func carteMemoireAuGabarit(t *testing.T, gabarit string) string {
	t.Helper()
	entree := regexp.MustCompile(`(?s)<details data-sec="memory"[^>]*>(.*?)\n  </details>`).FindStringSubmatch(gabarit)
	if entree == nil {
		t.Fatal("la carte memoire est introuvable au gabarit")
	}
	return entree[1]
}

// TestLeMasqueSuitLeChampEtNonLaConfigGardee : le defaut que Julien a vu.
//
// Deux facons de le faire rougir, et c'est la deuxieme qui compte :
//   - rendre le masque aveugle : trivial, mais ce n'est pas le defaut ;
//   - lui rendre la valeur de la config enregistree, comme il le faisait : le
//     fichier reste coherent, le JS se compile, et l'ecran clignote.
//
// Le jugement est borne AU CORPS de la fonction (corpsDeFonctionJS) : « cfg.device »
// vit aussi dans renderSemantic, ou il a le droit d'etre lu comme secours.
func TestLeMasqueSuitLeChampEtNonLaConfigGardee(t *testing.T) {
	memoire := "ui/src/js/11-memory.js"

	choix := corpsDeFonctionJS(t, memoire, "semPlacementDuJour")
	if !strings.Contains(choix, "semantic-device") {
		t.Error("semPlacementDuJour ne lit pas le champ semantic-device : il ne peut plus connaitre le choix en cours")
	}

	masque := corpsDeFonctionJS(t, memoire, "semAffichePlacement")
	for _, attendu := range []string{"'semantic-gpu-ligne'", "'semantic-coeurs-ligne'"} {
		if !strings.Contains(masque, attendu) {
			t.Errorf("semAffichePlacement ne masque plus %s : les deux regles de placement se separeraient, l'une suivant le champ et l'autre restant permanente", attendu)
		}
	}
	if strings.Contains(masque, "cfg") {
		t.Error("semAffichePlacement relit la config enregistree : le masque cesserait de suivre le choix en cours")
	}

	chargeur := corpsDeFonctionJS(t, memoire, "renderSemantic")
	if strings.Contains(chargeur, "semAfficheGpu(") {
		t.Error("renderSemantic rappelle semAfficheGpu : une seule fonction doit decider des deux lignes, sinon l'une peut suivre le champ pendant que l'autre suit le disque")
	}
	if !strings.Contains(chargeur, "semAffichePlacement(semPlacementDuJour(") {
		t.Error("renderSemantic ne demande plus la valeur courante du champ : il rejouerait la config enregistree, et un choix non sauvegarde disparaitrait a la premiere relecture")
	}
}

// TestLesDeuxLignesDePlacementExistentAuGabarit : une ligne que le JS masque doit
// exister sous cet identifiant. semEl rend null et le « if » l'avale sans un mot :
// le reglage devient muet, sans message.
func TestLesDeuxLignesDePlacementExistentAuGabarit(t *testing.T) {
	carte := carteMemoireAuGabarit(t, sourceGabaritDeLInterface(t))

	for _, identifiant := range []string{"semantic-gpu-ligne", "semantic-coeurs-ligne"} {
		if !strings.Contains(carte, `id="`+identifiant+`"`) {
			t.Errorf("%s absent de la carte memoire : le JS le cherche, ne le trouve pas, et le reglage devient muet", identifiant)
		}
	}
	if n := strings.Count(carte, `id="semantic-gpu-ligne" hidden>`); n != 1 {
		t.Errorf("la ligne GPU ne part cachee qu'une fois sur %d : elle s'afficherait avant la premiere reponse", n)
	}
	if !strings.Contains(carte, `id="semantic-coeurs-ligne"><span class="sw-txt" data-i18n="semantic.threads"`) {
		t.Error("la ligne des coeurs n'est plus la ligne « semantic.threads » : le masque frapperait une autre ligne, et « Coeurs CPU » redeviendrait permanent")
	}
}

// TestLeRembourrageDesDeuxListesEstPose : la parite d'alignement, en pixels.
// Le garde-fou n'est pas la regle seule — c'est la PAIRE (conteneur, regle). Le trou
// venait de ce qu'un seul panneau etait colmate ; un filet qui ne nomme qu'un
// conteneur laisse l'autre derive.
func TestLeRembourrageDesDeuxListesEstPose(t *testing.T) {
	css := litLaSource(t, "styles.css")

	for _, regle := range []string{
		"#peers-list>.rowbody,#cluster-list>.rowbody{padding:9px 10px}",
		"#peers-list>.switchrow,#cluster-list>.switchrow{padding:6px 10px}",
		"#peers-list>.switchrow:not(:last-child),#cluster-list>.switchrow:not(:last-child){border-bottom:1px solid var(--border)}",
	} {
		if !strings.Contains(css, regle) {
			t.Errorf("regle absente du CSS : %s — son contenu collerait au bord de la carte, ~10 px plus a gauche que les autres groupes de la meme carte", regle)
		}
	}
}

// TestLesFiletsDuReseauGardentLaTeinteDoucie : le CSS adoucit les filets internes
// dans une table A PART (lecon du 6/12 : la couleur du menu lateral est une table a
// plusieurs endroits qu'aucun filet ne gardait). Une regle de rembourrage sans sa
// regle de teinte rend un separateur plus dur que celui de ses voisins.
func TestLesFiletsDuReseauGardentLaTeinteDoucie(t *testing.T) {
	css := litLaSource(t, "styles.css")

	if !strings.Contains(css, "#peers-list>.switchrow:not(:last-child),#cluster-list>.switchrow:not(:last-child){border-color:var(--t2)}") {
		t.Error("les filets des listes du reseau ne portent pas la teinte adoucie des autres cartes : la regle de couleur vit ailleurs dans le fichier, il faut la nommer ici")
	}
}

// TestLesDeuxLignesDePlacementRestentSousLeurSelecteur : la demande de Julien du
// 8/12 au soir, « remonte Coeurs CPU au dessus de Dimensions ». Ce n'est pas une
// question de gout : les deux lignes masquees ne montrent JAMAIS la meme chose.
// En CPU, « Coeurs CPU » est visible et « Peripherique GPU » cache ; en GPU,
// l'inverse. L'ordre d'avant laissait donc « Dimensions », un reglage permanent,
// SEUL entre le selecteur et sa deuxieme ligne : en CPU l'oeil lisait
// « Encodage par / Dimensions / Coeurs CPU », en GPU « Encodage par / Dimensions
// / Peripherique GPU ». La moitie du couple que le filet du 7/12 vient de soumettre
// a la MEME fonction restait separee de sa soeur par un reglage sans rapport. Le
// garde-fou juge l'ORDRE, que rien ne gardait : deplacer une ligne du gabarit ne
// casse ni identifiant, ni i18n, ni CSS — les cinq filets d'aupres restaient verts.
func TestLesDeuxLignesDePlacementRestentSousLeurSelecteur(t *testing.T) {
	carte := carteMemoireAuGabarit(t, sourceGabaritDeLInterface(t))

	selecteur := strings.Index(carte, `id="semantic-device"`)
	coeurs := strings.Index(carte, `id="semantic-coeurs-ligne"`)
	gpu := strings.Index(carte, `id="semantic-gpu-ligne"`)
	dimensions := strings.Index(carte, `id="semantic-dimensions"`)
	for nom, position := range map[string]int{
		"le selecteur semantic-device": selecteur,
		"la ligne des coeurs":          coeurs,
		"la ligne GPU":                 gpu,
		"la ligne Dimensions":          dimensions,
	} {
		if position < 0 {
			t.Fatalf("%s est introuvable au gabarit : le garde-fou ne peut plus juger l'ordre", nom)
		}
	}
	if coeurs > dimensions {
		t.Error("« Coeurs CPU » est descendu sous « Dimensions » : en mode CPU, un reglage permanent se glisserait entre le selecteur de placement et sa ligne, et les deux moities du couple ne se liraient plus cote a cote")
	}
	if gpu > dimensions {
		t.Error("« Peripherique GPU » est descendu sous « Dimensions » : en mode GPU, le selecteur et sa ligne seraient separes par un reglage sans rapport")
	}
	if selecteur > coeurs || selecteur > gpu {
		t.Error("une ligne de placement a monte au-dessus du selecteur semantic-device : elle deciderait de sa propre visibilite avant la question qui la commande")
	}
}

// TestLesEntreesDuReseauSontRemboursees : dans le MEME groupe cluster, la mesure en
// pixels donnait « Etat du registre » a 24 et « Activer le registre » a 40. Le
// modele a suivre est .slist>.switchrow, pas .api-ent (qui, lui, est a 12).
func TestLesEntreesDuReseauSontRemboursees(t *testing.T) {
	css := litLaSource(t, "styles.css")

	for _, bloc := range []string{"#peers-block", "#cluster-block"} {
		if !strings.Contains(css, bloc+">.slist>.api-line") {
			t.Errorf("%s : ses entrees « champ + bouton » ne portent aucun rembourrage, alors qu'une ligne de reglage du meme groupe en porte 10", bloc)
		}
	}
}
