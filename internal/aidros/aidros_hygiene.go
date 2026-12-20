package aidros

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var (
	aidrosSecretWordRe = regexp.MustCompile(`(?i)\b(mdp|mot de passe|password|passwd|pwd|identifiants?|credentials?|api[ _-]?key|cl[eé] (d')?api|token|jeton|secret)\b`)
	aidrosSecretBlobRe = regexp.MustCompile(`\b[A-Za-z0-9_\-]{32,}\b`)
)

func aidrosLooksSecret(v string) bool {
	for _, b := range aidrosSecretBlobRe.FindAllString(v, -1) {
		if strings.ContainsAny(b, "0123456789") && strings.IndexFunc(b, func(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }) >= 0 {
			return true
		}
	}
	for _, loc := range aidrosSecretWordRe.FindAllStringIndex(v, -1) {
		rest := strings.TrimLeft(v[loc[1]:], " :=")
		w := strings.Fields(rest)
		if len(w) == 0 {
			continue
		}
		first := strings.Trim(foldSearch(w[0]), ".,;()")
		switch first {
		case "dans", "voir", "in", "see", "fiche", "a", "à", "en", "sur", "du", "de", "des", "le", "la", "les", "pas", "non", "inconnu", "unknown":
			continue
		}
		return true
	}
	return false
}

func aidrosCleanUserText(s string) string {
	if i := strings.Index(s, aidrosRecallMark); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(aidrosStripCarry(aidrosStripNow(strings.TrimSpace(s))))
	if strings.HasPrefix(s, "Image jointe à ce message") || strings.HasPrefix(s, "Images jointes à ce message") {
		lines := strings.Split(s, "\n")
		var names []string
		i := 1
		for ; i < len(lines) && strings.HasPrefix(lines[i], "- "); i++ {
			p := strings.TrimPrefix(lines[i], "- ")
			if j := strings.LastIndex(p, " ("); j > 0 {
				p = p[:j]
			}
			if j := strings.LastIndexAny(p, `/\`); j >= 0 {
				p = p[j+1:]
			}
			names = append(names, p)
		}
		rest := strings.TrimSpace(aidrosStripNow(strings.TrimSpace(strings.Join(lines[i:], "\n"))))
		s = "[image : " + strings.Join(names, ", ") + "]"
		if rest != "" {
			s += " " + rest
		}
	}
	return s
}

func aidrosHarnessUserMsg(t string) bool {
	t = strings.TrimSpace(t)
	return t == "Image :" || (strings.HasPrefix(t, "Image demandée (") && strings.HasSuffix(t, ") :"))
}

func aidrosTurnUserText(msgs []Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != "user" {
			continue
		}
		t := lastUserText(msgs[i : i+1])
		if aidrosHarnessUserMsg(t) {
			continue
		}
		return aidrosCleanUserText(t)
	}
	return ""
}

var aidrosWordRe = regexp.MustCompile(`[a-z0-9]{4,}`)

func aidrosWords(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range aidrosWordRe.FindAllString(foldSearch(s), -1) {
		out[w] = true
	}
	return out
}

func aidrosSimilar(a, b map[string]bool) float64 {
	if len(a) == 0 {
		return 0
	}
	n := 0
	for w := range a {
		if b[w] {
			n++
		}
	}
	return float64(n) / float64(len(a))
}

func aidrosDupInFiches(text string) string {
	tw := aidrosWords(text)
	if len(tw) < 4 {
		return ""
	}
	for _, f := range aidrosFiches(true) {
		for _, line := range strings.Split(f.Content, "\n") {
			lw := aidrosWords(line)
			if len(lw) >= 4 && aidrosSimilar(tw, lw) >= 0.7 && aidrosSimilar(lw, tw) >= 0.5 {
				return f.Name
			}
		}
	}
	return ""
}

func jeanBetterFiche(target, text string) string {
	fs := aidrosFiches(false)
	if len(fs) < 2 {
		return ""
	}
	desc := map[string]map[string]bool{}
	df := map[string]int{}
	for _, f := range fs {
		w := aidrosWords(strings.ReplaceAll(f.Name, "-", " ") + " " + f.When)
		desc[f.Name] = w
		for k := range w {
			df[k]++
		}
	}
	tw := aidrosWords(text)
	score := func(name string) int {
		n := 0
		for k := range desc[name] {
			if tw[k] && df[k]*2 <= len(fs) {
				n++
			}
		}
		return n
	}
	type sc struct {
		name string
		n    int
	}
	var all []sc
	for _, f := range fs {
		all = append(all, sc{f.Name, score(f.Name)})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].n > all[j].n })
	if all[0].name != target && all[0].n > score(target) {
		return all[0].name
	}
	return ""
}

var (
	aidrosPitfallConfirm   = map[string]bool{}
	aidrosPitfallConfirmMu sync.Mutex
)

func aidrosCheckPitfall(name, text string) string {
	if d := aidrosDupInFiches(text); d != "" {
		return fmt.Sprintf("[ok] déjà dit dans la fiche « %s » : rien ajouté", d)
	}
	key := name + "\x00" + foldSearch(text)
	b := jeanBetterFiche(name, text)
	aidrosPitfallConfirmMu.Lock()
	defer aidrosPitfallConfirmMu.Unlock()
	if b != "" && !aidrosPitfallConfirm[key] {
		aidrosPitfallConfirm[key] = true
		return fmt.Sprintf("[refusé] ce piège semble concerner la fiche « %s » plutôt que « %s ». Rappelle aidros_lesson avec fiche=%s ; si « %s » est vraiment la bonne, refais le même appel.", b, name, b, name)
	}
	return ""
}

func aidrosVisibleAnswer(extra []Message, final string) string {
	final = strings.TrimSpace(final)
	best := ""
	for _, m := range extra {
		if m.Role == "assistant" {
			if t := strings.TrimSpace(msgText(m)); len(t) > len(best) && t != "null" {
				best = t
			}
		}
	}
	if len(best) <= len(final) {
		return final
	}
	if final == "" {
		return best
	}
	return best + "\n\n" + final
}

func aidrosAnswerThenSave(assistant Message, results []Message) bool {
	if len([]rune(strings.TrimSpace(msgText(assistant)))) < 150 || len(assistant.ToolCalls) == 0 {
		return false
	}
	for _, tc := range assistant.ToolCalls {
		n, _ := toolCallLegacy(tc)
		switch n {
		case "aidros_save", "aidros_patch", "aidros_merge", "aidros_lesson", "aidros_remember", "aidros_note", "aidros_rule", "aidros_forget":
		default:
			return false
		}
	}
	for _, m := range results {
		if m.Role != "tool" {
			continue
		}
		t := strings.TrimSpace(msgText(m))
		if strings.HasPrefix(t, "[erreur]") || strings.HasPrefix(t, "[refusé]") {
			return false
		}
	}
	return true
}
