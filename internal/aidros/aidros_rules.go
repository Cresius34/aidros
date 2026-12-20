package aidros

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	aidrosRulesFile = "rules.json"
	aidrosRulesMax  = 30
)

type jeanRule struct {
	N    int    `json:"n"`
	Kind string `json:"kind"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	Max  int    `json:"max,omitempty"`
	Why  string `json:"why,omitempty"`
}

func (r jeanRule) String() string {
	switch r.Kind {
	case "replace":
		to := strings.TrimSpace(r.To)
		if to == "-" {
			to = ","
		}
		return fmt.Sprintf("rule-%d: never write %q, write %q instead", r.N, strings.TrimSpace(r.From), to)
	case "no_numbered_lists":
		return fmt.Sprintf("rule-%d: no numbered lists (numbers are turned into bullets)", r.N)
	case "max_list_items":
		return fmt.Sprintf("rule-%d: at most %d items per list (checked after each answer)", r.N, r.Max)
	}
	return fmt.Sprintf("rule-%d: %s", r.N, r.Kind)
}

func aidrosRulesLocked() []jeanRule {
	var rs []jeanRule
	if s, err := aidrosRead(aidrosRulesFile); err == nil && s != "" {
		_ = json.Unmarshal([]byte(s), &rs)
	}
	return rs
}

func aidrosRules() []jeanRule {
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	return aidrosRulesLocked()
}

func AidrosRule(action, kind, from, to string, max int, why string) (string, error) {
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	rs := aidrosRulesLocked()
	if strings.EqualFold(action, "remove") {
		n := 0
		fmt.Sscanf(strings.TrimPrefix(strings.ToLower(from), "rule-"), "%d", &n)
		for i, r := range rs {
			if r.N == n {
				rs = append(rs[:i], rs[i+1:]...)
				if err := aidrosSaveRulesLocked(rs); err != nil {
					return "", err
				}
				_ = aidrosAppendLocked("lecon", "Règle appliquée retirée : "+r.String())
				return fmt.Sprintf("[ok] rule-%d retirée", n), nil
			}
		}
		return "", fmt.Errorf("pour retirer : action=remove, from=rule-N (règles : %s)", aidrosRulesSummary(rs))
	}
	r := jeanRule{Kind: strings.TrimSpace(kind), From: from, To: to, Max: max, Why: strings.TrimSpace(why)}
	if strings.TrimSpace(r.To) == "-" {
		r.To = ","
	}
	switch r.Kind {
	case "replace":
		if strings.TrimSpace(r.From) == "" {
			return "", fmt.Errorf("replace : 'from' (le texte interdit) est obligatoire")
		}
		if strings.Contains(r.To, r.From) {
			return "", fmt.Errorf("replace : 'to' ne doit pas contenir 'from'")
		}
	case "no_numbered_lists":
	case "max_list_items":
		if r.Max < 1 {
			return "", fmt.Errorf("max_list_items : 'max' doit être un entier ≥ 1")
		}
	default:
		return "", fmt.Errorf("kind inconnu : replace, no_numbered_lists ou max_list_items. Une règle qui ne se vérifie pas mécaniquement va dans aidros_lesson")
	}
	next := 1
	for i, o := range rs {
		if o.Kind == r.Kind && o.From == r.From {
			rs[i].To, rs[i].Max, rs[i].Why = r.To, r.Max, r.Why
			if err := aidrosSaveRulesLocked(rs); err != nil {
				return "", err
			}
			return fmt.Sprintf("[ok] règle mise à jour (rule-%d)", o.N), nil
		}
		if o.N >= next {
			next = o.N + 1
		}
	}
	if len(rs) >= aidrosRulesMax {
		return "", fmt.Errorf("trop de règles appliquées (%d) : retire-en une", aidrosRulesMax)
	}
	r.N = next
	rs = append(rs, r)
	if err := aidrosSaveRulesLocked(rs); err != nil {
		return "", err
	}
	_ = aidrosAppendLocked("lecon", "Règle appliquée ajoutée : "+r.String())
	return fmt.Sprintf("[ok] %s. Le harnais l'appliquera désormais à tout ce que tu écris.", r.String()), nil
}

func aidrosSaveRulesLocked(rs []jeanRule) error {
	raw, err := json.MarshalIndent(rs, "", " ")
	if err != nil {
		return err
	}
	return aidrosWrite(aidrosRulesFile, string(raw))
}

func aidrosRulesSummary(rs []jeanRule) string {
	var p []string
	for _, r := range rs {
		p = append(p, r.String())
	}
	return strings.Join(p, " ; ")
}

func aidrosRulesBlock() string {
	rs := aidrosRules()
	if len(rs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nRules your harness enforces on everything you write (follow them anyway; manage with aidros_rule):\n")
	for _, r := range rs {
		b.WriteString(r.String() + "\n")
	}
	return b.String()
}

var (
	aidrosNumItemRe    = regexp.MustCompile(`^(\s*)\d{1,3}[.)]\s`)
	aidrosNumPendingRe = regexp.MustCompile(`^\d{1,3}[.)]?$`)
)

type aidrosStreamFilter struct {
	rules []jeanRule

	numbered   bool
	pend       string
	prefixDone bool
	inFence    bool
}

func newAidrosStreamFilter(rs []jeanRule) *aidrosStreamFilter {
	f := &aidrosStreamFilter{}
	for _, r := range rs {
		switch r.Kind {
		case "replace":
			f.rules = append(f.rules, jeanReplaceVariants(r)...)

		case "no_numbered_lists":
			f.numbered = true
		}
	}
	sort.SliceStable(f.rules, func(i, j int) bool { return len(f.rules[i].From) > len(f.rules[j].From) })
	if len(f.rules) == 0 && !f.numbered {
		return nil
	}
	return f
}

func (f *aidrosStreamFilter) Push(s string) string {
	if f == nil {
		return s
	}
	f.pend += s
	var out strings.Builder
	for {
		i := strings.IndexByte(f.pend, '\n')
		if i < 0 {
			break
		}
		line := f.pend[:i]
		f.pend = f.pend[i+1:]
		out.WriteString(f.finishLine(line))
		out.WriteByte('\n')
	}
	out.WriteString(f.partial())
	return out.String()
}

func (f *aidrosStreamFilter) Flush() string {
	if f == nil || f.pend == "" {
		return ""
	}
	line := f.pend
	f.pend = ""
	return f.finishLine(line)
}

func (f *aidrosStreamFilter) linePrefix(s string, final bool) (string, bool) {
	t := strings.TrimLeft(s, " \t")
	if strings.HasPrefix(t, "```") {
		return s, true
	}
	if !final && len(t) < 3 && strings.Trim(t, "`0123456789.)") == "" {
		return "", false
	}
	if f.numbered && !f.inFence {
		if m := aidrosNumItemRe.FindString(s); m != "" {
			ws := m[:len(m)-len(strings.TrimLeft(m, " \t"))]
			return ws + "- " + s[len(m):], true
		}
		if !final && aidrosNumPendingRe.MatchString(t) {
			return "", false
		}
	}
	return s, true
}

func (f *aidrosStreamFilter) finishLine(line string) string {
	if !f.prefixDone {
		line, _ = f.linePrefix(line, true)
	}
	f.prefixDone = false
	fence := strings.HasPrefix(strings.TrimLeft(line, " \t"), "```")
	if f.inFence || fence {
		if fence {
			f.inFence = !f.inFence
		}
		return line
	}
	return f.replaceAll(line)
}

func (f *aidrosStreamFilter) partial() string {
	if f.pend == "" {
		return ""
	}
	var out strings.Builder
	if !f.prefixDone {
		if strings.HasPrefix(strings.TrimLeft(f.pend, " \t"), "``") {
			return ""
		}
		p, ok := f.linePrefix(f.pend, false)
		if !ok {
			return ""
		}
		f.prefixDone = true
		f.pend = p
	}
	if f.inFence {
		out.WriteString(f.pend)
		f.pend = ""
		return out.String()
	}
	i := 0
	for i < len(f.pend) {
		if r, ok := f.matchAt(f.pend[i:]); ok {
			out.WriteString(r.To)
			i += len(r.From)
			continue
		}
		if f.couldStart(f.pend[i:]) {
			break
		}
		_, sz := utf8.DecodeRuneInString(f.pend[i:])
		out.WriteString(f.pend[i : i+sz])
		i += sz
	}
	f.pend = f.pend[i:]
	return out.String()
}

func (f *aidrosStreamFilter) matchAt(s string) (jeanRule, bool) {
	for _, r := range f.rules {
		if strings.HasPrefix(s, r.From) {
			return r, true
		}
	}
	return jeanRule{}, false
}

func (f *aidrosStreamFilter) couldStart(s string) bool {
	for _, r := range f.rules {
		if len(s) < len(r.From) && strings.HasPrefix(r.From, s) {
			return true
		}
	}
	return false
}

func (f *aidrosStreamFilter) replaceAll(s string) string {
	for _, r := range f.rules {
		s = strings.ReplaceAll(s, r.From, r.To)
	}
	return s
}

func aidrosApplyRules(s string) string {
	f := newAidrosStreamFilter(aidrosRules())
	if f == nil {
		return s
	}
	return f.Push(s) + f.Flush()
}

var aidrosListItemRe = regexp.MustCompile(`^\s*([-*•]|\d{1,3}[.)])\s+\S`)

func aidrosRuleViolations(text string) []string {
	var out []string
	for _, r := range aidrosRules() {
		if r.Kind != "max_list_items" {
			continue
		}
		worst, run, inFence := 0, 0, false
		for _, l := range strings.Split(text, "\n") {
			if strings.HasPrefix(strings.TrimLeft(l, " \t"), "```") {
				inFence = !inFence
				run = 0
				continue
			}
			if inFence {
				continue
			}
			switch {
			case aidrosListItemRe.MatchString(l) && !strings.HasPrefix(l, "  ") && !strings.HasPrefix(l, "\t"):
				run++
				worst = max(worst, run)
			case strings.TrimSpace(l) == "" || strings.HasPrefix(l, "  ") || strings.HasPrefix(l, "\t"):
			default:
				run = 0
			}
		}
		if worst > r.Max {
			out = append(out, fmt.Sprintf("You broke your enforced %s: your last answer has a list of %d items.", r.String(), worst))
		}
	}
	return out
}

func jeanReplaceVariants(r jeanRule) []jeanRule {
	from := strings.TrimSpace(r.From)
	to := strings.TrimSpace(r.To)
	if to == "-" {
		to = ","
	}
	if from == "" || to == "" || !strings.ContainsRune(",.;:!?", rune(to[0])) {
		return []jeanRule{r}
	}
	mk := func(f, t string) jeanRule { v := r; v.From, v.To = f, t; return v }
	if from == "-" {
		return []jeanRule{mk(" - ", to+" ")}
	}
	return []jeanRule{
		mk(" "+from+" ", to+" "),
		mk(" "+from, to),
		mk(from+" ", to+" "),
		mk(from, to+" "),
	}
}
