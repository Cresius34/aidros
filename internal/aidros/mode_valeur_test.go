package aidros

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func sourcesMode(t *testing.T) map[string]string {
	t.Helper()
	_, moi, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller : introuvable — le test ne peut plus localiser le paquet")
	}
	dossier := filepath.Dir(moi)
	out := map[string]string{}

	goFiles, err := filepath.Glob(filepath.Join(dossier, "*.go"))
	if err != nil {
		t.Fatalf("glob Go %s : %v", dossier, err)
	}
	for _, f := range goFiles {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("lecture %s : %v", f, err)
		}
		out[f] = string(b)
	}
	if n := len(out); n < 100 {
		t.Fatalf("%d fichier(s) Go hors tests sous %s, attendu au moins 100 — le balayage est cassé, pas le code", n, dossier)
	}

	jsDir := filepath.Join(dossier, "ui", "src")
	jsFiles, err := filepath.Glob(filepath.Join(jsDir, "js", "*.js"))
	if err != nil {
		t.Fatalf("glob JS %s : %v", jsDir, err)
	}
	if n := len(jsFiles); n < 20 {
		t.Fatalf("%d fichier(s) JS sous %s, attendu au moins 20 — l'interface a-t-elle déménagé ?", n, jsDir)
	}
	html := filepath.Join(jsDir, "index.tmpl.html")
	b, err := os.ReadFile(html)
	if err != nil {
		t.Fatalf("lecture %s : %v", html, err)
	}
	out[html] = string(b)
	for _, f := range jsFiles {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("lecture %s : %v", f, err)
		}
		out[f] = string(b)
	}
	return out
}

var valeursDuModeSontDesLitteraux = []*regexp.Regexp{
	regexp.MustCompile(`[\x22]jean[\x22]`),
	regexp.MustCompile(`[\x27]jean[\x27]`),
}

var exceptionsDuResidu = []struct {
	motif, pourquoi string
}{
	{`jeanConvIDAvant`, "la paire de l'identifiant de conversation : le nom d'hier y est la DONNÉE D'ENTRÉE de convIDDuJour, la moitié lecture de la tolérance. C'est aussi la CLÉ bbolt de l'archive, déplacée au lancement par migreCleConversationMarque. Sans cette ligne, plus rien à traduire."},
	{`jeanModeValAvant`, "la paire de la valeur elle-même : le nom d'hier est la DONNÉE D'ENTRÉE de la tolérance. Sans cette ligne, modeDuJour n'a plus rien à traduire."},
	{`MODE_VAL_AVANT='jean'`, "idem côté JavaScript : la constante qui porte le nom d'hier pour que le stockage local d'avant soit traduit."},
	{`"jean": "aidros"`, "tools_grouped.go : « jean » y est un NOM D'OUTIL, dans un autre espace de noms que les modes, et sa migration vers « aidros » est déjà écrite. Ce n'est pas un mode."},
	{`"jean": true`, "aidros_consolidate_v2.go (aidrosSleepNameStop) : un NOM DE DOSSIER de mémoire du mode, dans une table où « aidros » est déjà admis à côté. Pas un mode non plus."},
}

const compteDesExceptions = 5

func sourcesJavaScript(t *testing.T) map[string]string {
	t.Helper()
	_, moi, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller : introuvable")
	}
	jsDir := filepath.Join(filepath.Dir(moi), "ui", "src")
	jsFiles, err := filepath.Glob(filepath.Join(jsDir, "js", "*.js"))
	if err != nil {
		t.Fatalf("glob JS %s : %v", jsDir, err)
	}
	if n := len(jsFiles); n < 20 {
		t.Fatalf("%d fichier(s) JS sous %s, attendu au moins 20 — l'interface a-t-elle déménagé ?", n, jsDir)
	}
	out := map[string]string{}
	for _, f := range append(jsFiles, filepath.Join(jsDir, "index.tmpl.html")) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("lecture %s : %v", f, err)
		}
		out[f] = string(b)
	}
	return out
}

// formesDeLectureDuMode : les trois sites où le JavaScript doit traduire la
// valeur, figés par la FONCTION qui les contient, pas par un compte
// d'occurrences. Une forme cherchée dans tout le fichier est satisfaite par
// n'importe lequel des trois sites : casser pickMode laisse setModeFromConv
// intact, la forme reste trouvée, et le banc rend VERT. D'où l'ancre sur
// l'en-tête de la fonction, avec l'appel cherché dans son corps.
var formesDeLectureDuMode = []struct{ site, reg, defaut string }{
	{
		"le stockage local",
		`MODE\s*=\s*modeDuJour\(\s*localStorage\.getItem\('aidros-chat-mode'\)`,
		"le mode sauvegardé de l'humain repart à Projet au premier rechargement, sans une erreur",
	},
	{
		"pickMode",
		`function pickMode\([^)]*\)\s*\{[\s\S]{0,300}?modeDuJour\(`,
		"un HTML d'avant appelle pickMode('jean'), MODE_KEYS[m] est undefined : le bouton du mode ne fait plus rien, sans une erreur",
	},
	{
		"setModeFromConv",
		`function setModeFromConv\([^)]*\)\s*\{[\s\S]{0,200}?modeDuJour\(`,
		"le mode vient du serveur (un autre poste, un serveur d'avant) : le sélecteur ne s'aligne jamais sur le fil affiché",
	},
}

func TestValeurDuModePasDeResidu(t *testing.T) {
	fichiers := sourcesMode(t)

	if n := len(exceptionsDuResidu); n != compteDesExceptions {
		t.Fatalf("liste d'exceptions : %d, figée à %d — une exception ajoutée ou retirée doit être justifiée dans le même commit", n, compteDesExceptions)
	}

	var sites []string
	for nom, brut := range fichiers {
		for _, ligne := range strings.Split(sansCommentaires(brut), "\n") {
			ligne = strings.TrimSuffix(ligne, "\r")
			touche := false
			for _, r := range valeursDuModeSontDesLitteraux {
				if r.MatchString(ligne) {
					touche = true
					break
				}
			}
			if !touche {
				continue
			}
			dispensee := false
			for _, e := range exceptionsDuResidu {
				if strings.Contains(ligne, e.motif) {
					dispensee = true
					break
				}
			}
			if dispensee {
				continue
			}
			sites = append(sites, filepath.Base(nom)+": "+strings.TrimSpace(ligne))
		}
	}
	if len(sites) > 0 {
		t.Fatalf("la valeur du mode porte encore le nom d'hier en %d endroit(s) :\n  %s",
			len(sites), strings.Join(sites, "\n  "))
	}
}

func TestChaqueExceptionMordEncore(t *testing.T) {
	fichiers := sourcesMode(t)
	tout := strings.Builder{}
	for _, brut := range fichiers {
		tout.WriteString(brut)
		tout.WriteString("\n")
	}
	src := tout.String()

	for _, e := range exceptionsDuResidu {
		if !strings.Contains(src, e.motif) {
			t.Errorf("exception %q ne mord plus dans le dépôt : elle dispense quelque chose qui n'existe plus — la retirer (et le compte avec), ou retrouver où le nom d'hier est revenu. Raison invoquée : %s",
				e.motif, e.pourquoi)
		}
	}
}

func TestModeDuJourTraduit(t *testing.T) {
	cas := []struct{ entree, attendu string }{
		{jeanModeValAvant, aidrosModeVal},
		{aidrosModeVal, aidrosModeVal},
		{"project", "project"},
		{"fast", "fast"},
		{"base", "base"},
		{"", ""},
		{"Jean", "Jean"},
		{"jeanne", "jeanne"},
		{"_jean", "_jean"},
	}
	for _, c := range cas {
		if got := modeDuJour(c.entree); got != c.attendu {
			t.Errorf("modeDuJour(%q) = %q, attendu %q", c.entree, got, c.attendu)
		}
	}
	if modeDuJour(jeanModeValAvant) != aidrosModeVal {
		t.Fatal("la traduction ne mène pas au neuf")
	}
	if strings.HasPrefix(aidrosModeVal, jeanModeValAvant) {
		t.Fatalf("le nom du mode %q commence par l'ancien %q", aidrosModeVal, jeanModeValAvant)
	}
}

func TestArchiveDavantTraduitALaLecture(t *testing.T) {
	testHome(t)
	ensureDefaultProject()

	a := &convArchive{
		ID: "avant1", Project: defaultProjectSlug, Title: "une session d'avant",
		Mode: jeanModeValAvant, Messages: []Message{{Role: "user", Content: "bonjour"}},
	}
	if err := putStoreJSON(bkChatHist, "avant1", a); err != nil {
		t.Fatal(err)
	}
	if !getStoreJSONTesteMode(t, "avant1", jeanModeValAvant) {
		t.Fatal("l'archive posée ne porte pas le nom d'hier en base : le test ne mesure rien")
	}

	lue, ok := loadArchive("avant1")
	if !ok {
		t.Fatal("l'archive d'avant est introuvable")
	}
	if lue.Mode != aidrosModeVal {
		t.Fatalf("archive d'avant : mode %q, attendu %q — la porte de loadArchive ne joue pas", lue.Mode, aidrosModeVal)
	}

	m := &convArchiveMeta{
		ID: "avant2", Project: defaultProjectSlug, Title: "une méta d'avant",
		Mode: jeanModeValAvant,
	}
	if err := putStoreJSON(bkChatMeta, "avant2", m); err != nil {
		t.Fatal(err)
	}
	trouve := false
	for _, mm := range listAllArchives() {
		if mm.ID != "avant2" {
			continue
		}
		trouve = true
		if mm.Mode != aidrosModeVal {
			t.Fatalf("méta d'index d'avant : mode %q, attendu %q", mm.Mode, aidrosModeVal)
		}
	}
	if !trouve {
		t.Fatal("la méta d'avant n'apparaît pas dans la liste : le test ne mesure rien")
	}
}

func getStoreJSONTesteMode(t *testing.T, id string, attendu string) bool {
	t.Helper()
	var brut struct {
		ID   string `json:"id"`
		Mode string `json:"mode"`
	}
	if !getStoreJSON(bkChatHist, id, &brut) {
		t.Fatalf("archive %q relue : absente", id)
	}
	if brut.ID != id {
		t.Fatalf("archive %q relue : id %q", id, brut.ID)
	}
	return brut.Mode == attendu
}

func TestCleEtatDavantTraduite(t *testing.T) {
	testHome(t)
	ensureDefaultProject()

	conv.mu.Lock()
	conv.ID, conv.Mode, conv.Messages, conv.Generating = aidrosConvID, "", nil, false
	conv.mu.Unlock()

	if err := putStr(bkState, lastChatModeKey, jeanModeValAvant); err != nil {
		t.Fatal(err)
	}
	m, ok := prewarmTarget()
	if !ok || m != aidrosModeVal {
		t.Fatalf("clé d'état d'avant : mode %q, ok=%v — attendu %q. La clé last_chat_mode n'est pas traduite (modeDuJour, llm_prewarm.go).",
			m, ok, aidrosModeVal)
	}

	if brut := getStr(bkState, lastChatModeKey); brut != jeanModeValAvant {
		t.Fatalf("la clé d'état porte %q, pas le nom d'hier : le test ne joue plus la donnée d'avant", brut)
	}

	resetConvEmpty("")
	if m, ok := prewarmTarget(); ok {
		t.Fatalf("conversation ordinaire pré-chauffée avec la clé d'avant (%q)", m)
	}
}

func TestRequestedModeAdmetLeNomDhier(t *testing.T) {
	cas := []struct {
		nom     string
		mode    string
		attendu string
	}{
		{"le neuf", aidrosModeVal, aidrosModeVal},
		{"l'ancien", jeanModeValAvant, aidrosModeVal},
		{"projet", "project", "project"},
		{"rapide", "fast", "fast"},
		{"nu", "base", "base"},
		{"inconnu", "jeannette", "project"},
		{"vide", "", "project"},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			b := chatReq{Mode: c.mode}
			if got := requestedMode(b); got != c.attendu {
				t.Fatalf("mode demandé %q → %q, attendu %q", c.mode, got, c.attendu)
			}
		})
	}

	b := chatReq{Mode: jeanModeValAvant}
	mode := requestedMode(b)
	applyChatMode(&b, mode)
	caps := capsFromBody(b)
	if !caps.Aidros || caps.Mem != MemOff {
		t.Fatalf("le nom d'hier du mode rend caps.Aidros=%v mem=%v, attendu les capacités du mode",
			caps.Aidros, caps.Mem)
	}
}

func TestJavaScriptDuModeTientLaTolerance(t *testing.T) {
	js := sourcesJavaScript(t)

	tout := strings.Builder{}
	for _, brut := range js {
		tout.WriteString(brut)
		tout.WriteString("\n")
	}
	src := tout.String()

	if n := strings.Count(src, `'aidros-chat-mode'`); n < 2 {
		t.Fatalf("la clé du stockage local 'aidros-chat-mode' : %d occurrence(s), attendu au moins 2 (elle se lit et s'écrit) — renommée par erreur ?", n)
	}

	if !regexp.MustCompile(`MODE_KEYS\s*=\s*\{[^}]*MODE_VAL`).MatchString(src) {
		t.Fatal("la table des modes ne s'appuie plus sur MODE_VAL : le nom du mode y est revenu en littéral")
	}
	if !regexp.MustCompile(`modeDuJour\s*=\s*\(m\)\s*=>`).MatchString(src) {
		t.Fatal("l'aide modeDuJour est absente du JavaScript : la moitié navigateur de la tolérance n'existe plus")
	}

	for _, f := range formesDeLectureDuMode {
		if !regexp.MustCompile(f.reg).MatchString(src) {
			t.Errorf("la tolérance n'est plus jouée au site %s (forme %q) — le défaut : %s", f.site, f.reg, f.defaut)
		}
	}

	if n := len(regexp.MustCompile(`data-mode="jean"`).FindAllString(src, -1)); n > 0 {
		t.Fatalf("le HTML porte encore data-mode=\"jean\" (%d fois) : la valeur du bouton n'a pas suivi", n)
	}
	if !strings.Contains(src, `data-mode="aidros"`) {
		t.Fatal("le bouton du mode ne porte pas data-mode=\"aidros\"")
	}
}

func TestPaireValeurDuModeFigee(t *testing.T) {
	if aidrosModeVal != "aidros" || jeanModeValAvant != "jean" {
		t.Fatalf("valeur du mode : %q / %q", aidrosModeVal, jeanModeValAvant)
	}
	for _, autre := range []string{"project", "fast", "base"} {
		if aidrosModeVal == autre {
			t.Fatalf("la valeur du mode du mode (%q) écrase le mode %q", aidrosModeVal, autre)
		}
	}
	if modeDuJour(jeanModeValAvant) != aidrosModeVal {
		t.Fatal("modeDuJour ne traduit pas la paire figée")
	}
}
