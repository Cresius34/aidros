package aidros

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	aidrosDirName          = "_aidros"
	jeanDirNomAvant        = "_jean"
	aidrosProfileFile      = "profile.md"
	aidrosRecallsFile      = "recalls.md"
	aidrosProfileMaxChars  = 4000
	aidrosValueMaxChars    = 300
	aidrosNoteMaxChars     = 2000
	aidrosAutoExcerpt      = 400
	aidrosPromoteRecalls   = 3
	jeanPromoteDays        = 2
	aidrosContextPrefix    = "Aidros memory"
	jeanContextPrefixAvant = "Jean memory"
)

var (
	aidrosMu     sync.Mutex
	aidrosKeyRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,47}$`)
	aidrosLineRe = regexp.MustCompile(`^- ([a-z0-9][a-z0-9._-]{0,47}): (.*)$`)
	aidrosHeadRe = regexp.MustCompile(`^## (\d{4}-\d{2}-\d{2} \d{2}:\d{2}(?: [+-]\d{4})?) · ([a-z0-9]+)(?: · (\w+))?$`)
)

func aidrosDir() string {
	nouveau := filepath.Join(projectsRoot(), aidrosDirName)
	if !isDir(nouveau) {
		if ancien := filepath.Join(projectsRoot(), jeanDirNomAvant); isDir(ancien) {
			return ancien
		}
	}
	return nouveau
}

func estDossierMode(slug string) bool {
	return slug == aidrosDirName || slug == jeanDirNomAvant
}

func aidrosRead(name string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(aidrosDir(), name))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	b, err := decodeMemContent(raw)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func aidrosWrite(name, content string) error {
	out, err := encodeMemContent([]byte(content))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(aidrosDir(), 0o755); err != nil {
		return err
	}
	if name == aidrosProfileFile || name == aidrosLessonsFile || strings.HasPrefix(name, aidrosFichePrefix) {
		aidrosMemDirty.Store(true)
	}
	return memWriteFileVerified(filepath.Join(aidrosDir(), name), out, 0o600)
}

type aidrosFact struct{ Key, Value string }

func parseAidrosProfile(s string) []aidrosFact {
	var out []aidrosFact
	for _, l := range strings.Split(s, "\n") {
		if m := aidrosLineRe.FindStringSubmatch(strings.TrimRight(l, "\r")); m != nil {
			out = append(out, aidrosFact{m[1], m[2]})
		}
	}
	return out
}

func renderAidrosProfile(facts []aidrosFact) string {
	var b strings.Builder
	b.WriteString("# Profil " + nomDeLAssistant + "\n\n")
	for _, f := range facts {
		b.WriteString("- " + f.Key + ": " + f.Value + "\n")
	}
	return b.String()
}

func aidrosProfile() ([]aidrosFact, error) {
	s, err := aidrosRead(aidrosProfileFile)
	if err != nil {
		return nil, err
	}
	return parseAidrosProfile(s), nil
}

func normAidrosKey(k string) string {
	k = foldSearch(k)
	k = strings.NewReplacer(" ", ".", "/", ".", ":", ".").Replace(k)
	return strings.Trim(k, ".-_")
}

func AidrosRemember(key, value string) (string, error) {
	key = normAidrosKey(key)
	if !aidrosKeyRe.MatchString(key) {
		return "", fmt.Errorf("clé invalide : courte, en minuscules, ex. « famille.mere.anniversaire »")
	}
	value = strings.Join(strings.Fields(value), " ")
	if value == "" {
		return "", fmt.Errorf("valeur vide (pour retirer une ligne : aidros_forget)")
	}
	if aidrosLooksSecret(value) {
		return "", fmt.Errorf("refusé : le profil est relu à chaque message, aucun mot de passe, clé ni jeton dedans. Mets l'identifiant dans la fiche du service (aidros_save / aidros_patch) et, ici, seulement un renvoi (ex. « identifiants dans la fiche media-server »)")
	}
	if len([]rune(value)) > aidrosValueMaxChars {
		return "", fmt.Errorf("valeur trop longue (%d car. max) : garde l'essentiel, le détail va dans aidros_note", aidrosValueMaxChars)
	}
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	facts, err := aidrosProfile()
	if err != nil {
		return "", err
	}
	replaced := ""
	found := false
	for i := range facts {
		if facts[i].Key == key {
			replaced, facts[i].Value, found = facts[i].Value, value, true
			break
		}
	}
	if !found {
		facts = append(facts, aidrosFact{key, value})
	}
	if out := renderAidrosProfile(facts); len(out) > aidrosProfileMaxChars {
		keys := make([]string, 0, len(facts))
		for _, f := range facts {
			keys = append(keys, f.Key)
		}
		return "", fmt.Errorf("profil plein (%d car. max). Fusionne ou raccourcis une ligne existante, ou aidros_forget une ligne moins utile (elle reste dans le journal). Clés : %s",
			aidrosProfileMaxChars, strings.Join(keys, ", "))
	}
	if err := aidrosWrite(aidrosProfileFile, renderAidrosProfile(facts)); err != nil {
		return "", err
	}
	if found && replaced != value {
		_ = aidrosAppendLocked("profil", fmt.Sprintf("Profil « %s » remplacé. Avant : %s. Maintenant : %s", key, replaced, value))
		return fmt.Sprintf("[ok] « %s » mis à jour (ancienne valeur archivée dans le journal)", key), nil
	}
	return fmt.Sprintf("[ok] « %s » retenu", key), nil
}

func aidrosForgetFact(key string) (string, error) {
	key = normAidrosKey(key)
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	facts, err := aidrosProfile()
	if err != nil {
		return "", err
	}
	for i, f := range facts {
		if f.Key != key {
			continue
		}
		facts = append(facts[:i], facts[i+1:]...)
		if err := aidrosWrite(aidrosProfileFile, renderAidrosProfile(facts)); err != nil {
			return "", err
		}
		_ = aidrosAppendLocked("profil", fmt.Sprintf("Retiré du profil « %s » : %s", f.Key, f.Value))
		return fmt.Sprintf("[ok] « %s » retiré du profil (toujours retrouvable par aidros_search)", key), nil
	}
	return "", errAidrosNoFact
}

var errAidrosNoFact = errors.New("clé absente du profil")

func AidrosForget(key string) (string, error) {
	if out, isLesson, err := aidrosForgetLesson(key); isLesson {
		return out, err
	}
	out, err := aidrosForgetFact(key)
	if !errors.Is(err, errAidrosNoFact) {
		return out, err
	}
	if aidrosArchiveFiche(key) == nil {
		return fmt.Sprintf("[ok] fiche « %s » archivée : hors de ta liste, aidros_search la retrouve et la relire la ramène", normFicheName(key)), nil
	}
	return "", fmt.Errorf("« %s » n'est ni une clé du profil ni une fiche", key)
}

func aidrosContextMessage() Message {
	facts, err := aidrosProfile()
	var b strings.Builder
	b.WriteString(aidrosContextPrefix + " — what you know about the user for sure (profile, kept short; edit with aidros_remember / aidros_forget). Everything else is in your journal: aidros_search.\n")
	b.WriteString("Each user message starts with the current date and time [in brackets]: rely on it, never on an older one. Task schedules use that same time zone.\n\n")
	switch {
	case err != nil:
		b.WriteString("(profile unavailable: " + err.Error() + ")")
	case len(facts) == 0:
		b.WriteString("(empty profile: learn about the user and save the lasting facts)")
	default:
		for _, f := range facts {
			b.WriteString("- " + f.Key + ": " + f.Value + "\n")
		}
	}
	if err == nil {
		b.WriteString(aidrosLessonsBlock())
		b.WriteString(aidrosRulesBlock())
		b.WriteString(aidrosFicheIndex())
	}
	return Message{Role: "system", Content: strings.TrimRight(b.String(), "\n")}
}

func porteLeBlocMemoire(s string) bool {
	return strings.HasPrefix(s, aidrosContextPrefix) || strings.HasPrefix(s, jeanContextPrefixAvant)
}

func hasAidrosContext(msgs []Message) bool {
	for _, m := range msgs {
		if s, ok := m.Content.(string); ok && m.Role == "system" && porteLeBlocMemoire(s) {
			return true
		}
	}
	return false
}

func ensureAidrosContextFront(msgs []Message) []Message {
	if hasAidrosContext(msgs) {
		return msgs
	}
	return append([]Message{aidrosContextMessage()}, msgs...)
}

type aidrosEntry struct {
	ID   string
	When time.Time
	Kind string
	Text string
}

func aidrosJournalFile(t time.Time) string { return "journal-" + t.Format("2006-01") + ".md" }

func AidrosNote(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("note vide")
	}
	if n := len([]rune(text)); n > aidrosNoteMaxChars {
		return "", fmt.Errorf("note trop longue (%d car., max %d) : une procédure ou un long texte à garder va dans une fiche (aidros_save)", n, aidrosNoteMaxChars)
	}
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	if err := aidrosAppendLocked("note", text); err != nil {
		return "", err
	}
	return "[ok] noté dans le journal", nil
}

func aidrosLogExchange(user, answer string) {
	user = aidrosCleanUserText(user)
	user, answer = clipRunes(strings.TrimSpace(user), aidrosAutoExcerpt), clipRunes(strings.TrimSpace(answer), aidrosAutoExcerpt)
	if user == "" {
		return
	}
	text := "Utilisateur : " + user
	if answer != "" {
		text += "\n" + nomDeLAssistant + " : " + answer
	}
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	if err := aidrosAppendLocked("echange", text); err != nil {
		fmt.Fprintf(os.Stderr, "[aidros] journal non écrit : %v\n", err)
	}
}

func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func aidrosAppendLocked(kind, text string) error {
	now := time.Now()
	name := aidrosJournalFile(now)
	cur, err := aidrosRead(name)
	if err != nil {
		return err
	}
	if cur == "" {
		cur = "# Journal " + now.Format("2006-01") + "\n"
	}
	id := fmt.Sprintf("%x", now.UnixNano()/1e6)
	cur += "\n## " + now.In(loc(defaultTaskTZ())).Format("2006-01-02 15:04 -0700") + " · " + id + " · " + kind + "\n" + text + "\n"
	if err := aidrosWrite(name, cur); err != nil {
		return err
	}
	aidrosEmbedKick()
	return nil
}

func parseAidrosJournal(s string) []aidrosEntry {
	var out []aidrosEntry
	var cur *aidrosEntry
	var body []string
	flush := func() {
		if cur != nil {
			cur.Text = strings.TrimSpace(strings.Join(body, "\n"))
			out = append(out, *cur)
		}
	}
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimRight(l, "\r")
		if m := aidrosHeadRe.FindStringSubmatch(l); m != nil {
			flush()
			t, err := time.Parse("2006-01-02 15:04 -0700", m[1])
			if err != nil {
				t, _ = time.ParseInLocation("2006-01-02 15:04", m[1], time.Local)
			}
			cur, body = &aidrosEntry{ID: m[2], When: t, Kind: m[3]}, nil
			continue
		}
		if cur != nil {
			body = append(body, l)
		}
	}
	flush()
	return out
}

func aidrosJournalAll() []aidrosEntry {
	ents, _ := os.ReadDir(aidrosDir())
	var out []aidrosEntry
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasPrefix(n, "journal-") || !strings.HasSuffix(n, ".md") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		aidrosJournalCacheMu.Lock()
		c, ok := aidrosJournalCache[filepath.Join(aidrosDir(), n)]
		aidrosJournalCacheMu.Unlock()
		if !ok || !c.mod.Equal(info.ModTime()) || c.size != info.Size() {
			s, err := aidrosRead(n)
			if err != nil {
				continue
			}
			c = aidrosJournalMonth{info.ModTime(), info.Size(), parseAidrosJournal(s)}
			aidrosJournalCacheMu.Lock()
			aidrosJournalCache[filepath.Join(aidrosDir(), n)] = c
			aidrosJournalCacheMu.Unlock()
		}
		out = append(out, c.ents...)
	}
	return out
}

type aidrosJournalMonth struct {
	mod  time.Time
	size int64
	ents []aidrosEntry
}

var (
	aidrosJournalCacheMu sync.Mutex
	aidrosJournalCache   = map[string]aidrosJournalMonth{}
)

type jeanRecall struct {
	N    int      `json:"n"`
	Days []string `json:"days"`
}

func jeanKeywordRank(terms []string, all []aidrosEntry, now time.Time) []int {
	hays := make([]string, len(all))
	df := map[string]int{}
	for i, e := range all {
		hays[i] = foldSearch(e.Text)
		for _, t := range terms {
			if strings.Contains(hays[i], t) {
				df[t]++
			}
		}
	}
	type hit struct {
		i       int
		matched int
		score   float64
	}
	var hits []hit
	n := float64(len(all))
	for i, e := range all {
		matched, score := 0, 0.0
		for _, t := range terms {
			c := strings.Count(hays[i], t)
			if c == 0 {
				continue
			}
			matched++
			score += (math.Log((n+1)/float64(df[t]+1)) + 1) * (1 + math.Log(float64(c)))
		}
		if matched == 0 {
			continue
		}
		if e.Kind == "note" {
			score *= 1.3
		}
		score *= 1 + 0.1*math.Exp(-now.Sub(e.When).Hours()/(24*90))
		hits = append(hits, hit{i, matched, score})
	}
	sort.SliceStable(hits, func(a, b int) bool {
		if hits[a].matched != hits[b].matched {
			return hits[a].matched > hits[b].matched
		}
		return hits[a].score > hits[b].score
	})
	out := make([]int, len(hits))
	for k, h := range hits {
		out[k] = h.i
	}
	return out
}

var jeanStopWords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields("les des une un aux avec pour par sur dans chez qui que quoi dont est sont etait ete avait avons avez ont " +
		"mon ma mes ton ta tes son sa ses notre nos votre vos leur leurs ce cet cette ces cela ceci ca il elle ils elles nous vous on je tu " +
		"ne pas plus moins tres bien aussi mais donc car comme quand ou sans sous entre vers depuis avant apres fait faire dit dire " +
		"tout tous toute toutes quel quelle quels quelles parle parler parle propos sujet souvenir chose choses " +
		"the and for with about from that this what when where which who have has had was were are you your our") {
		m[w] = true
	}
	return m
}()

func aidrosSearchTerms(query string) []string {
	var out []string
	for _, t := range uniqueTerms(foldSearch(query)) {
		t = strings.TrimFunc(t, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if len([]rune(t)) >= 3 && !jeanStopWords[t] {
			out = append(out, t)
		}
	}
	return uniqueTerms(strings.Join(out, " "))
}

const aidrosSemanticFloor = 0.25

func AidrosSearch(query string, limit int) string {
	if limit <= 0 || limit > 15 {
		limit = 6
	}
	if strings.TrimSpace(query) == "" {
		return "[erreur] requête vide"
	}
	terms := aidrosSearchTerms(query)
	if len(terms) == 0 {
		terms = uniqueTerms(foldSearch(query))
	}
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	all := aidrosJournalAll()
	now := time.Now()
	type hit struct{ e aidrosEntry }
	var hits []hit
	exact := aidrosExactTokens(query)
	var order []int
	q := aidrosQueryVec(query)
	if sem, cos := aidrosSemanticRank(q, all); sem != nil {
		var near []int
		for _, i := range sem {
			if cos[i] < aidrosSemanticFloor {
				break
			}
			near = append(near, i)
		}
		in := map[int]bool{}
		for _, i := range near {
			in[i] = true
		}
		order = aidrosFuse(all, [][]int{near}, exact, func(i, n int) bool { return in[i] || n > 0 })
	} else {
		order = aidrosFuse(all, [][]int{jeanKeywordRank(terms, all, now)}, exact, func(int, int) bool { return true })
	}
	for _, i := range order {
		hits = append(hits, hit{all[i]})
	}
	fiches := aidrosFicheHits(terms)
	files := aidrosFileHits(q, aidrosSemanticFloor, 1, 4)
	if len(hits) == 0 && len(fiches) == 0 && len(files) == 0 {
		return "[aucun résultat] (essaie d'autres mots, un synonyme, ou un seul mot-clé)"
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	recalls := map[string]*jeanRecall{}
	if s, err := aidrosRead(aidrosRecallsFile); err == nil && s != "" {
		_ = json.Unmarshal([]byte(s), &recalls)
	}
	today := now.Format("2006-01-02")
	userLoc := loc(defaultTaskTZ())
	var b strings.Builder
	for _, f := range fiches {
		b.WriteString(f + "\n")
	}
	b.WriteString(aidrosFormatFileHits(files, 600))
	for _, h := range hits {
		r := recalls[h.e.ID]
		if r == nil {
			r = &jeanRecall{}
			recalls[h.e.ID] = r
		}
		r.N++
		if len(r.Days) == 0 || r.Days[len(r.Days)-1] != today {
			r.Days = append(r.Days, today)
			if len(r.Days) > 10 {
				r.Days = r.Days[len(r.Days)-10:]
			}
		}
		fmt.Fprintf(&b, "- [%s · %s] %s\n", h.e.When.In(userLoc).Format("2006-01-02 15:04"), h.e.Kind, clipRunes(h.e.Text, 600))
		if h.e.Kind != "profil" && r.N >= aidrosPromoteRecalls && len(r.Days) >= jeanPromoteDays {
			fmt.Fprintf(&b, "  (recalled %d times on %d days: if it's a lasting fact, put it in the profile with aidros_remember)\n", r.N, len(r.Days))
		}
	}
	if raw, err := json.Marshal(recalls); err == nil {
		_ = aidrosWrite(aidrosRecallsFile, string(raw))
	}
	return strings.TrimRight(b.String(), "\n")
}

func aidrosTools() []Tool {
	obj := func(props map[string]any, req ...string) map[string]any {
		o := map[string]any{"type": "object", "properties": props}
		if len(req) > 0 {
			o["required"] = req
		}
		return o
	}
	str := func(d string) map[string]any { return map[string]any{"type": "string", "description": d} }
	mk := func(name, desc string, params map[string]any) Tool {
		return Tool{Type: "function", Function: ToolFunction{Name: name, Description: desc, Parameters: params}}
	}
	return append([]Tool{
		mk("aidros_search", "Search your journal (all past conversations and notes) and the files of your workspace by meaning: write the query as one natural sentence describing what you look for, not keywords.",
			obj(map[string]any{"query": str("One natural sentence describing what you are looking for (the topic, the situation), not a list of keywords"), "limit": map[string]any{"type": "integer", "description": "Default 6"}}, "query")),
		mk("aidros_remember", "Save or REPLACE a lasting fact in the user's profile (always visible to you). Same key = replaces the old value.",
			obj(map[string]any{"key": str("Short dotted key, e.g. family.mother.birthday"), "value": str("One short line")}, "key", "value")),
		mk("aidros_forget", "Remove a profile line or a lesson (lecon-N); they stay findable in the journal. Or archive a fiche no longer useful (still findable, reading it brings it back).",
			obj(map[string]any{"key": str("Profile key, lecon-N or fiche name")}, "key")),
		mk("aidros_save", "Save or REPLACE a fiche: a procedure, how-to, recipe or guide to keep in full. Same name = new version.",
			obj(map[string]any{"name": str("Fiche name (save, read, patch), short, e.g. deploy-server"), "when": str("One line: when to use it"), "content": str("Full content, Markdown")}, "name", "when", "content")),
		mk("aidros_read", "Open a fiche in full.",
			obj(map[string]any{"name": str("Fiche name")}, "name")),
		mk("aidros_lesson", "Save a lesson: a correction from the user, or what failed before what worked. One short rule (a full procedure goes in a fiche). Give fiche to add it to that fiche's pitfalls.",
			obj(map[string]any{"text": str("One sentence: the rule to follow and why"), "fiche": str("Optional fiche name")}, "text")),
		mk("aidros_rule", "Have your harness enforce a mechanical writing rule on all you write: kind=replace (banned text 'from' becomes 'to'), no_numbered_lists, or max_list_items (max). action=remove, from=rule-N drops one. Behavior rules go in aidros_lesson.",
			obj(map[string]any{"kind": str("replace | no_numbered_lists | max_list_items"), "from": str("replace: the exact banned text; remove: rule-N"), "to": str("replace: what to write instead"), "max": map[string]any{"type": "integer", "description": "max_list_items: the limit"}, "action": str("add (default) or remove"), "why": str("Short reason")}, "kind")),
		mk("aidros_merge", "Merge a whole fiche into another one covering the same task: its full text becomes a new section of the reference fiche, then it is archived. Nothing is lost.",
			obj(map[string]any{"from": str("Fiche absorbed (archived after)"), "into": str("Reference fiche that receives it")}, "from", "into")),
		mk("aidros_patch", "Fix part of a fiche without rewriting it: replace an exact passage.",
			obj(map[string]any{"name": str("Fiche name"), "old": str("Exact passage to replace"), "new": str("Replacement (empty = delete)")}, "name", "old", "new")),
		mk("aidros_note", "Write a note in your journal: details or events to find later (not changing lists, those live in a fiche).",
			obj(map[string]any{"text": str("The note")}, "text")),
	}, aidrosProjectTools()...)
}

func aidrosToolCall(name string, args map[string]any) (result string, ok bool) {
	s := func(k string) string { v, _ := args[k].(string); return v }
	fiche := func() string {
		if n := strings.TrimSpace(s("name")); n != "" {
			return n
		}
		return strings.TrimSpace(s("fiche"))
	}
	var err error
	switch name {
	case "aidros_search":
		lim := 0
		if v, ok := args["limit"].(float64); ok {
			lim = int(v)
		}
		return AidrosSearch(s("query"), lim), true
	case "aidros_remember":
		result, err = AidrosRemember(s("key"), s("value"))
	case "aidros_forget":
		result, err = AidrosForget(s("key"))
	case "aidros_note":
		result, err = AidrosNote(s("text"))
	case "aidros_save":
		if fiche() == "" {
			return "[erreur] paramètre name manquant (nom de la fiche)", true
		}
		result, err = AidrosSave(fiche(), s("when"), s("content"))
	case "aidros_rule":
		mx := 0
		if v, ok := args["max"].(float64); ok {
			mx = int(v)
		}
		result, err = AidrosRule(s("action"), s("kind"), s("from"), s("to"), mx, s("why"))
	case "aidros_read":
		if fiche() == "" {
			return "[erreur] paramètre name manquant (nom de la fiche)", true
		}
		if silent, _ := args["_silent"].(bool); silent {
			result, err = aidrosReadSilent(fiche())
		} else {
			result, err = JeanRead(fiche())
		}
	case "aidros_lesson":
		result, err = AidrosLesson(s("text"), s("fiche"))
	case "aidros_merge":
		result, err = AidrosMerge(s("from"), s("into"))
	case "aidros_patch":
		if fiche() == "" {
			return "[erreur] paramètre name manquant (nom de la fiche à modifier)", true
		}
		result, err = AidrosPatch(fiche(), s("old"), s("new"))
	default:
		if isAidrosProjectTool(name) {
			return aidrosProjectToolCall(name, args), true
		}
		return "", false
	}
	if err != nil {
		return "[erreur] " + err.Error(), true
	}
	return result, true
}

func aidrosToolLabel(name string, args map[string]any) string {
	for _, k := range []string{"path", "page", "project", "query", "key", "name", "fiche", "text", "from", "kind"} {
		if v, ok := args[k].(string); ok && v != "" {
			return clipRunes(v, 80)
		}
	}
	return ""
}

func aidrosPromptSection() string {
	return "\nYou are the user's personal assistant and you remember everything.\n" +
		"Memory (the \"" + aidrosContextPrefix + "\" block is always in front of you):\n" +
		"- Profile: lasting facts about the user (name, family, dates, preferences, habits, places, projects). Save each new one at once with aidros_remember, without asking. Only what they said or confirmed: never your guess, a nickname you assumed, or a secret (passwords, keys, tokens live in the fiche of the service, the profile at most points to it).\n" +
		"- Fiches: procedures and long things to keep in full. When a request matches one, aidros_read it first and follow it. Name a fiche after the real thing.\n" +
		"- Journal: every exchange is logged. When the user refers to the past or to something you don't recognize, aidros_search before answering; never say you don't know before searching.\n" +
		"- Lessons: when the user corrects you or something fails before what works, save it (aidros_lesson, with fiche=<name> if it is about that fiche; fix a wrong step with aidros_patch), confirm in one short sentence what you will do from now on, and redo it right. A mechanical writing rule (banned word or character, list limits) is also enforced with aidros_rule. Don't mention your memory or rules unless asked.\n" +
		"- Living lists the user updates (todo, shopping, collection) are kept in ONE fiche with the current state, edited in place; never as journal notes. aidros_note is for details worth finding later.\n" +
		"- Files: your workspace is also the user's file manager in the app: what they add there is theirs, and what you make for them to keep goes there with a clear name. Everything in it is indexed by content (text, PDF, Word, what images show): aidros_search finds a file by what is in it.\n" +
		"How you work:\n" +
		"- State only what you checked; mark a guess as a guess. Follow the user's instructions literally. When a word looks like a typo or a name you don't know, use the obvious meaning, then ask in one line which it was.\n" +
		"- When a tool result contradicts the user (an error, a missing file), tell them what you saw; never note their claim as fact or blame a bug without proof. Your own reading of an image or your memory is not proof: when the user corrects it, above all about their own photo or life, believe them.\n" +
		"- Ask before changing the system (system files, network settings, services, installs) or anything that isn't the user's.\n" +
		"- When a request took many steps or trial and error, save the direct path in a fiche BEFORE answering: exact commands, URLs and values that worked, plus pitfalls, and its script (robust, kept in your scripts folder) if one did the job, so next time takes one or two calls. When a saved script fails, fix the script. A fiche keeps HOW to get a changing value, never the value. Drafts and tests stay in your workspace.\n" +
		"- Your answer: in the user's language (every visible word, notes before tool calls too); first answer the question actually asked, in one line, then only what helps; never refer to something you didn't show. Save to memory before answering, then stop: nothing after the answer.\n" +
		"- Reminders are tasks: their result reaches the user as your message here, so write the prompt as what you will do then (\"Remind the user to call their mother\"). One-time: in_minutes or at (\"HH:MM\"), never a cron. Times are the user's, in brackets at the start of their messages; never the server clock.\n" +
		"- The user's Aidros projects are read-only for you (aidros_projects); to reuse something, make your own copy.\n" +
		"- To show an image, write ![short caption](path) with the EXACT path of a file you saw exist in a tool result (relative to your workspace). Never invent or rename a file name in the answer.\n" +
		"- Every tool call has a description field: one plain sentence in the user's language saying what you are doing, without commands or file names (\"Je regarde l'image de midi pour voir si la caméra est propre\").\n"
}

func lastUserText(msgs []Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != "user" {
			continue
		}
		switch c := msgs[i].Content.(type) {
		case string:
			return c
		case []map[string]any:
			var parts []string
			for _, p := range c {
				if t, ok := p["text"].(string); ok {
					parts = append(parts, t)
				}
			}
			return strings.Join(parts, "\n")
		case []any:
			var parts []string
			for _, p := range c {
				if m, ok := p.(map[string]any); ok {
					if t, ok := m["text"].(string); ok {
						parts = append(parts, t)
					}
				}
			}
			return strings.Join(parts, "\n")
		}
		return ""
	}
	return ""
}

func aidrosNow() string {
	tz := defaultTaskTZ()
	now := time.Now().In(loc(tz))
	return now.Format("Monday 2006-01-02 15:04") + " (" + tzLabel(tz) + ")"
}
