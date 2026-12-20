package aidros

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/cresius34/aidros/internal/trame"
)

// Filet des familles de liaisons et du câble de l'Orchestrateur Mobius (ordre de
// Julien du 20/12, sur image-11.png : « ce bout de cable ne sert pas a grand chose
// visuellement, et comme les branchements se rajoute par dessus, ca ne fait pas
// propre », puis « baliser les liaisons compatibles entre elles par famille, un peu
// comme ComfyUI ou les blueprints de Unreal Engine », puis « a+b cependant il faudra
// rajouter des noeuds selon les possibles entrees/sorties compatibles, que ca ne se
// branche pas plusieurs sur le meme »).
//
// Trois choses se jugent, et chacune a son raison d'être mesurée :
//
//  1. La souche du câble. Elle venait de `Math.max(48, …)` : 48 px de plat GARANTIS
//     avant la courbe, même sur deux nœuds collés. La même formule était DICQUÉE en
//     deux endroits (le câble posé et l'aperçu du geste), donc corriger un seul des
//     deux laissait l'ancien trait à l'écran. Le filet juge la STRUCTURE (la courbe
//     ne se formule qu'une fois) et non le nom d'une variable.
//
//  2. La couleur par famille. Deux moitiés, et l'une sans l'autre ne dirait rien :
//     une règle CSS sans classe posée ne dessine rien, une classe posée sans règle
//     non plus. La liste des familles se relit CONTRE LES CONSTANTES GO DU REGISTRE,
//     pas contre une liste recopiée dans la page : la page en avait déjà inventé une
//     (`var CATS`, mesuré le 18/12) et rien ne la gardait.
//
//  3. « Un seul lien par entrée ». La garde doit CONSULTER les liens : une fonction
//     qui retourne faux passe verte sur une trame qui déborde. Le message se juge
//     dans les sept langues ET appelé, sinon la page affiche une clé brute.
//
// Quatre choses ne se jugent PAS ici, et les juger aurait interdit une réparation
// juste : le NOM des aides (un renommage ne casse rien), la VALEUR exacte du plafond
// et du plancher de courbure (ce qui compte est qu'ils bornent, pas leur chiffre),
// la COULEUR choisie pour chaque famille (l'humain peut la changer à tout moment),
// et l'ORTHOGRAPHE des messages (le filet les nomme par leur CLÉ).

// regleCSSDeLaPage rend le texte d'une règle CSS, de son sélecteur à son accolade
// fermée. Faux si le sélecteur n'apparait pas : un « ×0 » se lit comme un filet
// amputé sur la moitié CSS, jamais comme un verdict sur la couleur.
func regleCSSDeLaPage(page, selecteur string) (string, bool) {
	i := strings.Index(page, selecteur)
	if i < 0 {
		return "", false
	}
	ouvert := strings.Index(page[i:], "{")
	if ouvert < 0 {
		return "", false
	}
	fermé := strings.Index(page[i+ouvert:], "}")
	if fermé < 0 {
		return "", false
	}
	return page[i : i+ouvert+fermé+1], true
}

// corpsDeLaFonctionDeLaPage rend le corps d'une fonction de la page, accolades
// appariees. Une expression reguliere non gloutonne s'arreterait a la premiere
// accolade fermee : une fonction qui en contient une (un bloc if, un littéral)
// perdrait sa ligne et rougirait sans faute. Le second retour dit si la fonction a
// été trouvée — « pas de fonction » se lit comme un filet amputé, jamais comme un
// verdict.
func corpsDeLaFonctionDeLaPage(page, nom string) (string, bool) {
	i := strings.Index(page, "function "+nom+"(")
	if i < 0 {
		return "", false
	}
	ouvert := strings.Index(page[i:], "{")
	if ouvert < 0 {
		return "", false
	}
	i += ouvert + 1
	profondeur := 1
	for i < len(page) && profondeur > 0 {
		if page[i] == '{' {
			profondeur++
		}
		if page[i] == '}' {
			profondeur--
			if profondeur == 0 {
				break
			}
		}
		i++
	}
	if profondeur != 0 {
		return "", false
	}
	return page[strings.Index(page, "function "+nom+"(") : i+1], true
}

// TestLeCableNaPlusDeSoucheFixe juge la demande du 20/12 sur image-11.png (« ce bout
// de cable ne sert pas a grand chose visuellement »), et sa reprise sur
// image-12.png : « il reste toujours le petit trait a cote des ronds de connecteurs,
// ils ont aussi change de couleurs ».
//
// La cause est geometrique, mesuree (sonde mesurer-cable2.ps1, LARGEUR_NOEM=224 donc
// deux noeuds colles donnent dx=76) : un cable de Bezier cubique part de son port
// avec son premier point de controle en (pa.x + d). Si ce point franchit le second
// (pb.x - d), la courbe DOUBLE EN ARRIERE et dessine un crochet a cote du rond. Avec
// l'ancien d = 48 sur dx = 76 : 224+48 = 272 franchit 300-48 = 252 → CROCHET. D'ou
// « le petit trait ». La couleur de famille ne l'a pas cree, elle l'a RENDU VOYANT
// (il etait gris bord2, il est maintenant ambre ou rouge).
//
// La propriete jugee est donc : pour un cable qui va vers la droite, d ne depasse
// jamais la moitie de l'ecart — pa.x + d <= pb.x - d. A l'egalite les deux points de
// controle coincident au milieu : deux ports alignes rendent une DROITE, pas un plat.
// Et plus aucun plancher constant : 48 px d'abord, puis 8 px dans ma premiere
// reparation — les deux mesurés, les deux sont une souche.
//
// Le filet juge cette borne par l'unique forme qui puisse la tenir (un Math.min
// contre la moitie de l'ecart) ; le banc le prouve, la casse qui retire la borne
// rougit. Ce qui ne se juge pas : le NOM des variables, le coefficient de la courbure
// quand il reste sous la borne, et la COULEUR de la famille.
func TestLeCableNaPlusDeSoucheFixe(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	corps, ok := corpsDeLaFonctionDeLaPage(page, "courbureDuCable")
	if !ok {
		t.Fatal("courbureDuCable introuvable dans la page : le filet ne peut plus juger la courbure")
	}

	if n := strings.Count(corps, "Math.max("); n != 0 {
		t.Errorf("courbureDuCable borne en bas %d fois : un plancher constant redessine le trait au depart du cable (48 px d'abord, 8 px ensuite, mesurés tous les deux)", n)
	}
	if n := strings.Count(page, "Math.max(48"); n != 0 {
		t.Errorf("le plancher de 48 px revient %d fois dans la page : la souche demandée est de nouveau dessinée", n)
	}
	// Les trois bornes se jugent SUR L'ASSIGNATION de d, pas sur le corps entier.
	// Deux trous mesurés au banc du 20/12 : retirer le plafond de 120 laissait le
	// filet VERT (le Math.min de la borne dx/2 satisfaisait « Math.min( » present), et
	// retirer dy du calcul le laissait VERT aussi (var dy=... est encore declare).
	// Leçon du 16/12 rejouee dans un fichier ecrit hier : une garde jugee par region
	// mord la DECLARATION au lieu de la condition.
	assignation := ""
	for _, ligne := range strings.Split(corps, "\n") {
		if strings.Contains(ligne, "var d=") {
			assignation = ligne
			break
		}
	}
	if assignation == "" {
		t.Fatal("aucune ligne « var d= » dans courbureDuCable : le filet ne peut plus juger la courbure")
	}
	if !strings.Contains(assignation, "Math.min(") {
		t.Error("la courbure n'a plus de plafond dans son calcul : un câble très écarté part en ruban au lieu de tourner")
	}
	for _, ecart := range []string{"dx", "dy"} {
		if !strings.Contains(assignation, ecart) {
			t.Errorf("la courbure ne dépend plus de %s dans son calcul : elle ne suit plus la place réelle des ports", ecart)
		}
	}
	// La borne horizontale se juge SUR SA LIGNE, pas sur le corps : l'assignation de d
	// contient deja Math.abs(dx)*0.5, donc une recherche de « dx*0. » dans tout le corps
	// etait satisfaite sans la ligne de borne (mesure du banc : retirer if(dx>0)…
	// laissait le filet vert). Le coefficient se LIT, il n'est pas compare a une
	// formule figee : passer 0.5 a 0.45 est une reparation juste, interdire ce chiffre
	// ne le serait pas. Ce qui est exige est la propriete : pour un cable qui va vers
	// la droite, d ne depasse jamais la moitie de l'ecart, donc pa.x + d <= pb.x - d.
	m := regexp.MustCompile(`dx>0[^;]*Math\.min\(d,\s*dx\*([0-9.]+)\)`).FindStringSubmatch(corps)
	if m == nil {
		t.Error("aucune ligne ne borne la courbure à une fraction de l'écart quand le câble va vers la droite : le premier point de contrôle franchit le second et la courbe double en arrière — le petit trait à côté du rond")
	} else {
		fraction, erreur := strconv.ParseFloat(m[1], 64)
		if erreur != nil {
			t.Errorf("la fraction qui borne la courbure n'est pas un nombre : %q", m[1])
		} else if fraction > 0.5 {
			t.Errorf("la courbure est bornée à %.2f fois l'écart, au-delà de la moitié : le premier point de contrôle franchit le second et la courbe double en arrière — le petit trait à côté du rond", fraction)
		}
	}

	if n := strings.Count(page, "' C'+"); n != 1 {
		t.Errorf("la courbe du câble se formule %d fois, attendu 1 : la formule est dicquée, corriger un seul des deux sites laisse l'autre trait à l'écran", n)
	}

	for _, nom := range []string{"cheminDuCable", "cheminDe"} {
		if _, ok := corpsDeLaFonctionDeLaPage(page, nom); !ok {
			t.Errorf("%s introuvable : le câble ne se dessine plus, ou le filet ne nomme plus la bonne fonction", nom)
		}
	}
	// La formule unique se juge PAR LE SITE de l'appel, pas par un compte global :
	// « cheminDe( » vit déjà dans sa propre définition, donc un compte satisfait
	// n'importe quel site (leçon du 16/12, une forme cherchée partout est satisfaite
	// par n'importe lequel). Les deux dessinateurs — le câble posé, l'aperçu du geste
	// — doivent passer par la même formule, sinon l'un des deux garde l'ancien trait.
	for _, dessinateur := range []string{"cheminDuCable", "brancherLesGestes"} {
		corpsDessinateur, ok := corpsDeLaFonctionDeLaPage(page, dessinateur)
		if !ok {
			t.Errorf("%s introuvable : le filet ne peut plus vérifier qui dessine le câble", dessinateur)
			continue
		}
		if !strings.Contains(corpsDessinateur, "cheminDe(") {
			t.Errorf("%s ne passe pas par cheminDe : ses points de contrôle se calculeraient encore à la main, la courbure y reprendrait sa souche", dessinateur)
		}
	}
}

// TestLesFamillesDeLiaisonsSontCoulees et sa raison d'être : la demande est une
// COULEUR par famille, pas une liste de familles. Les deux moitiés se jugent — une
// règle CSS sans classe posée ne dessine rien, une classe posée sans règle non plus,
// et le filet ne dirait rien si l'une manquait sans l'autre. La liste se relit
// CONTRE LES CONSTANTES DU REGISTRE Go : la page a déjà porté une liste qu'elle
// s'était inventée (`var CATS`, mesuré le 18/12) et l'oubli d'une catégorie n'était
// jugé par rien.
func TestLesFamillesDeLiaisonsSontCoulees(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	familles := []string{trame.CategorieDeclencheur, trame.CategorieBase, trame.CategorieLogique, trame.CategorieMonde, "rejet"}

	liste, ok := corpsDeLaFonctionDeLaPage(page, "familleDuNoeud")
	if !ok {
		t.Fatal("familleDuNoeud introuvable dans la page : le filet ne peut plus juger la famille")
	}
	if !strings.Contains(liste, "categorie") {
		t.Error("familleDuNoeud ne lit pas « categorie » : la famille serait inventée dans la page au lieu de venir du registre")
	}

	for _, famille := range familles {
		cable, ok := regleCSSDeLaPage(page, ".cable.fam-"+famille)
		if !ok {
			t.Errorf("aucune règle CSS pour le câble de la famille %q : la couleur demandée ne dessinera rien", famille)
		} else if !strings.Contains(cable, "stroke:var(--") {
			t.Errorf("la règle du câble de la famille %q ne peint pas une stroke du thème : la couleur ne suivrait pas le thème clair", famille)
		}

		broche, ok := regleCSSDeLaPage(page, ".broche.fam-"+famille)
		if !ok {
			t.Errorf("aucune règle CSS pour la broche de la famille %q : le rond resterait gris, la famille ne se lirait pas au branchement", famille)
		} else if !strings.Contains(broche, "border-color:var(--") {
			t.Errorf("la règle de la broche de la famille %q ne peint pas une border-color du thème : le rond est peint, c'est sa bordure qui porte la famille", famille)
		}
	}

	// Le survol ne doit plus peindre la broche en accentué : la règle d'avant
	// (.broche:hover{border-color:var(--accent)}) écrasait la couleur de famille dès
	// que la souris approchait du rond, donc la famille disparaissait au moment précis
	// où l'humain vise un branchement. Rien ne la gardait, et je l'avais réparée à la
	// main — une réparation sans juge se défait à la séance d'après.
	for _, regle := range []string{".broche.entree:hover", ".broche.sortie:hover"} {
		survol, ok := regleCSSDeLaPage(page, regle)
		if !ok {
			t.Errorf("aucune règle de survol pour %s : la broche n'a plus de signe visuel au geste", regle)
			continue
		}
		if strings.Contains(survol, "--accent") {
			t.Errorf("la règle %s peint en accentué : la couleur de famille s'efface au survol, donc au moment de viser le branchement", regle)
		}
	}
	if n := strings.Count(page, ".broche:hover{"); n != 0 {
		t.Errorf("la règle de survol sans côté revient %d fois : elle écrase les cinq couleurs de famille, les deux moitiés de la page se contredisent", n)
	}

	corpsNoem, ok := corpsDeLaFonctionDeLaPage(page, "elementDuNoem")
	if !ok {
		t.Fatal("elementDuNoem introuvable : le filet ne peut plus juger le raccord des broches")
	}
	if n := strings.Count(corpsNoem, "classeDeFamille("); n < 2 {
		t.Errorf("classeDeFamille appelée %d fois dans elementDuNoem, attendu 2 : les broches d'entrée et de sortie doivent porter la famille", n)
	}
	corpsScene, ok := corpsDeLaFonctionDeLaPage(page, "dessinerScene")
	if !ok {
		t.Fatal("dessinerScene introuvable : le filet ne peut plus juger le raccord des câbles")
	}
	if !strings.Contains(corpsScene, "familleDuLien(") {
		t.Error("dessinerScene ne consulte pas familleDuLien : les câbles resteraient gris même avec les règles CSS posées")
	}
	if !strings.Contains(corpsScene, "classeDeFamille(") {
		t.Error("dessinerScene ne pose pas la classe de famille sur le câble : la règle CSS ne serait raccordée à personne")
	}

	if n := strings.Count(page, "familleDuPort("); n < 2 {
		t.Errorf("familleDuPort appelée %d fois, attendu au moins 2 : le port « rejetes » doit pouvoir se distinguer de la famille de son nœud", n)
	}
}

// TestUnSeulLienParEntreeEtSonMessage juge la phrase « que ca ne se branche pas
// plusieurs sur le meme ». La garde doit CONSULTER les liens de la trame : une
// fonction qui retourne faux passe verte sur une trame qui déborde. Le message se
// juge dans les sept langues ET appelé — une clé absente s'affiche brute à l'écran.
//
// Ce qui ne se juge pas : quel port se libère en premier (l'ordre des ports du
// registre appartient au registre), et le NOM de la fonction d'aide.
func TestUnSeulLienParEntreeEtSonMessage(t *testing.T) {
	page := lireLaPageDeLOrchestrateur(t)

	corps, ok := corpsDeLaFonctionDeLaPage(page, "lienSurEntree")
	if !ok {
		t.Fatal("lienSurEntree introuvable dans la page : le filet ne peut plus juger la garde d'entrée")
	}
	if !strings.Contains(corps, "etatPage.trame") || !strings.Contains(corps, "liens") {
		t.Error("lienSurEntree ne consulte pas les liens de la trame : la garde ne regarde rien et laisse brancher à l'infini")
	}
	if !strings.Contains(corps, "l.entree") {
		t.Error("lienSurEntree ne compare pas l'entrée du lien : la garde confondrait deux ports distincts du même nœud")
	}

	corpsLibre, ok := corpsDeLaFonctionDeLaPage(page, "entreeLibre")
	if !ok {
		t.Fatal("entreeLibre introuvable dans la page : le filet ne peut plus juger le choix du port")
	}
	if !strings.Contains(corpsLibre, "lienSurEntree(") {
		t.Error("entreeLibre n'appelle pas lienSurEntree : la garde est écrite et personne ne la consulte")
	}
	if !strings.Contains(corpsLibre, "regoitPlusDunLiens(") {
		t.Error("entreeLibre n'interroge pas regoitPlusDunLiens : une brique qui réunit ne pourrait plus recevoir deux liens")
	}
	corpsRegoit, ok := corpsDeLaFonctionDeLaPage(page, "regoitPlusDunLiens")
	if !ok {
		t.Fatal("regoitPlusDunLiens introuvable : le filet ne peut plus juger la marque du registre")
	}
	if !strings.Contains(corpsRegoit, "voit_la_liste") {
		t.Error("regoitPlusDunLiens ne lit pas « voit_la_liste » : la marque viendrait de la page, pas du registre")
	}

	if n := regexp.MustCompile(`entreeLibre\s*\(`).FindAllString(page, -1); len(n) < 2 {
		t.Errorf("entreeLibre appelé %d fois, attendu au moins 2 (sa définition et le branchement) : la garde ne serait pas sur le chemin du geste", len(n))
	}

	blocs := blocsDeTRDeLaPage(t, page)
	if len(blocs) != len(languesDuDictionnaire) {
		t.Fatalf("%d blocs de langues trouvés dans la page, attendu %d : le filet ne peut plus juger TR", len(blocs), len(languesDuDictionnaire))
	}
	for _, cle := range []string{"lien_entree_prise", "lien_aucune_entree"} {
		var absentes, vides []string
		for _, langue := range languesDuDictionnaire {
			bloc, trouve := blocs[langue]
			if !trouve {
				absentes = append(absentes, langue+" (bloc introuvable)")
				continue
			}
			valeur, trouve := valeurDeClePlate(bloc, cle)
			if !trouve {
				absentes = append(absentes, langue)
				continue
			}
			if strings.TrimSpace(valeur) == "" {
				vides = append(vides, langue)
			}
		}
		if len(absentes) > 0 {
			t.Errorf("%s absente de %d langue(s) sur %d : %v — l'humain lirait la clé brute en refusant un branchement", cle, len(absentes), len(languesDuDictionnaire), absentes)
		}
		if len(vides) > 0 {
			t.Errorf("%s vide dans %v : le refus se tairait sans raison", cle, vides)
		}
		if n := strings.Count(page, "tr('"+cle+"')"); n < 1 {
			t.Errorf("%s traduite mais appelée %d fois : le message ne passerait jamais à l'écran", cle, n)
		}
	}
}
