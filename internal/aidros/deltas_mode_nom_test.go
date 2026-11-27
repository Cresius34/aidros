package aidros

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Filets de la tranche « deltas du fil du mode + clé des scripts » (27/11).
//
// Ce qui est en jeu n'est PAS une écriture moche. Les noms d'hier sont PERSISTÉS
// dans le journal de chaque conversation archivée (bbolt), et migrate_noms ne
// migre que les fichiers du disque. Un delta lu sous un seul nom ne lève aucune
// erreur : il ne fait pas partie du fil. Le fil du mode devient PLUS COURT à
// l'écran, sans un mot — le même piège que les noms d'outils, au même endroit.

// La table de tolérance côté Go doit porter les deux deltas, et RIEN D'AUTRE :
// un nom qui n'est pas un delta du mode n'y a rien à faire, il ferait passer la
// double lecture pour un trou noir.
func TestDeltasModeAvantTable(t *testing.T) {
	if got := len(deltasModeAvant); got != 2 {
		t.Errorf("deltasModeAvant porte %d entrées, attendu 2 (tâche, message spontané) : "+
			"la table est lue par le filtre du journal, une entrée en trop y cherche une clé inventée", got)
	}
	if deltasModeAvant[jeanTaskDeltaAvant] != aidrosTaskDelta {
		t.Errorf("delta de tâche : %q → %q", jeanTaskDeltaAvant, deltasModeAvant[jeanTaskDeltaAvant])
	}
	if deltasModeAvant[jeanPostDeltaAvant] != aidrosPostDelta {
		t.Errorf("delta de message spontané : %q → %q", jeanPostDeltaAvant, deltasModeAvant[jeanPostDeltaAvant])
	}
}

// deltaDuMode est le seul endroit où le Go admet l'ancien nom. Joué sur les cas qui
// comptent, dont les deux qui ne se ressemblent pas : une valeur VIDE est une
// valeur, une ABSENCE n'en est pas une.
func TestDeltaDuModeLitLesDeuxNoms(t *testing.T) {
	cas := []struct {
		nom     string
		log     map[string]any
		cle     string
		attendu any
		trouvé  bool
	}{
		{"écrit sous le nom d'aujourd'hui",
			map[string]any{aidrosTaskDelta: "arrosage"}, aidrosTaskDelta, "arrosage", true},
		{"écrit sous le nom d'hier, un poste qui n'a pas re-discuté",
			map[string]any{jeanTaskDeltaAvant: "arrosage"}, aidrosTaskDelta, "arrosage", true},
		// La valeur vide EST une valeur : un delta de tâche peut porter "". Traiter
		// le vide comme une absence ferait ressortir la tâche du journal au lieu de
		// la retirer — le fil grossirait.
		{"vide sous le nom d'aujourd'hui",
			map[string]any{aidrosTaskDelta: ""}, aidrosTaskDelta, "", true},
		{"vide sous le nom d'hier",
			map[string]any{jeanTaskDeltaAvant: ""}, aidrosTaskDelta, "", true},
		{"aucun des deux noms",
			map[string]any{"user": "bonjour"}, aidrosTaskDelta, nil, false},
		// Le nom d'aujourd'hui GAGNE : sinon une conversation à moitié migrée
		// relirait la valeur d'hier par-dessus celle que l'humain vient de poser.
		{"les deux noms posés",
			map[string]any{jeanTaskDeltaAvant: "hier", aidrosTaskDelta: "aujourd'hui"},
			aidrosTaskDelta, "aujourd'hui", true},
		// Un delta d'un AUTRE type ne doit pas être admis par accident : la table
		// ne connaît que les deux du mode.
		{"delta d'un autre type, sous un nom d'hier qui n'est pas le sien",
			map[string]any{"tool_used": "x"}, aidrosTaskDelta, nil, false},
	}
	for _, c := range cas {
		v, trouvé := deltaDuMode(c.log, c.cle)
		if trouvé != c.trouvé {
			t.Errorf("%s : trouvé=%v, attendu %v", c.nom, trouvé, c.trouvé)
			continue
		}
		if c.trouvé && v != c.attendu {
			t.Errorf("%s : rendu %v, attendu %v", c.nom, v, c.attendu)
		}
	}
}

// Le journal d'une conversation archivée d'avant : le filtre qui retire les deltas
// de tâche du journal doit les RETIRER aussi sous le nom d'hier. Lu sous un seul
// nom, la tâche d'un poste d'avant reste collée dans le journal — le fil grossit
// silencieusement, sans une erreur nulle part.
func TestDeltaTacheSortDuJournalSousLesDeuxNoms(t *testing.T) {
	// Le filtre est une branche dans le compactage du journal ; le rejouer ici
	// demanderait une conversation entière. Ce qui est mesuré est la condition
	// elle-même, jouée comme le code la pose.
	for _, cle := range []string{aidrosTaskDelta, jeanTaskDeltaAvant} {
		ev := LogEvent{Seq: 1, TS: 1, Delta: map[string]any{cle: map[string]any{"name": "arrosage"}}}
		if _, ok := deltaDuMode(ev.Delta, aidrosTaskDelta); !ok {
			t.Errorf("delta de tâche sous %q non reconnu : il resterait dans le journal, et le fil "+
				"du mode grossirait à chaque tâche d'un poste d'avant", cle)
		}
	}
}

// TestDeltasPariteAvecLeJS : le Go et le JavaScript nomment les MÊMES deltas, et
// le JS les lit bien sous les deux noms.
//
// Pourquoi lire les fichiers : le contrat vit dans les DEUX langues et rien ne les
// relie à la compilation. Le Go écrit « aidros_post » ; si le JS ne lisait que
// « jean_post », le message que le mode s'envoie à lui-même disparaîtrait de
// l'écran — sans une ligne d'erreur, ni d'un côté ni de l'autre. Patron des filets
// qui lisent le source par son nom (pieces_jointes_marque_test.go, i18n_pont_test.go).
//
// ⚠ CHAQUE NOM EST CHERCHÉ DANS LE FICHIER QUI LE PORTE. Ma première version
// demandait les SIX noms dans CHACUN des deux fichiers : rouge sur les deux, et le
// rouge MENTAIT — 09-stream.js porte bien les deltas, 16-tasks.js porte bien la
// clé des scripts. Un attendu trop large rend un rouge qui accuse le mauvais
// fichier, et le réflexe est alors de « réparer » en dupliquant des chaînes inutiles.
// ⚠ ET LE NOM DOIT ÊTRE LU, PAS DÉCLARÉ NI CITÉ. Deux faiblesses trouvées par mes
// PROPRES contre-épreuves, la même séance :
//   - la première cherchait la chaîne dans TOUT le fichier : un COMMENTAIRE qui
//     écrit « jean_task » la faisait passer, code cassé ou non ;
//   - le commentaire retiré, la CASSE du code restait VERTE dès qu'une
//     DÉCLARATION survivait : `const DELA_T_AVANT='jean_task';` contient la chaîne
//     alors que plus rien ne la lit. Une déclaration n'est pas une lecture.
//
// D'où la colonne `lecture` : la forme SOUS LAQUELLE le nom est lu. Deux formes
// coexistent dans le JS, mesurées avant d'écrire (les figer d'après mon hypothèse
// aurait rendu un rouge sur mon propre code intact) :
//   - le delta de tâche est INDEXÉ : `d[DELA_T]`, dans la fonction qui filtre ;
//   - le message spontané est TRANSMIS à l'indexeur : `delaNulle(d,DELA_P,…)`,
//     donc le nom y apparaît en argument, jamais entre crochets.
//
// Déclarée et jamais ni indexée ni transmise, la constante ne prouve rien.
func TestDeltasPariteAvecLeJS(t *testing.T) {
	attendus := map[string][]struct {
		chaine, quoi, lecture string
	}{
		"ui/src/js/09-stream.js": {
			{aidrosTaskDelta, "lit le delta de tâche sous le nom d'aujourd'hui", "[DELA_T]"},
			{jeanTaskDeltaAvant, "lit le delta de tâche sous le nom d'hier", "[DELA_T_AVANT]"},
			{aidrosPostDelta, "lit le message spontané sous le nom d'aujourd'hui", "DELA_P,"},
			{jeanPostDeltaAvant, "lit le message spontané sous le nom d'hier", "DELA_P_AVANT)"},
		},
		"ui/src/js/16-tasks.js": {
			{aidrosScriptsCle, "lit la clé des scripts sous le nom d'aujourd'hui", "." + aidrosScriptsCle},
			{jeanScriptsCleAvant, "lit la clé des scripts sous le nom d'hier", "." + jeanScriptsCleAvant},
		},
	}
	for nom, c := range attendus {
		b, err := os.ReadFile(nom)
		if err != nil {
			t.Fatalf("%s : %v", nom, err)
		}
		brut := string(b)

		// Le texte du CODE seul : les commentaires retirés. Ils expliquent, ils ne
		// respectent aucun contrat.
		code := codeSeul(brut)

		for _, x := range c {
			if !strings.Contains(code, x.chaine) {
				if strings.Contains(brut, x.chaine) {
					t.Errorf("%s : %q n'apparaît plus que dans un commentaire — le JS ne %s plus, "+
						"et rien ne le dira à l'écran", nom, x.chaine, x.quoi)
					continue
				}
				t.Errorf("%s : plus aucune trace de %q — le JS ne %s plus", nom, x.chaine, x.quoi)
				continue
			}
			// Le nom est dans le code : encore faut-il qu'il y soit LU, et pas
			// seulement déclaré.
			if !strings.Contains(code, x.lecture) {
				t.Errorf("%s : %q est présent mais JAMAIS LU sous la forme %s — déclaré sans être "+
					"indexé, le contrat est rompu et l'écran ne le dira pas : le JS ne %s plus",
					nom, x.chaine, x.lecture, x.quoi)
			}
		}

		// Le nom d'hier ne sert QU'À LIRE. Une ligne qui l'ENVOIE au serveur (une
		// clé dans un corps de requête) trahirait la bascule : le serveur
		// d'aujourd'hui écrirait à côté.
		for _, l := range strings.Split(code, "\n") {
			if !strings.Contains(l, jeanTaskDeltaAvant) && !strings.Contains(l, jeanPostDeltaAvant) &&
				!strings.Contains(l, jeanScriptsCleAvant) {
				continue
			}
			if strings.Contains(l, "body:") || strings.Contains(l, "JSON.stringify") {
				t.Errorf("%s ENVOIE peut-être un nom d'hier au serveur : %s", nom, l)
			}
		}
	}
}

// codeSeul : le fichier sans ses lignes de commentaire. Une chaîne lue dans un
// commentaire n'est pas un contrat respecté — mesuré 27/11, un filet qui la
// cherchait dans tout le fichier restait VERT alors que le code ne lisait plus rien.
func codeSeul(brut string) string {
	lignes := strings.Split(brut, "\n")
	out := make([]string, 0, len(lignes))
	for _, l := range lignes {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "*") {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// TestScriptsDuModeRendusSousLesDeuxNoms : la route /api/tasks rend la clé des
// scripts SOUS LES DEUX NOMS, avec la MÊME liste des deux fois.
//
// ⚠ LA ROUTE EST JOUÉE, PAS LE SOURCE RELU. Ma première version cherchait les
// CHAÎNES « aidros_scripts » / « jean_scripts » dans web_tasks.go : rouge, alors
// que le fichier est bon — il écrit les CONSTANTES (aidrosScriptsCle:), et gofmt
// aligne même le bloc. Un filet qui cherche une VALEUR là où le code pose un NOM
// rend un rouge sans cause. Et pire : il passerait quand même si j'avais recopié
// la valeur en dur dans le test, sans que le contrat soit joué pour autant.
//
// Ce que la route prouve de plus que la lecture : que la valeur part bien DEUX
// FOIS. Un seul nom rendu = une interface d'avant, encore chargée dans un
// navigateur non vidé, qui affiche une liste de scripts vide sans la moindre
// erreur — un silence, pas une panne.
func TestScriptsDuModeRendusSousLesDeuxNoms(t *testing.T) {
	testHome(t)
	if aidrosScriptsCle == jeanScriptsCleAvant {
		t.Fatalf("les deux clés des scripts sont identiques (%q) : la tolérance ne peut rien lire", aidrosScriptsCle)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	w := httptest.NewRecorder()
	handleTasks(w, req)
	if w.Code != 200 {
		t.Fatalf("GET /api/tasks : code %d, corps %s", w.Code, w.Body.String())
	}
	var reponse map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &reponse); err != nil {
		t.Fatalf("réponse de /api/tasks illisible : %v\n%s", err, w.Body.String())
	}

	for _, cle := range []string{aidrosScriptsCle, jeanScriptsCleAvant} {
		v, ok := reponse[cle]
		if !ok {
			t.Errorf("/api/tasks ne rend PAS la clé %q : le tableau des scripts du mode reste vide "+
				"pour un poste qui la lit sous ce nom, sans une ligne d'erreur", cle)
			continue
		}
		if _, estListe := v.([]any); !estListe {
			t.Errorf("la clé %q ne rend pas une liste : %T", cle, v)
		}
	}
	// Les deux clés portent la MÊME liste : sinon le poste d'hier et celui
	// d'aujourd'hui ne verraient pas la même chose, et l'écart serait invisible.
	if neuf, ok := reponse[aidrosScriptsCle]; ok {
		if avant, ok := reponse[jeanScriptsCleAvant]; ok {
			if fmt.Sprint(neuf) != fmt.Sprint(avant) {
				t.Errorf("les deux clés ne portent pas la même liste : %v / %v", neuf, avant)
			}
		}
	}
}
