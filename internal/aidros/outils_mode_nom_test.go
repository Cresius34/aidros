package aidros

import (
	"encoding/json"
	"strings"
	"testing"
)

// Filets de la tolérance de noms, posée le 27/11 quand les outils du mode sont passés
// de jean_* à aidros_*. Ce qui est mesuré ici n'est pas l'exécution (le nom interne est
// traduit avant elle) : c'est la RELECTURE d'un fil enregistré avant la bascule, dont
// les tool_calls portent l'orthographe d'hier. Sans la table, toolCallLegacy rend le
// vieux nom, les comparaisons en aval ratent l'appel, et rien ne rougit — la fiche
// ouverte cesse simplement de compter. D'où les cas « les deux se ressemblent ».

// Le contrat du modèle : ce qu'on LUI dit d'appeler doit exister. La phrase vit dans
// machineSystemPrompt (le bloc « memory folder »), pas dans baseSystemPrompt.
func TestPromptModeNommeLesOutilsExistants(t *testing.T) {
	caps := Caps{Aidros: true, Agent: true, Mem: MemAlways}
	p := machineSystemPrompt(caps)
	if p == "" {
		t.Fatal("préambule machine vide : le filet ne mesure rien (cwd vide ? mode agent coupé ?)")
	}
	if !strings.Contains(p, "aidros_*") {
		t.Errorf("le préambule du mode ne nomme pas aidros_* : il dit au modèle d'appeler une famille qu'il ne voit plus\n%s", extrait(p, "memory folder"))
	}
	if strings.Contains(p, "jean_*") {
		t.Errorf("le préambule nomme encore jean_* : le modèle va rappeler l'orthographe d'hier\n%s", extrait(p, "memory folder"))
	}
	// Le nom d'hier reste EXÉCUTÉ (table outilsModeAvant), donc le préambule n'a
	// aucune raison de le garder : s'il le mentionne, c'est qu'un commentaire l'a
	// entraîné dans la chaîne payée à chaque tour.
	for _, out := range []string{"aidros_read", "aidros_save", "aidros_lesson"} {
		if _, ok := groupOf[out]; !ok {
			t.Errorf("%s est annoncé au modèle et n'est aucun outil connu", out)
		}
	}
	// Et le mode ordinaire doit continuer de nommer mem_* : le filet ne doit pas
	// devenir une approbation aveugle de n'importe quelle chaîne.
	if ord := machineSystemPrompt(Caps{Agent: true, Mem: MemAlways}); !strings.Contains(ord, "mem_*") || strings.Contains(ord, "aidros_*") {
		t.Errorf("le préambule ordinaire ne nomme plus mem_* seul ; il guide le modèle vers des outils qu'il n'a pas")
	}
}

// Un fil d'avant, tel qu'il est stocké : outil du domaine sous son nom d'hier.
func TestOutilsModeAvantRestentTraduits(t *testing.T) {
	// Les 13, un par un : une clé oubliée dans la table est un appel qui ressort
	// sous son vieux nom, et AUCUN test d'exécution ne le voit.
	anciens := []string{
		"jean_search", "jean_remember", "jean_forget", "jean_note", "jean_save",
		"jean_read", "jean_lesson", "jean_rule", "jean_merge", "jean_patch",
		"jean_projects", "jean_project_mem", "jean_project_file",
	}
	if len(anciens) != len(outilsModeAvant) {
		t.Errorf("la table et le filet ne portent pas le même nombre de noms : %d contre %d",
			len(anciens), len(outilsModeAvant))
	}
	for _, ancien := range anciens {
		nouveau, ok := outilsModeAvant[ancien]
		if !ok {
			t.Fatalf("%s n'est pas dans la table de tolérance", ancien)
		}
		if neuf, _, msg := expandToolCall(ancien, map[string]any{"file": "x.md"}); msg != "" || neuf != nouveau {
			t.Errorf("%s : traduit en %q (msg %q), attendu %q", ancien, neuf, msg, nouveau)
		}
		// L'UI annonce pendant la frappe : même traduction, sinon elle promet une
		// chose et l'exécute sous une autre.
		if nom := legacyToolName(ancien, ""); nom != nouveau {
			t.Errorf("legacyToolName(%s) rend %q, attendu %q", ancien, nom, nouveau)
		}
	}
	// Et le nom d'aujourd'hui passe sans être touché.
	if neuf, _, msg := expandToolCall("aidros_read", nil); msg != "" || neuf != "aidros_read" {
		t.Errorf("aidros_read traduit en %q (msg %q) : le nom d'aujourd'hui doit passer tel quel", neuf, msg)
	}
	// Un outil d'un autre domaine ne doit PAS être happé par la table.
	if neuf, _, msg := expandToolCall("mem_read", nil); msg != "" || neuf != "mem_read" {
		t.Errorf("mem_read traduit en %q (msg %q)", neuf, msg)
	}
	// Le nom d'hier ne doit plus être un outil connu : sinon la table est morte
	// (deux déclarations du même outil, l'ancienne encore annoncée).
	for _, ancien := range anciens {
		if _, ok := groupOf[ancien]; ok {
			t.Errorf("%s est encore déclaré comme outil : la tolérance ne doit pas être une double déclaration", ancien)
		}
	}
}

// Le domaine d'hier, dans un tool_call de la base : le garde-fou qui lit l'historique
// (fiches ouvertes, « répondre avant de sauver ») doit le retrouver.
func TestDomaineModeAvantRelitUnFilEnregistre(t *testing.T) {
	// Reproduit l'objet tel qu'il revient de la base : role assistant, tool_calls.
	var m Message
	if err := json.Unmarshal([]byte(`{
		"role":"assistant",
		"tool_calls":[{"id":"c1","type":"function","function":{"name":"jean","arguments":"{\"action\":\"read\",\"name\":\"media-server\"}"}}]
	}`), &m); err != nil {
		t.Fatalf("le JSON d'un fil d'avant ne se relit pas : %v", err)
	}
	if len(m.ToolCalls) != 1 {
		t.Fatalf("%d tool_calls relus", len(m.ToolCalls))
	}
	nom, args := toolCallLegacy(m.ToolCalls[0])
	if nom != "aidros_read" {
		t.Errorf("le fil d'avant rend l'outil %q, attendu aidros_read", nom)
	}
	if got := args["name"]; got != "media-server" {
		t.Errorf("l'argument name rendu : %v, attendu media-server", got)
	}
	// C'est à cela que sert la traduction : la fiche ouverte compte
	// (aidrosFichesRead, aidros_fiche_life.go:242 compare à "aidros_read").

	// Le domaine neuf, même chemin.
	var m2 Message
	if err := json.Unmarshal([]byte(`{"role":"assistant","tool_calls":[{"id":"c2","type":"function","function":{"name":"aidros","arguments":"{\"action\":\"read\",\"name\":\"media-server\"}"}}]}`), &m2); err != nil {
		t.Fatalf("le JSON d'un fil d'aujourd'hui ne se relit pas : %v", err)
	}
	if nom, _ := toolCallLegacy(m2.ToolCalls[0]); nom != "aidros_read" {
		t.Errorf("le fil d'aujourd'hui rend l'outil %q, attendu aidros_read", nom)
	}

	// Libellé de frappe pendant l'appel du domaine neuf.
	if nom := legacyToolName("aidros", "read"); nom != "aidros_read" {
		t.Errorf("legacyToolName(aidros, read) rend %q", nom)
	}
	// Une action inconnue du domaine doit rester DITE, pas avalée — et le message
	// nomme le domaine SOUS SON NOM D'AUJOURD'HUI (le message d'aide est ce que le
	// modèle lit pour se corriger : un vieux nom ici lui ferait rappeler l'orthographe
	// d'hier). Liste lue sur le groupe, pas recopiée d'un filet d'un autre domaine :
	// ma première version attendait « search, grep, read, add, edit, delete », la
	// liste de memory, et rougissait pour une attestation fausse de ma part.
	_, _, msg := expandToolCall("aidros", map[string]any{"action": "zap"})
	if !strings.Contains(msg, "aidros :") {
		t.Errorf("le message d'action inconnue ne nomme pas le domaine sous son nom d'aujourd'hui : %q", msg)
	}
	for _, attendu := range []string{"search", "remember", "forget", "note", "save", "read", "lesson", "patch", "rule", "projects", "project_mem", "project_file"} {
		if !strings.Contains(msg, attendu) {
			t.Errorf("l'action %s manque au message d'aide : %q", attendu, msg)
		}
	}
}

// Le garde-fou de répétition et la révision ne voient que le nom interne d'aujourd'hui :
// un fil d'avant doit y compter comme aujourd'hui, pas passer au travers.
func TestGardeFousReconnaissentLeFilDavant(t *testing.T) {
	for _, ancien := range []string{"jean_read", "jean_search"} {
		if !isLiveStateRead(outilsModeAvant[ancien]) {
			t.Errorf("%s : la lecture d'état vivant ne le reconnaît pas sous le nom d'aujourd'hui", ancien)
		}
		if isLiveStateRead(ancien) {
			t.Errorf("%s est marqué lecture-vivante sous son nom d'hier : la table fait le travail, pas la double entrée", ancien)
		}
	}
	if !aidrosReflectAllowed("aidros_save") {
		t.Errorf("aidros_save n'est pas un outil de révision")
	}
	if aidrosReflectAllowed("jean_save") {
		t.Errorf("jean_save est admis en révision sous son nom d'hier : la traduction doit précéder, pas la double liste")
	}
	if !isAidrosProjectTool("aidros_projects") {
		t.Errorf("aidros_projects n'est pas reconnu comme outil projet")
	}
}

// extrait : la ligne du préambule qui porte le motif, pour que l'erreur nomme sa cause.
func extrait(p, motif string) string {
	for _, ln := range strings.Split(p, "\n") {
		if strings.Contains(ln, motif) {
			if i := strings.Index(ln, motif); i > 120 {
				return "…" + ln[i-120:]
			}
			return ln
		}
	}
	return "(aucune ligne du préambule ne contient « " + motif + " »)"
}
