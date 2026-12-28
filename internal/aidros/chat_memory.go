package aidros

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type MemPage struct {
	Name  string
	Title string
}

type MemHit struct {
	File      string
	Title     string
	Snippet   string
	StartLine int `json:",omitempty"`
	EndLine   int `json:",omitempty"`
}

var memNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func memFileName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("nom vide")
	}
	if !strings.HasSuffix(strings.ToLower(name), ".md") {
		name += ".md"
	}
	if !memNameRe.MatchString(name) {
		return "", fmt.Errorf("nom invalide (alphanum, ._-)")
	}
	return name, nil
}

func safeMemPath(name string) (string, error) {
	fn, err := memFileName(name)
	if err != nil {
		return "", err
	}
	root, err := projectMemoryDirChecked(activeProjectSlug())
	if err != nil {
		return "", err
	}
	return projectMemoryPathWithin(root, filepath.Join(root, fn))
}

func titleOf(content string) string {
	for _, line := range strings.Split(content, "\n") {
		s := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
		if s != "" {
			return s
		}
	}
	return ""
}

func MemList() []MemPage {
	return memListIn(memoryDir())
}

func memListIn(root string) []MemPage {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	out := []MemPage{}
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		if strings.EqualFold(e.Name(), "MEMORY.md") {
			continue
		}
		txt, ok := memPageTextIn(root, e.Name())
		title := titleOf(txt)
		if !ok {
			title = "🔒 (chiffré — mémoire verrouillée)"
		}
		out = append(out, MemPage{Name: e.Name(), Title: title})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func MemSearch(query string, limit int) []MemHit {
	return memSearchIn(memoryDir(), query, limit)
}

func memSearchIn(root, query string, limit int) []MemHit {
	if limit <= 0 || limit > 30 {
		limit = 8
	}
	terms := uniqueTerms(strings.ToLower(query))

	type doc struct {
		p       MemPage
		name    string
		title   string
		content string
		hay     string
	}
	docs := make([]doc, 0)
	df := make(map[string]int)
	for _, p := range memListIn(root) {
		content, _ := memPageTextIn(root, p.Name)
		d := doc{
			p:       p,
			name:    strings.ToLower(p.Name),
			title:   strings.ToLower(p.Title),
			content: content,
			hay:     strings.ToLower(p.Name + "\n" + content),
		}
		docs = append(docs, d)
		for _, t := range terms {
			if strings.Contains(d.hay, t) {
				df[t]++
			}
		}
	}
	n := len(docs)

	type scored struct {
		hit     MemHit
		matched int
		score   float64
	}
	var ranked []scored
	for _, d := range docs {
		matched := 0
		score := 0.0
		for _, t := range terms {
			cnt := strings.Count(d.hay, t)
			if cnt == 0 {
				continue
			}
			matched++
			idf := math.Log(float64(n+1)/float64(df[t]+1)) + 1
			tf := 1.0 + math.Log(float64(cnt))
			field := 1.0
			if strings.Contains(d.name, t) {
				field += 4
			}
			if strings.Contains(d.title, t) {
				field += 2
			}
			score += idf * tf * field
		}
		if matched == 0 && len(terms) > 0 {
			continue
		}
		ranked = append(ranked, scored{
			hit:     MemHit{File: d.p.Name, Title: d.p.Title, Snippet: snippetAround(d.content, terms)},
			matched: matched,
			score:   score,
		})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].matched != ranked[j].matched {
			return ranked[i].matched > ranked[j].matched
		}
		return ranked[i].score > ranked[j].score
	})
	out := []MemHit{}
	for i, r := range ranked {
		if i >= limit {
			break
		}
		out = append(out, r.hit)
	}
	return out
}

func uniqueTerms(q string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range strings.Fields(q) {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

func snippetAround(content string, terms []string) string {
	flat := strings.Join(strings.Fields(content), " ")
	low := strings.ToLower(flat)
	idx := -1
	for _, t := range terms {
		if i := strings.Index(low, t); i >= 0 && (idx < 0 || i < idx) {
			idx = i
		}
	}
	if idx < 0 {
		if len(flat) > 160 {
			return flat[:160] + "…"
		}
		return flat
	}
	start := idx - 60
	if start < 0 {
		start = 0
	}
	end := idx + 100
	if end > len(flat) {
		end = len(flat)
	}
	s := flat[start:end]
	if start > 0 {
		s = "…" + s
	}
	if end < len(flat) {
		s += "…"
	}
	return s
}

func MemRead(name string, offset, limit int) (string, error) {
	b, err := memReadPage(name)
	if err != nil {
		if err == errMemLocked {
			return "", fmt.Errorf("page '%s' chiffrée — mémoire verrouillée", name)
		}
		return "", fmt.Errorf("page '%s' introuvable", name)
	}
	lines := strings.Split(string(b), "\n")
	if offset <= 0 {
		offset = 1
	}
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	var out strings.Builder
	for i := offset - 1; i < len(lines) && i < offset-1+limit; i++ {
		fmt.Fprintf(&out, "%d\t%s\n", i+1, lines[i])
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

func MemAdd(name, content string) error {
	p, err := safeMemPath(name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(p); err == nil {
		return fmt.Errorf("la page existe déjà — utilise mem_edit pour la modifier")
	}
	body := strings.TrimRight(content, "\n") + "\n"
	if err := writeMemFile(name, []byte(body)); err != nil {
		return err
	}
	memIndexAdd(name)
	return nil
}

var errAlreadyApplied = errors.New("déjà à jour — la page contient déjà cette modification")

func MemEdit(name, oldText, newText string) error {
	b, err := memReadPage(name)
	if err != nil {
		if err == errMemLocked {
			return fmt.Errorf("page '%s' chiffrée — mémoire verrouillée", name)
		}
		return fmt.Errorf("page '%s' introuvable", name)
	}
	content := string(b)
	n := strings.Count(content, oldText)
	if oldText == "" {
		return fmt.Errorf("old vide")
	}
	if n == 0 {
		if newText != "" && strings.Contains(content, newText) {
			return errAlreadyApplied
		}
		return fmt.Errorf("old introuvable dans la page")
	}
	if n > 1 {
		return fmt.Errorf("old apparaît %d fois — ajoute du contexte pour le rendre unique", n)
	}
	updated := strings.Replace(content, oldText, newText, 1)
	return writeMemFile(name, []byte(updated))
}

func MemContent(name string) string {
	b, err := memReadPage(name)
	if err != nil {
		return ""
	}
	return string(b)
}

func sameMemFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(ai, bi)
}

func MemSave(name, old, content string) error {
	newFn, err := memFileName(name)
	if err != nil {
		return err
	}
	renamedFrom := ""
	removeOld := false
	var oldPath string
	if old != "" {
		oldFn, err := memFileName(old)
		if err != nil {
			return err
		}
		if oldFn != newFn {
			root, err := projectMemoryDirChecked(activeProjectSlug())
			if err != nil {
				return err
			}
			oldPath = filepath.Join(root, oldFn)
			if _, err := projectMemoryPathWithin(root, oldPath); err != nil {
				return err
			}
			newPath, err := safeMemPath(name)
			if err != nil {
				return err
			}
			renamedFrom = old
			removeOld = !sameMemFile(oldPath, newPath)
		}
	}
	body := strings.TrimRight(content, "\n") + "\n"
	if err := writeMemFile(name, []byte(body)); err != nil {
		return err
	}
	if renamedFrom != "" {
		if removeOld {
			if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("ancienne page non supprimée : %w", err)
			}
		}
		memIndexRename(renamedFrom, name)
	} else {
		memIndexAdd(name)
	}
	return nil
}

func MemDelete(name string) error {
	p, err := safeMemPath(name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(p); err != nil {
		return fmt.Errorf("introuvable")
	}
	if err := os.Remove(p); err != nil {
		return err
	}
	memIndexRemove(name)
	return nil
}

type MemMode string

const (
	MemOff         MemMode = "off"
	MemOnDemand    MemMode = "ondemand"
	MemAlways      MemMode = "always"
	MemSearchFirst MemMode = "search"
)

func memProactive(m MemMode) bool { return m == MemAlways || m == MemSearchFirst }

func normalizeMemMode(v string) MemMode {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "off":
		return MemOff
	case "ondemand":
		return MemOnDemand
	case "search":
		return MemSearchFirst
	default:
		return MemAlways
	}
}

func memMode() MemMode {
	if pm := projectMemMode(activeProjectSlug()); pm != "" {
		return normalizeMemMode(pm)
	}
	return normalizeMemMode(ReadConfig()["MEM_MODE"])
}

func setMemMode(m MemMode) error {
	return setProjectMemMode(activeProjectSlug(), string(m))
}

func cmdMemory(args []string) error {
	ensureDefaultProject()
	sub := ""
	if len(args) > 0 {
		sub = strings.ToLower(strings.TrimSpace(args[0]))
	}
	label := map[MemMode]string{
		MemOff:         "désactivée (l'IA n'a aucun accès mémoire)",
		MemOnDemand:    "sur demande (outils dispo, utilisés seulement si tu le demandes)",
		MemAlways:      "auto/injecté (index en tête de conversation, recherche optionnelle)",
		MemSearchFirst: "auto/recherche (rien d'injecté, l'IA cherche avant toute tâche — prompt léger)",
	}
	switch sub {
	case "off":
		if err := setMemMode(MemOff); err != nil {
			return err
		}
	case "ondemand", "on-demand", "demand", "manual", "manuel":
		if err := setMemMode(MemOnDemand); err != nil {
			return err
		}
	case "always", "auto", "inject", "injected":
		if err := setMemMode(MemAlways); err != nil {
			return err
		}
	case "search", "recherche", "lazy":
		if err := setMemMode(MemSearchFirst); err != nil {
			return err
		}
	case "", "status":
		m := memMode()
		fmt.Printf("%s  mode: %s — %s\n", cyan("Mémoire"), bold(string(m)), label[m])
		pages := MemList()
		fmt.Printf("  %d page(s) sous %s\n", len(pages), memoryDir())
		return nil
	default:
		return fmt.Errorf("usage: aidros memory [off|ondemand|always|search|status]")
	}
	m := memMode()
	fmt.Printf("%s mémoire : %s — %s\n", green("[ok]"), bold(string(m)), label[m])
	return nil
}
