package aidros

// Les lignes que le MODE écrit sur le journal de l'application portent-elles encore
// le nom d'hier ?
//
// Pourquoi un FILET et pas une constante : la garde-campagne voudrait un point unique,
// mais en Go 1.25 le premier argument de fmt.Fprintf doit rester une chaîne de format
// LITTÉRALE pour que `go vet` joue son contrôle printf. Écrire
// `Fprintf(os.Stderr, tagDuMode+"consolidation…", …)` ne fait pas rougir le build : ça
// rend vet MUEL sur le format de ces vingt lignes — un silence qui ressemble à un vert.
// Le gain d'un point unique coûte le contrôle de tous les arguments. Les sites restent
// littéraux, et c'est CE TEST qui les tient.
//
// ⚠ CE QUE LE DÉFAUT COÛTE, mesuré avant d'écrire. Le préfixe part dans `os.Stderr`
// de L'APPLICATION, pas dans un fichier de journal : sondé sur ce disque, les quatre
// `.log` de `data\` portent `[jean]` ×**0** (et 2 d'entre eux étaient verrouillés par
// l'instance en service — mon premier comptage rendait « 0 sur 4 fichiers » alors que
// deux n'avaient pas été LUS : faux zéro, rejoué en ouverture partagée).
// Un préfixe qui dérive ne casse donc rien à l'écran. Son coût : les lignes du mode
// deviennent INTROUVABLES pour qui les greppe — exactement ce qui est arrivé à la sonde
// qui compte ce qui reste du nom d'hier (laisse 3 ci-dessous). Le défaut est une
// recherche qui rend zéro et qui a l'air d'une mesure.
//
// Patron des filets qui lisent le source par son nom, avec ses deux leçons appliquées
// (page `filets-lisent-nom-fichier.md`) : on ne lit QUE du code, et on exige la FORME
// sous laquelle le nom est écrit — pas la simple présence de la chaîne.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// tagJournal attrape un préfixe entre crochets en TÊTE d'une chaîne de format, là où
// le Go écrit sur le journal : Fprintf/Fprint/Fprintln vers os.Stderr ou os.Stdout.
//
// ⚠ L'ALTERNANCE EST `ln|f`, PAS `ln|tf`. Mon premier motif écrivait `(?:ln|tf)?` et
// n'attrapait que **3** lignes sur 228, là où `(?:ln|f)?` en attrape **54** : `Fprintf`
// se lit `Fprint` + `f`, pas `Fprint` + `tf`. Le motif compilait sans erreur, tournait
// sans erreur, et comptait le vide — le même défaut que la case 28 du tri, dans mon
// propre filet. Mesuré par un petit programme, pas en relisant le motif.
//
// ⚠ LE `]` N'EST PAS SUIVI D'UN GUILLEMET. Les lignes réelles sont
// `"[aidros] consolidation programmée vers %s\n"` : après le `]` vient UN ESPACE, et le
// guillemet fermant est en fin de chaîne, loin derrière. Un motif qui collerait un
// guillemet après le `]` ne mordrait que la chaîne réduite au préfixe — et son zéro
// passerait pour une mesure.
var tagJournal = regexp.MustCompile(`Fprint(?:ln|f)?\(\s*os\.(?:Stderr|Stdout),\s*"(\[[^\]]{1,24}\])`)

// marquesDhier sont les orthographes du nom d'hier, en minuscules. La comparaison est
// insensible à la casse exprès : un motif à casse unique laisse passer `[Jean]` (leçon
// du 26/11, un `[Jj]ean` ratait tout ce qui monte, `AJEAN_HOME` en tête).
var marquesDhier = []string{"jean", "ajean"}

// tagDuJour est le préfixe que le journal doit porter aujourd'hui.
const tagDuJour = "aidros"

// TestJournalDuModeNaPlusLeNomDhier : aucune ligne du journal de l'application
// n'ouvre plus sa chaîne sur un préfixe au nom d'hier.
func TestJournalDuModeNaPlusLeNomDhier(t *testing.T) {
	fichiers := fichiersDuPaquet(t)

	var sites []string
	negatif := 0
	for nom, brut := range fichiers {
		for _, m := range tagJournal.FindAllStringSubmatch(brut, -1) {
			tag := strings.ToLower(strings.Trim(m[1], "[]"))
			for _, marque := range marquesDhier {
				if tag == marque {
					sites = append(sites, nom+" : "+m[1])
				}
			}
			if tag == tagDuJour {
				negatif++
			}
		}
	}

	if len(sites) > 0 {
		t.Errorf("%d ligne(s) du journal s'ouvrent encore sur le nom d'hier : %s — ces lignes "+
			"ne se retrouvent plus en les grepant sous le nom du produit, et rien à l'écran ne le dit",
			len(sites), strings.Join(sites, " | "))
	}

	// Le NOMBRE du nom d'aujourd'hui est tenu, pas seulement l'absence de celui d'hier :
	// sans ce seuil, effacer les lignes du mode rendrait ce test VERT. Le plancher est
	// celui mesuré sur le dépôt (27/11) : 20 lignes issues du renommage + 6 qui portaient
	// déjà le nom d'aujourd'hui avant la campagne (le garde du millésime du moteur, les
	// reprises de la 0.19). Un plafond n'aurait pas de sens : le mode écrit de plus en plus.
	if negatif < 26 {
		t.Errorf("le journal de l'application ne porte que %d lignes au tag [%s], attendu au moins 26 : "+
			"des lignes du mode ont disparu ou changé de tag, et le test ci-dessus ne peut pas les voir",
			negatif, tagDuJour)
	}
}

// TestTagDuModeResteLitteral : chaque ligne taguée ouvre sa chaîne de format sur le
// tag, LITTÉRALEMENT, et le tag ne porte pas d'espacement de format.
//
// ⚠ CE N'EST PAS UNE PRÉFÉRENCE DE STYLE. Mon idée de départ pour ce geste était le
// point unique de la campagne (une constante `tagDuMode = "[aidros] "`), et c'est `vet`
// qui m'a dit non : un format qui n'est plus une constante littérale ne fait pas
// rougir le build, il rend vet muet sur les arguments de ces lignes.
func TestTagDuModeResteLitteral(t *testing.T) {
	fichiers := fichiersDuPaquet(t)

	tags := 0
	for nom, brut := range fichiers {
		for _, m := range tagJournal.FindAllStringSubmatch(brut, -1) {
			tags++
			if strings.Contains(m[1], "%") {
				t.Errorf("%s : le tag %q contient un %% — le tag serait sorti de la tête de la chaîne, "+
					"et le contrôle printf de vet n'a plus de sens sur ce format", nom, m[1])
			}
		}
	}
	if tags < 26 {
		t.Errorf("seulement %d lignes taguées attrapées par le motif : soit le motif ne mord plus "+
			"(un zéro qui a l'air d'une mesure), soit le tag est sorti de la chaîne de format", tags)
	}
}

// TestTriDuCodeAdmetLeNomDuJour : la sonde HORS DÉPÔT qui compte ce qui reste du nom
// d'hier dans les `.go` doit mordre les lignes du journal SOUS LES DEUX NOMS.
//
// ⚠ LE DÉFAUT EST VENU DE MON RENOMMAGE, et il ne rougissait RIEN. La case 28 de
// `reste-code-vivant-go.ps1` (« journal : préfixe [jean] / [ajean] ») compte les lignes
// du journal pour dire où va le reste du nom d'hier. Son alternance était
// `(jean|ajean)` : après le renommage, elle ne mord plus AUCUNE des 26 lignes. Une case
// qui ne mord plus ne rend pas un rouge, elle rend un **zéro** — et le tri, qui rend
// bien un chiffre, aurait continué de paraître fonctionner.
//
// ⚠ ET MA PREMIÈRE DIAGNOSTIC ÉTAIT FAUX, par ma faute : je comparais le dépôt à un
// motif QUE J'AVAIS ÉCRIT MOI (`"\[(jean|ajean)\]"`, avec un guillemet après le `]`),
// pas au motif du fichier. Relu et DÉCODÉ tel que PowerShell le lit, le motif réel est
// `(?i)"\[(jean|ajean)\]` : le guillemet est AVANT le `[`, il mordait donc bien les
// lignes. Un motif qui n'est pas celui du fichier ne mesure pas le fichier.
//
// Le script vit HORS du dépôt (le dossier des scripts du poste) : un renommage ne le
// fait rougir par rien. D'où ce filet, sur le patron du filet qui LIT un outil (celui
// qui a attrapé le chemin mort de `bump-llamacpp` le 27/11 : build, vet et la suite
// étaient muets, l'outil n'est pas compilé). Poste sans ce dossier : SKIP, pas rouge.
func TestTriDuCodeAdmetLeNomDuJour(t *testing.T) {
	home := AidrosHome()
	// ⚠ Un SKIP n'est pas une mesure. Dans la suite complète, les tests qui appellent
	// testHome posent AIDROS_HOME sur un dossier temporaire et le laissent en place
	// pour ceux qui tournent après eux (mesuré le 21/11 sur le garde-fou du préambule :
	// la mesure n'est pas la même seule et en suite). Sans ce test, la sonde du poste
	// serait introuvable et le filet SKIPrait en croyant rendre un verdict.
	if tmp := os.TempDir(); strings.HasPrefix(home, tmp) {
		t.Skip("le home des données pointe sur un dossier de test (" + home + ") : la sonde du " +
			"poste est injoignable dans la suite ; relancé seul, ce filet joue pour de vrai")
	}
	chemin := cheminTriDuCode()
	if chemin == "" {
		t.Skip("le script de tri n'est pas sous " + home + "\\scripts : rien à relire sur ce poste")
	}
	brut, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatalf("%s : %v", chemin, err)
	}

	ligne := ""
	for _, l := range strings.Split(string(brut), "\n") {
		if strings.Contains(l, "prefixe") && strings.Contains(l, "=") {
			ligne = strings.TrimSpace(l)
			break
		}
	}
	if ligne == "" {
		t.Skipf("%s ne porte plus de case « préfixe » : la sonde a été réécrite, relire sa nouvelle forme", chemin)
	}

	motif, ok := motifPowershell(ligne)
	if !ok {
		t.Fatalf("pas de motif trouvable dans cette ligne du tri : %s", ligne)
	}
	re, err := regexp.Compile(motif)
	if err != nil {
		t.Fatalf("motif %q du tri inutilisable : %v", motif, err)
	}

	// JOUÉ, pas lu : les deux états doivent mordre, une ligne sans rapport ne doit pas.
	avant := `fmt.Fprintf(os.Stderr, "[jean] consolidation programmée vers %s\n", why)`
	neuf := `fmt.Fprintf(os.Stderr, "[aidros] consolidation programmée vers %s\n", why)`
	bruit := `x := map[string]any{}`

	if !re.MatchString(avant) {
		t.Errorf("le motif %q du tri ne mord PAS une ligne du journal sous le nom d'hier : "+
			"la case ne compte plus rien et rend un zéro qui passe pour une mesure", motif)
	}
	if !re.MatchString(neuf) {
		t.Errorf("le motif %q du tri ne mord PAS une ligne du journal sous le nom d'aujourd'hui : "+
			"après le renommage, la case tombe à zéro sans un rouge — le tri compte le vide", motif)
	}
	if re.MatchString(bruit) {
		t.Errorf("le motif %q du tri mord %q : il compte du bruit, le chiffre du tri ne veut plus rien dire",
			motif, bruit)
	}
}

// cheminTriDuCode : le script de tri, s'il est posé sur CE poste.
//
// Il n'est pas dans le dépôt — il vit dans le dossier des scripts du poste, SOUS la
// racine des données. Déduit de AidrosHome(), jamais recopié en dur : la racine se
// résout par AIDROS_HOME, puis AJEAN_HOME, puis /etc/default, puis le défaut plateforme
// (run.go:296). Un chemin recopié n'existerait que chez moi.
//
// ⚠ AidrosHome() rend `…\data` : le dossier `scripts` est DEDANS. Mon premier essai
// faisait filepath.Dir(AidrosHome()) — remonté d'un cran, il cherchait le script dans
// `…\Cresius\scripts`, qui n'existe pas, et le test partait en SKIP en croyant rendre
// un verdict. Un SKIP n'est pas une mesure : vérifier le chemin, pas seulement le vert.
func cheminTriDuCode() string {
	p := filepath.Join(AidrosHome(), "scripts", "reste-code-vivant-go.ps1")
	if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
		return p
	}
	return ""
}

// fichiersDuPaquet : les `.go` du paquet, hors `_test.go` — un test qui écrit
// "[jean]" dans une chaîne d'attente ne salit pas le journal de l'application.
func fichiersDuPaquet(t *testing.T) map[string]string {
	t.Helper()
	entrees, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("lecture du paquet : %v", err)
	}
	out := map[string]string{}
	for _, e := range entrees {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Clean(n))
		if err != nil {
			t.Fatalf("%s : %v", n, err)
		}
		out[n] = string(b)
	}
	if len(out) < 100 {
		t.Fatalf("%d fichiers .go lus : le paquet en compte des centaines, le balayage ne porte pas", len(out))
	}
	return out
}

// motifPowershell : le motif de la case, tel que PowerShell le DÉCODE — pas tel qu'il
// est écrit. Une chaîne PowerShell à guillemets doubles rend `""` en `"`, et c'est le
// résultat qui est compilé en regex. Rendre le texte brut, c'est compiler `""` et se
// tromper de motif (ma faute d'avant, exactement).
func motifPowershell(ligne string) (string, bool) {
	i := strings.LastIndex(ligne, "= ")
	if i < 0 {
		return "", false
	}
	d := strings.Split(strings.TrimSpace(ligne[i+2:]), `"`)
	if len(d) < 3 {
		return "", false
	}
	brut := strings.Join(d[1:len(d)-1], `"`) // les guillemets doublés rendus simples
	return strings.ReplaceAll(brut, `""`, `"`), true
}
