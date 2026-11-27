package aidros

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Filets de la tranche « les classes de style du mode » (27/11 au soir).
//
// Une classe CSS n'est persistée nulle part : le CSS et le JS sortent du même
// binaire, ils changent donc ensemble, et le navigateur n'en garde aucune trace.
// Le risque n'est donc pas une donnée perdue, c'est une DISSOCIATION : le CSS
// renommé et le JS qui ajoute encore l'ancienne classe, ou l'inverse. Le défaut
// est invisible — la page s'affiche, elle n'a juste plus l'habillage du mode.
//
// Le filet joue donc la PARITÉ des deux côtés, ce qu'aucune recherche d'un seul
// nom ne voit.

// Les quatre classes du mode, par leur nom d'aujourd'hui.
var classesMode = []string{"aidros-mode", "aidros-history", "aidros-voice", "hist-aidros"}

// leurs noms d'hier, qui ne doivent plus servir de classe NULLE PART.
var classesModeAvant = []string{"jean-mode", "jean-history", "jean-voice", "hist-jean"}

// lit le CSS et tous les JS de l'interface. Balayage PAR CONTENU : os.ReadDir,
// pas une liste de noms de fichiers — un renommage déplace du JS dans un autre
// fichier (l'assembleur trie par nom), et un filet qui nomme ses fichiers rougit
// pour un motif sans rapport avec sa règle.
func lireInterface(t *testing.T) (css string, js map[string]string) {
	t.Helper()

	brut, err := os.ReadFile(filepath.Join("ui", "src", "styles.css"))
	if err != nil {
		t.Fatalf("ui/src/styles.css : %v", err)
	}
	css = string(brut)

	js = map[string]string{}
	entrees, err := os.ReadDir(filepath.Join("ui", "src", "js"))
	if err != nil {
		t.Fatalf("ui/src/js : %v", err)
	}
	for _, e := range entrees {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".js") {
			continue
		}
		b, err := os.ReadFile(filepath.Join("ui", "src", "js", e.Name()))
		if err != nil {
			t.Fatalf("%s : %v", e.Name(), err)
		}
		js[e.Name()] = string(b)
	}
	// Un balayage qui ne trouve presque rien est un balayage cassé, pas un succès.
	if len(css) < 100_000 || len(js) < 10 {
		t.Fatalf("balayage suspect : CSS %d octets, %d fichiers JS", len(css), len(js))
	}
	return css, js
}

// sélecteurs de classe du CSS, et classes que le JS manipule sur <body>.
//
// Le motif CSS ne s'ancre PAS sur un séparateur : le CSS du mode écrit
// « body.aidros-mode », où le point est précédé d'une lettre. Ancre réelle : le
// nom est borné par autre chose qu'un caractère de nom, devant comme derrière.
// C'est assez pour la sous-chaîne — « ajean-mode » porte un « a » devant son
// point, donc « .jean-mode » ne s'y trouve pas.
//
// RE2, pas de Perl : le regexp de Go ne connaît NI lookahead NI lookbehind. Mon
// premier jet portait « (?<!…) » : il ne compilait pas, et il ne rougissait QUE
// sur les lignes où le point suivait un séparateur — ce qui faisait croire à une
// règle trop étroite, pas à un motif inexistant.
//
// Les bornes sont vérifiées À LA MAIN sur l'index, et non par un caractère
// capturé : un `(.)?` dans le motif AVALE le caractère suivant, et
// « body.aidros-mode.aidros-history » perdait alors sa deuxième classe.
var (
	reDebutClasse = regexp.MustCompile(`\.[a-zA-Z][a-zA-Z0-9_-]*`)
	reClasseJS    = regexp.MustCompile(`classList\.(?:add|remove|toggle|contains)\(\s*'([a-zA-Z][a-zA-Z0-9_-]*)'`)
	// add/toggle seulement : « pose » veut dire allume, pas « regarde ».
	reClasseJSPosee = regexp.MustCompile(`classList\.(?:add|toggle)\(\s*'([a-zA-Z][a-zA-Z0-9_-]*)'`)
)

// parFichier : la même classe dans un même fichier compte UNE fois. Sans ce tri,
// mon premier relevé annonçait « 6 fichiers » là où il y en avait quatre, parce que
// le nombre d'occurrences se prenait pour le nombre de fichiers.
func parFichier(js map[string]string, re *regexp.Regexp) map[string][]string {
	vus := map[string]map[string]bool{}
	out := map[string][]string{}
	for nom, texte := range js {
		for _, m := range re.FindAllStringSubmatch(texte, -1) {
			if vus[m[1]] == nil {
				vus[m[1]] = map[string]bool{}
			}
			if vus[m[1]][nom] {
				continue
			}
			vus[m[1]][nom] = true
			out[m[1]] = append(out[m[1]], nom)
		}
	}
	return out
}

// nomVrai : caractère de nom (lettre, chiffre, tiret bas, tiret).
func nomVrai(c byte) bool {
	return c == '_' || c == '-' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// selecteursCSS : toute classe que le CSS définit. Un nom est retenu s'il est
// borné derrière (fin de fichier = borné). Devant, seul le point compte : un
// « . » suivi d'un nom est un sélecteur, où qu'il soit — « body.x » en est un.
func selecteursCSS(css string) map[string]bool {
	out := map[string]bool{}
	for _, m := range reDebutClasse.FindAllStringIndex(css, -1) {
		fin := m[1]
		if fin < len(css) && nomVrai(css[fin]) {
			continue // le nom continue : « .jean » dans « .jean-mode » n'est pas une classe
		}
		out[css[m[0]+1:fin]] = true
	}
	return out
}

// les deux relevés, par fichier. Deux helpers identiques étaient un mort en
// puissance : retirés sitôt vus au compteur d'occurrences, pas à l'œil.
func classesQueLeJSManipule(js map[string]string) map[string][]string {
	return parFichier(js, reClasseJS)
}

func classesQueLeJSPose(js map[string]string) map[string][]string {
	return parFichier(js, reClasseJSPosee)
}

// sitesDePose : le NOMBRE d'endroits où chaque classe est posée, tous fichiers
// confondus. Distinct du relevé par fichier ci-dessus : « dans quels fichiers » et
// « combien de fois » ne se recouvrent pas — .aidros-history est posée DEUX fois
// dans un seul fichier. Confondre les deux donnait « 1 posée, attendu 2 » sur un
// fichier parfaitement intact.
func sitesDePose(js map[string]string) map[string]int {
	out := map[string]int{}
	for _, texte := range js {
		for _, m := range reClasseJSPosee.FindAllStringSubmatch(texte, -1) {
			out[m[1]]++
		}
	}
	return out
}

// 1. Plus aucune des quatre classes ne s'écrit au nom d'hier, ni comme sélecteur
// CSS ni comme chaîne JS. Le motif est ANCRÉ (le point du sélecteur, l'apostrophe
// de la chaîne) : la sous-chaîne nue ne peut rien prouver, « ajean-mode » — la clé
// localStorage du mode — contient « jean-mode » sans être une classe.
func TestClassesModePlusAuNomDHier(t *testing.T) {
	css, js := lireInterface(t)
	sels := selecteursCSS(css)

	for _, avant := range classesModeAvant {
		if sels[avant] {
			t.Errorf("styles.css définit encore le sélecteur .%s", avant)
		}
		for nom, texte := range js {
			for _, motif := range []string{"'" + avant + "'", "." + avant} {
				if strings.Contains(texte, motif) {
					t.Errorf("%s nomme encore la classe %q (motif %s)", nom, avant, motif)
				}
			}
		}
	}
}

// 2. LA PARITÉ, le vrai de ce filet. Pour chaque classe du mode : le CSS la définit,
// le JS la manipule, et surtout quelqu'un la POSE (add/toggle — pas seulement
// contains : une classe que personne ne pose est un sélecteur qui ne s'allume
// jamais). Un seul côté suffit à faire taire l'habillage du mode sans une erreur,
// et c'est exactement ce qu'un renommage à la main produit.
//
// ⚠ SA LIMITE, mesurée à la contre-épreuve (27/11) : la parité juge des NOMS, pas
// des SITES. Un seul des six sites JS laissé à l'ancien nom ne la fait pas rougir —
// le nom neuf est manipulé ailleurs, donc « quelqu'un le pose » reste vrai. Ce
// défaut-là est attrapé par TestClassesModePlusAuNomDHier, qui est le filet des
// sites. Les deux se partagent le travail : la parité dit « les deux côtés vivent »,
// le résidu dit « plus personne n'écrit l'ancien ». Prétendre que la parité attrape
// les deux serait un filet qui salue sa propre casse.
func TestPariteCSSJSClassesMode(t *testing.T) {
	css, js := lireInterface(t)
	sels := selecteursCSS(css)
	manips := classesQueLeJSManipule(js)
	poses := classesQueLeJSPose(js)

	for _, c := range classesMode {
		if !sels[c] {
			t.Errorf("styles.css ne définit plus .%s : le JS l'ajoute et rien ne la style", c)
		}
		fichiers := manips[c]
		if len(fichiers) == 0 {
			t.Errorf("aucun JS ne manipule .%s : le CSS la définit dans le vide", c)
			continue
		}
		sort.Strings(fichiers)
		posant := poses[c]
		if len(posant) == 0 {
			t.Errorf("aucun JS ne POSE .%s (add/toggle) : le CSS la définit, plus personne ne l'allume", c)
			continue
		}
		sort.Strings(posant)
		t.Logf("%-16s CSS .%s + manipulée dans %d fichier(s), posée dans %d : %s",
			c, c, len(fichiers), len(posant), strings.Join(posant, ", "))
	}
}

// 3. LE PIÈGE MESURÉ, figé. La clé localStorage qui mémorise le mode s'appelle
// « ajean-mode » et CONTIENT la sous-chaine « jean-mode », le nom d'hier de la
// classe. Un renommage de la classe par la sous-chaîne nue l'aurait réécrite en
// « aaidros-mode » : le mode sauvegardé de l'humain repart à « project » au
// prochain ouverture, sans une erreur nulle part.
//
// Cette assertion n'est pas « ne jamais renommer cette clé » : c'est « la renommer
// est une TRANCHE, pas un accident ». La clé est persistée dans le navigateur, pas
// sur le disque — migrate_noms ne la voit pas, et aucun poste ne peut la migrer
// depuis Go. Celle-là se règle en lisant l'ancienne au premier démarrage et en
// réécrivant la nouvelle.
func TestCleLocalStorageduModeEstDistingueeDeLaClasse(t *testing.T) {
	_, js := lireInterface(t)

	trouvée := false
	for nom, texte := range js {
		if !strings.Contains(texte, "classList.toggle('aidros-mode'") {
			continue
		}
		trouvée = true
		if !strings.Contains(texte, "'ajean-mode'") {
			t.Errorf("%s : la classe est au nom neuf mais la clé localStorage du mode a été entraînée avec elle : "+
				"le mode mémorisé du navigateur est perdu. La clé se lit et se migre, elle ne se remplace pas en même temps que la classe.", nom)
		}
	}
	if !trouvée {
		t.Fatal("aucun fichier JS n'ajoute .aidros-mode : le mode du tout-venant n'habille plus rien")
	}
}

// 5. LA RÈGLE GÉNÉRALE, celle qui attrape le site oublié.
//
// Elle vient d'une contre-épreuve qui a fait défaut (27/11) : renommer UN SEUL des
// six sites JS en un nom inventé (« jean-histoire ») ne faisait rougir personne.
// TestClassesModePlusAuNomDHier ne voit que les QUATRE noms d'hier connus, et la
// parité juge des noms globaux, pas des sites. Le site oublié porte un nom que
// personne ne connaît — il faut donc une règle qui ne nomme RIEN :
//
//	toute classe que le JS touche doit être définie par le CSS.
//
// Le CSS et le JS sortent du même binaire : une classe touchée et jamais définie
// est un branchement à vide, aujourd'hui comme dans un an, quel que soit son nom.
//
// ⚠ QUATRE exceptions, et elles sont MESURÉES, pas décrétées : « fade »,
// « installed », « rec », « wave ». Elles sont posées par le JS (1, 1, 1 et 2 fois)
// sans aucun sélecteur CSS, VÉRIFIÉES SUR HEAD — donc antérieures à cette tranche,
// pas produites par elle. La liste est bornée exprès : y entrer une classe du mode
// demanderait de la nommer ici, ce qui se voit.
var orphelinesConnues = map[string]int{ // nom → poses mesurées sur HEAD
	"fade":      1,
	"installed": 1,
	"rec":       1,
	"wave":      2,
}

func TestTouteClasseToucheeParLeJSestDefinie(t *testing.T) {
	css, js := lireInterface(t)
	sels := selecteursCSS(css)
	touchees := classesQueLeJSManipule(js)

	for _, c := range classesMode {
		if _, ok := orphelinesConnues[c]; ok {
			t.Errorf("%s est listée comme orpheline connue : une classe du mode doit être stylée", c)
		}
	}

	for c, fichiers := range touchees {
		if sels[c] {
			continue
		}
		poses, admise := orphelinesConnues[c]
		if admise {
			// Le compte MESURÉ est rappelé dans la faute : une exception gelée sans
			// sa mesure gèle aussi le jour où elle cesse d'être vraie.
			sort.Strings(fichiers)
			t.Logf("exception connue assumée : .%s posée dans %d fichier(s) (%s) — %d poses sans sélecteur, mesurées sur HEAD",
				c, len(fichiers), strings.Join(fichiers, ", "), poses)
			continue
		}
		sort.Strings(fichiers)
		t.Errorf("le JS touche .%s dans %s, et aucun sélecteur CSS ne la défine : la classe est posée dans le vide",
			c, strings.Join(fichiers, ", "))
	}
}

// 6. Le nombre de poses de chaque classe du mode est FIGÉ. Pas pour punir un
// ajout : pour que le jour où un site est laissé de côté par un renommage, le
// compte bouge et nomme la classe. Un seul site sur quatre classes du mode, c'est
// un fichier — la règle générale ci-dessus l'attrape par le nom, celle-ci par le
// compte. Les deux se recouvrent exprès : un renommage raté doit rougir deux fois.
func TestCompteDePoseDesClassesMode(t *testing.T) {
	_, js := lireInterface(t)
	poses := sitesDePose(js)

	attendu := map[string]int{
		"aidros-mode":    1,
		"aidros-history": 2,
		"aidros-voice":   1,
		"hist-aidros":    1,
	}
	for c, n := range attendu {
		got := poses[c]
		if got != n {
			t.Errorf(".%s posée %d fois, attendu %d : un site de pose a bougé (renommage raté, ou ajout à figer ici)", c, got, n)
		}
	}
}

// 4. Le CSS ne doit pas garder les DEUX noms de la même classe : le générateur
// d'interface ne supprime rien, un doublon survivrait au renommage et stylrait
// encore l'interface d'un navigateur qui n'a pas rechargé — avec deux jeux de règles
// qui se contredisent sur la même page.
func TestPasDeDoublonAncienNeuf(t *testing.T) {
	css, _ := lireInterface(t)
	sels := selecteursCSS(css)

	for i, neuf := range classesMode {
		avant := classesModeAvant[i]
		if sels[neuf] && sels[avant] {
			t.Errorf("styles.css définit .%s ET .%s : le renommage a ajouté sans retirer", neuf, avant)
		}
	}
}
