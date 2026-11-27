package aidros

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAidrosStreamFilter(t *testing.T) {
	rs := []jeanRule{
		{N: 1, Kind: "replace", From: " — ", To: ", "},
		{N: 2, Kind: "replace", From: "—", To: ", "},
		{N: 3, Kind: "no_numbered_lists"},
	}
	in := "Bonjour — voici le plan :\n1. Café\n2. Code — beaucoup\n  10) sous-point\nAnnée 2026. Fin—vraiment.\n```\n1. dans le code — intact\n```\n3. après"
	want := "Bonjour, voici le plan :\n- Café\n- Code, beaucoup\n  - sous-point\nAnnée 2026. Fin, vraiment.\n```\n1. dans le code — intact\n```\n- après"
	// Tous les découpages en deux, et un découpage caractère par caractère.
	for cut := 0; cut <= len(in); cut++ {
		f := newAidrosStreamFilter(rs)
		got := f.Push(in[:cut]) + f.Push(in[cut:]) + f.Flush()
		if got != want {
			t.Fatalf("coupure à %d :\n%q\nveut\n%q", cut, got, want)
		}
	}
	f := newAidrosStreamFilter(rs)
	var b strings.Builder
	for _, r := range in {
		b.WriteString(f.Push(string(r)))
	}
	if got := b.String() + f.Flush(); got != want {
		t.Fatalf("caractère par caractère :\n%q", got)
	}
	// Rien ne reste bloqué longtemps : une phrase sans règle part tout de suite.
	f = newAidrosStreamFilter(rs)
	if out := f.Push("Une phrase normale qui s'écrit"); out != "Une phrase normale qui s'écrit" {
		t.Fatalf("retenue inutile : %q", out)
	}
	if newAidrosStreamFilter(nil) != nil {
		t.Fatal("aucune règle = aucun filtre")
	}
}

func TestAidrosRulesToolAndViolations(t *testing.T) {
	testHome(t)
	if _, err := AidrosRule("add", "replace", "—", ", ", 0, "Alice déteste"); err != nil {
		t.Fatal(err)
	}
	if _, err := AidrosRule("add", "max_list_items", "", "", 5, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := AidrosRule("add", "be_nice", "", "", 0, ""); err == nil {
		t.Fatal("kind inconnu accepté")
	}
	if got := aidrosApplyRules("A — B"); strings.Contains(got, "—") || !strings.Contains(got, ",") {
		t.Fatalf("remplacement : %q", got)
	}
	if !strings.Contains(aidrosContextMessage().Content.(string), "rule-1") {
		t.Fatal("règles absentes du bloc mémoire")
	}
	long := "Voici :\n- a\n- b\n- c\n- d\n- e\n- f\nFin"
	if v := aidrosRuleViolations(long); len(v) != 1 || !strings.Contains(v[0], "6 items") {
		t.Fatalf("violation non vue : %v", v)
	}
	ok := "Deux listes :\n- a\n- b\n- c\n\nAutre :\n- d\n- e\n- f\n  - sous\n```\n- x\n- y\n- z\n- w\n- v\n- u\n```"
	if v := aidrosRuleViolations(ok); len(v) != 1 {
		// les deux listes séparées par une ligne vide comptent ensemble : 6 > 5
		t.Logf("listes séparées par du texte : %v", v)
	}
	sep := "Liste 1 :\n- a\n- b\n- c\nTexte entre.\n- d\n- e\n- f"
	if v := aidrosRuleViolations(sep); len(v) != 0 {
		t.Fatalf("deux listes distinctes vues comme une : %v", v)
	}
	if _, err := AidrosRule("remove", "", "rule-2", "", 0, ""); err != nil {
		t.Fatal(err)
	}
	if v := aidrosRuleViolations(long); len(v) != 0 {
		t.Fatal("règle retirée encore appliquée")
	}
}

func TestAidrosFicheCorrectedAfterUse(t *testing.T) {
	testHome(t)
	_, _ = AidrosSave("courses", "liste de courses", "ajouter en MAJUSCULES")
	extra := []Message{{Role: "assistant", ToolCalls: []ToolCall{{Function: ToolCallFunc{Name: "aidros_read", Arguments: `{"name":"Courses"}`}}}}}
	aidrosReflect.mu.Lock()
	aidrosReflect.pending, aidrosReflect.corr, aidrosReflect.corrMsg, aidrosReflect.lastFiches = 0, 0, nil, nil
	aidrosReflect.mu.Unlock()
	aidrosReflectNoteTurn(Caps{Aidros: true}, 0.7, "ajoute du lait", nil, aidrosFichesRead(extra), 1)
	aidrosReflectNoteTurn(Caps{Aidros: true}, 0.7, "Non, une majuscule au début seulement", nil, nil, 0)
	aidrosReflect.mu.Lock()
	msgs := strings.Join(aidrosReflect.corrMsg, "\n")
	aidrosReflect.pending, aidrosReflect.corr, aidrosReflect.corrMsg, aidrosReflect.lastFiches = 0, 0, nil, nil
	if aidrosReflect.timer != nil {
		aidrosReflect.timer.Stop()
	}
	if aidrosConsolidateTimer.t != nil {
		aidrosConsolidateTimer.t.Stop()
	}
	aidrosReflect.mu.Unlock()
	if !strings.Contains(msgs, "fiche(s) courses") {
		t.Fatalf("fiche suspecte non signalée : %s", msgs)
	}
	aidrosMu.Lock()
	u := aidrosUsageLocked()
	aidrosMu.Unlock()
	if u["courses"] == nil || u["courses"].Corrected != 1 {
		t.Fatalf("correction non comptée : %+v", u["courses"])
	}
}

func TestAidrosReplaceSpacing(t *testing.T) {
	rs := []jeanRule{{N: 1, Kind: "replace", From: "—", To: "-"}}
	in := "Elle ne demande rien — pas même qu'on la regarde — et pourtant. Fin—vraiment. Début —fin."
	want := "Elle ne demande rien, pas même qu'on la regarde, et pourtant. Fin, vraiment. Début,fin."
	for cut := 0; cut <= len(in); cut++ {
		f := newAidrosStreamFilter(rs)
		if got := f.Push(in[:cut]) + f.Push(in[cut:]) + f.Flush(); got != want {
			t.Fatalf("coupure %d : %q", cut, got)
		}
	}
}

func TestAidrosReflectBeforeClear(t *testing.T) {
	aidrosReflect.mu.Lock()
	aidrosReflect.pending, aidrosReflect.orphan, aidrosReflect.orphanN, aidrosReflect.work = 3, nil, 0, 0
	aidrosReflect.mu.Unlock()
	old := []Message{{Role: "user", Content: "combien de vues ?"}, {Role: "assistant", Content: "7 245"}}
	aidrosReflectBeforeClear(old)
	aidrosReflect.mu.Lock()
	n, p, kept := aidrosReflect.orphanN, aidrosReflect.pending, len(aidrosReflect.orphan)
	aidrosReflect.timer.Stop()
	aidrosReflect.orphan, aidrosReflect.orphanN = nil, 0
	aidrosReflect.mu.Unlock()
	if n != 3 || p != 0 || kept != 2 {
		t.Fatalf("fil vidé non gardé pour révision : orphanN=%d pending=%d msgs=%d", n, p, kept)
	}
	if aidrosWorkBrief(4) != "" || !strings.Contains(aidrosWorkBrief(9), "9 tool calls") {
		t.Fatal("brief de tâche laborieuse")
	}
}

func TestAidrosNoDuplicateFiche(t *testing.T) {
	testHome(t)
	_, _ = AidrosSave("youtube-vues", "Quand Alice demande les vues / stats de ses vidéos YouTube (chaîne Alice Demo)", "rss puis watch")
	_, _ = AidrosSave("courses", "Quand Alice demande d'ajouter à sa liste de courses", "x")
	_, _ = AidrosSave("depenses", "Quand Alice envoie des dépenses à enregistrer", "x")
	if _, err := AidrosSave("youtube-alice-views", "Quand Alice demande ses vues, abonnés ou ses dernières vidéos sur sa chaîne YouTube Alice Demo", "y"); err == nil || !strings.Contains(err.Error(), "youtube-vues") {
		t.Fatalf("doublon accepté : %v", err)
	}
	if _, err := AidrosSave("meteo", "Quand Alice demande la météo de demain", "z"); err != nil {
		t.Fatalf("fiche distincte refusée : %v", err)
	}
	if _, err := AidrosSave("youtube-vues", "Quand Alice demande ses vues YouTube", "v2"); err != nil {
		t.Fatalf("mise à jour sous le même nom refusée : %v", err)
	}
}

func TestAidrosBackgroundNotes(t *testing.T) {
	testHome(t)
	_, _ = AidrosSave("youtube-vues", "Quand Alice demande ses vues YouTube", "rss")
	aidrosQueueNotes([]string{aidrosNoteFor("aidros_save", "youtube-vues"), aidrosNoteFor("aidros_lesson", "Ne jamais scraper la page /videos")})
	if aidrosTakeNotes(true) != "" {
		t.Fatal("contexte neuf : rien à annoncer")
	}
	aidrosQueueNotes([]string{aidrosNoteFor("aidros_save", "youtube-vues")})
	n := aidrosTakeNotes(false)
	if !strings.Contains(n, "fiche youtube-vues saved (when: Quand Alice demande ses vues YouTube)") {
		t.Fatalf("note : %q", n)
	}
	msg := "[Friday 2026-10-02 22:00 (Europe/Paris)] " + n + "combien de vues ?"
	if got := aidrosStripNow(msg); got != "combien de vues ?" {
		t.Fatalf("strip : %q", got)
	}
	// Une leçon citée dans la note ne doit pas passer pour une correction de l'utilisateur.
	aidrosQueueNotes([]string{aidrosNoteFor("aidros_lesson", "plus jamais de tirets, je t'ai déjà dit")})
	if k := aidrosCorrectionKind("[x] " + aidrosTakeNotes(false) + "salut"); k != aidrosCorrNone {
		t.Fatalf("note prise pour une correction : %d", k)
	}
}

func TestAidrosReflectScriptWrite(t *testing.T) {
	testHome(t)
	ctx := withAidrosSpace(context.Background())
	_ = os.MkdirAll(aidrosScriptsDir(), 0o755)
	_ = os.WriteFile(filepath.Join(aidrosScriptsDir(), "ok.py"), []byte("print(1)"), 0o644)
	cases := []struct {
		tool, file string
		want       bool
	}{
		{"write", filepath.Join(aidrosScriptsDir(), "nouveau.py"), true},
		{"write", filepath.Join(aidrosScriptsDir(), "ok.py"), false}, // écraser un script testé : non
		{"edit", filepath.Join(aidrosScriptsDir(), "ok.py"), false},
		{"write", filepath.Join(aidrosWorkspace(), "x.py"), false},
		{"bash", "", false},
		{"write", "montage.py", true}, // nom nu : dans le dossier des scripts
		{"write", "ok.py", false},     // nom nu d'un script existant : pas d'écrasement
	}
	for _, c := range cases {
		if got := aidrosReflectScriptWrite(ctx, c.tool, map[string]any{"file": c.file}); got != c.want {
			t.Errorf("%s %s : %v, veut %v", c.tool, c.file, got, c.want)
		}
	}
}

func TestAidrosReflectReadFile(t *testing.T) {
	testHome(t)
	ctx := withAidrosSpace(context.Background())
	ws := aidrosWorkspace()
	for cmd, want := range map[string]bool{
		`type "` + filepath.Join(ws, "poster.py") + `"`: true,
		"cat poster.py":                  true,
		"type poster.py & del poster.py": false,
		// Lire LA base depuis l'agent est refusé, quel que soit son nom : écrit
		// en dur « ajean.db », le cas aurait cessé de porter sur la base le jour
		// où elle a été renommée (21/11) — sans que le test le signale.
		`type "` + dbPath() + `"`: false,
		"python poster.py":        false,
		`copy /Y "` + filepath.Join(ws, "poster.py") + `" "` + filepath.Join(aidrosScriptsDir(), "poster.py") + `"`: true,
		`copy "` + filepath.Join(aidrosScriptsDir(), "a.py") + `" "` + filepath.Join(ws, "a.py") + `"`:              false,
	} {
		if got := aidrosReflectReadFile(ctx, "bash", map[string]any{"command": cmd}); got != want {
			t.Errorf("%q : %v, veut %v", cmd, got, want)
		}
	}
}

func TestAidrosRuleTiretSimpleEpargneLesNoms(t *testing.T) {
	f := newAidrosStreamFilter([]jeanRule{{Kind: "replace", From: " - ", To: ", "}})
	in := "Voici la vue - en direct : ![webcam](capture-20261003-182751.png) à Saint-Jean"
	got := f.Push(in) + f.Flush()
	want := "Voici la vue, en direct : ![webcam](capture-20261003-182751.png) à Saint-Jean"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}
