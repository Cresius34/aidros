package aidros

import (
	"regexp"
	"strings"
	"testing"
)

// Le « + » des presets demandait le moteur à sa place : il appelait openMoe()
// en premier et ne proposait l'éditeur llama.cpp qu'en repli. Ces filets tiennent
// trois choses : la question est posée, le choix est LU (askChoice, pas seulement
// une fenêtre ouverte), et les deux fenêtres gardent le même avis sur ce que le
// poste peut charger.

const (
	cleQuestionMoteur = "presets.pick_engine_ask"
	cleMoteurStrata   = "presets.engine_strata"
	cleMoteurNemo     = "presets.engine_nemochonk"
	cleMoteurLlama    = "presets.engine_llama"
)

// corpsFonction rend le texte de la fonction dont l'en-tête commence par
// `enTete`, jusqu'à l'accolade qui la referme. Ancrer sur l'en-tête et non
// chercher dans tout le fichier : une forme cherchée partout est satisfaite par
// n'importe lequel des appels du même nom, et casser l'un laissait les autres
// verts.
func corpsFonction(t *testing.T, source, enTete string) string {
	t.Helper()
	départ := strings.Index(source, enTete)
	if départ < 0 {
		t.Fatalf("en-tête %q introuvable — la fonction a-t-elle été renommée ou déplacée ?", enTete)
	}
	i := strings.Index(source[départ:], "{")
	if i < 0 {
		t.Fatalf("aucun corps après %q", enTete)
	}
	corps := source[départ+i:]
	profondeur, fin := 0, -1
	for j, r := range corps {
		if r == '{' {
			profondeur++
		} else if r == '}' {
			profondeur--
			if profondeur == 0 {
				fin = j
				break
			}
		}
	}
	if fin < 0 {
		t.Fatalf("corps de %q jamais refermé", enTete)
	}
	return corps[:fin+1]
}

func sourceJs(t *testing.T, nom string) string {
	t.Helper()
	for chemin, contenu := range sourcesJavaScript(t) {
		if strings.HasSuffix(chemin, nom) {
			return contenu
		}
	}
	t.Fatalf("%s absent des sources JavaScript", nom)
	return ""
}

func TestCrochetAddPresetDemandeLeMoteur(t *testing.T) {
	corps := corpsFonction(t, sourceJs(t, "07-models.js"), "const addPreset = async")

	for _, attendu := range []string{
		"moeDisponible(",
		"askConfirm(",
		"askChoice(",
		"choices:",
		"'" + cleQuestionMoteur + "'",
		"'" + cleMoteurStrata + "'",
		"'" + cleMoteurNemo + "'",
		"'" + cleMoteurLlama + "'",
		"openItem('preset', '')",
	} {
		if !strings.Contains(corps, attendu) {
			t.Errorf("addPreset ne contient plus %q : le + cesserait de demander le moteur, ou lirait un choix qu'aucune fenêtre ne pose", attendu)
		}
	}

	if strings.Count(corps, "openItem('preset', '')") < 2 {
		t.Error("addPreset ne mène plus à l'éditeur llama.cpp que d'un côté : le choix « llama.cpp » serait sans effet")
	}

	troisMoteurs := regexp.MustCompile(`choices:\s*\[[^\]]*value:'moe'[^\]]*value:'nemochonk'[^\]]*value:'llama'`)
	if !troisMoteurs.MatchString(corps) {
		t.Error("la liste de choix ne porte plus les trois moteurs dans l'ordre moe, nemochonk puis llama")
	}

	if !strings.Contains(corps, "moeViserLaForme('nemochonk')") {
		t.Error("le choix NemoChonk n'oriente plus la fenêtre vers un moteur de cette forme : il ouvrirait le moteur standard")
	}
}

// Le choix ne suffit pas : il faut que quelqu'un aille chercher le moteur de la
// forme demandée dans la liste de ce que le poste a posé.
func TestLaFormeDuMoteurEstViséeParLaFenêtre(t *testing.T) {
	corps := corpsFonction(t, sourceJs(t, "10b-moe.js"), "function moeViserLaForme(")

	for _, attendu := range []string{"moteurs", "forme", "moeMoteur ="} {
		if !strings.Contains(corps, attendu) {
			t.Errorf("moeViserLaForme ne contient plus %q : le choix NemoChonk ne sélectionnerait aucun moteur posé", attendu)
		}
	}
}

// TestAvisMoteurIdentiqueAuxDeuxFenetres : moeDisponible décide si la question
// vaut la peine d'être posée ; openMoe décide si sa fenêtre s'ouvre. Si l'une
// assouplit sa condition sans l'autre, le + propose Strata et la fenêtre le
// refuse — l'ancien repli silencieux, mais cette fois derrière une question.
func TestAvisMoteurIdentiqueAuxDeuxFenetres(t *testing.T) {
	moeJs := sourceJs(t, "10b-moe.js")
	dispo := corpsFonction(t, moeJs, "async function moeDisponible()")
	ouvre := corpsFonction(t, moeJs, "async function openMoe(")

	if !strings.Contains(dispo, "loadMoe()") {
		t.Error("moeDisponible ne relit plus /api/moe : il déciderait sur un état périmé")
	}

	avis := func(corps string) string {
		var vus []string
		for _, indice := range []string{"supported", "modern", "!moeState"} {
			if strings.Contains(corps, indice) {
				vus = append(vus, indice)
			}
		}
		return strings.Join(vus, " ")
	}
	if a, b := avis(dispo), avis(ouvre); a != b {
		t.Errorf("les deux fenêtres ne jugent plus pareil : moeDisponible regarde [%s], openMoe regarde [%s]", a, b)
	}
}

// blocsDeLangue découpe 00a-i18n-data.js en un morceau PAR langue. S'arrêter à
// la fin du fichier laisserait le bloc « fr » courir jusqu'au bout, donc lire
// les valeurs anglaises comme françaises : une clé absente du français passait,
// et le message accusait « pas traduit » au lieu de « absente ».
func blocsDeLangue(t *testing.T, i18n string) map[string]string {
	t.Helper()
	repasses := regexp.MustCompile(`(?m)^(\w+):\s*\{\s*$`).FindAllStringSubmatchIndex(i18n, -1)
	if len(repasses) < 2 {
		t.Fatalf("%d bloc(s) de langue trouvé(s), attendu au moins 2", len(repasses))
	}
	blocs := map[string]string{}
	for i, p := range repasses {
		fin := len(i18n)
		if i+1 < len(repasses) {
			fin = repasses[i+1][0]
		}
		blocs[i18n[p[2]:p[3]]] = i18n[p[1]:fin]
	}
	return blocs
}

// valeurDeCle rend la valeur de `cle` dans le bloc `langue`, et dit si elle a
// été trouvée.
func valeurDeCle(bloc, cle string) (string, bool) {
	motif := regexp.MustCompile(`(?m)^\s*"` + regexp.QuoteMeta(cle) + `":\s*"((?:[^"\\]|\\.)*)",?\s*$`)
	trouve := motif.FindStringSubmatch(bloc)
	if trouve == nil {
		return "", false
	}
	return trouve[1], true
}

func TestClesQuestionMoteurDansLesDeuxLangues(t *testing.T) {
	i18n := sourceJs(t, "00a-i18n-data.js")
	blocs := blocsDeLangue(t, i18n)

	for _, cle := range []string{cleQuestionMoteur, cleMoteurStrata, cleMoteurNemo, cleMoteurLlama} {
		parLangue := map[string]string{}
		for _, langue := range []string{"fr", "en"} {
			valeur, trouvée := valeurDeCle(blocs[langue], cle)
			if !trouvée {
				t.Errorf("clé %q absente du bloc %q : l'écran afficherait la clé elle-même", cle, langue)
				continue
			}
			if strings.TrimSpace(valeur) == "" {
				t.Errorf("clé %q vide en %q", cle, langue)
			}
			parLangue[langue] = valeur
		}
		if len(parLangue) == 2 && parLangue["fr"] == parLangue["en"] {
			t.Errorf("clé %q : le %q n'est pas traduit, valeur identique au français %q", cle, cle, parLangue["fr"])
		}
	}

	// Le nombre attendu se LIT dans le fichier, il ne se décrète pas. Mesure :
	// cinq langues ajoutées au dictionnaire, ce filet rendait « la clé apparaît 7
	// fois, attendu 2 (une par langue) » alors que les sept valeurs étaient
	// traduites (relues : « ¿Para qué motor… », « Für welche Engine… », « Voor
	// welke engine… »). Un compte écrit à la main doit être réécrit à chaque
	// langue ; blocsDeLangue les découpe déjà, il n'y a qu'à le compter.
	for _, cle := range []string{cleQuestionMoteur, cleMoteurStrata, cleMoteurNemo, cleMoteurLlama} {
		if n := strings.Count(i18n, `"`+cle+`"`); n != len(blocs) {
			t.Errorf("clé %q apparaît %d fois, attendu %d (une par bloc de langue) — un doublon fausse la parité", cle, n, len(blocs))
		}
	}
}

// Le texte promis à l'écran ne se décrète pas : il se relit dans le fichier.
func TestQuestionMoteurRedigeedansLeFichier(t *testing.T) {
	blocs := blocsDeLangue(t, sourceJs(t, "00a-i18n-data.js"))
	extraire := func(langue, cle string) string {
		valeur, _ := valeurDeCle(blocs[langue], cle)
		return valeur
	}

	if q := extraire("fr", cleQuestionMoteur); !strings.Contains(strings.ToLower(q), "moteur") {
		t.Errorf("la question posée en français ne nomme pas le moteur : %q", q)
	}
	if s := extraire("fr", cleMoteurStrata); !strings.Contains(s, "Strata") {
		t.Errorf("le choix Strata ne nomme pas Strata : %q", s)
	}
	if n := extraire("fr", cleMoteurNemo); !strings.Contains(n, "NemoChonk") {
		t.Errorf("le choix NemoChonk ne nomme pas NemoChonk : %q", n)
	}
	if l := extraire("fr", cleMoteurLlama); !strings.Contains(l, "llama.cpp") {
		t.Errorf("le choix llama.cpp ne nomme pas llama.cpp : %q", l)
	}
}
