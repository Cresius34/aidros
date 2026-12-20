package aidros

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	aidrosSleepV2Budget  = 110000
	aidrosSleepV2MaxIter = 60
	aidrosSleepNameSim   = 1
	aidrosSleepBodySim   = 0.5
)

type aidrosSleepCtxKey struct{}

func isAidrosSleepCtx(ctx context.Context) bool {
	v, _ := ctx.Value(aidrosSleepCtxKey{}).(bool)
	return v
}

func aidrosSleepTimeout() time.Duration {
	if aidrosSleepV1 {
		return 15 * time.Minute
	}
	return 40 * time.Minute
}

var aidrosSleepV1 = os.Getenv("AJEAN_JEAN_SLEEP_V1") != ""

var aidrosSleepNameStop = map[string]bool{"fiche": true, "jean": true, "aidros": true, "suivi": true, "etat": true, "lire": true, "note": true, "liste": true, "faire": true, "propre": true, "dernier": true, "envoi": true}

func aidrosNameWords(name string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Split(foldSearch(name), "-") {
		if len([]rune(w)) >= 4 && !aidrosSleepNameStop[w] {
			out[w] = true
		}
	}
	return out
}

func aidrosFicheGroups(fs []aidrosFiche) [][]aidrosFiche {
	n := len(fs)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	names := make([]map[string]bool, n)
	bodies := make([]map[string]bool, n)
	for i, f := range fs {
		names[i] = aidrosNameWords(f.Name)
		bodies[i] = aidrosWords(f.When + " " + f.Content)
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			shared := 0
			for w := range names[i] {
				if names[j][w] {
					shared++
				}
			}
			small, big := bodies[i], bodies[j]
			if len(small) > len(big) {
				small, big = big, small
			}
			if shared >= aidrosSleepNameSim || len(small) >= 20 && aidrosSimilar(small, big) >= aidrosSleepBodySim {
				parent[find(i)] = find(j)
			}
		}
	}
	byRoot := map[int][]aidrosFiche{}
	for i, f := range fs {
		byRoot[find(i)] = append(byRoot[find(i)], f)
	}
	var out [][]aidrosFiche
	for _, g := range byRoot {
		if len(g) >= 2 {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if len(out[a]) != len(out[b]) {
			return len(out[a]) < len(out[b])
		}
		return out[a][0].Name < out[b][0].Name
	})
	return out
}

func aidrosFicheLimit(current int) int {
	return min(max(aidrosFicheMaxChars, current), jeanMergeMaxChars)
}

func aidrosFicheLen(f aidrosFiche) int { return len([]rune(f.Content)) }

func aidrosSleepV2Fiches(b *strings.Builder, fs []aidrosFiche, usage map[string]*aidrosFicheUse) int {
	userLoc := loc(defaultTaskTZ())
	head := func(f aidrosFiche) string {
		changed := time.UnixMilli(f.ModTime).In(userLoc).Format("2006-01-02 15:04")
		return fmt.Sprintf("%s (when: %s) · changed %s · %s", f.Name, f.When, changed, aidrosFicheUsageLine(f.Name, usage))
	}
	total := 0
	for _, f := range fs {
		total += aidrosFicheLen(f)
	}
	if total <= aidrosConsolidateFullChars {
		b.WriteString("\n## FICHES (most recently changed first)\n")
		for _, f := range fs {
			fmt.Fprintf(b, "\n### fiche %s\n%s\n", head(f), f.Content)
		}
		return 0
	}
	full := map[string]bool{}
	budget := aidrosSleepV2Budget
	groups := 0
	var gb strings.Builder
	for _, g := range aidrosFicheGroups(fs) {
		size := 0
		for _, f := range g {
			size += aidrosFicheLen(f)
		}
		if size > budget {
			continue
		}
		budget -= size
		groups++
		var names []string
		for _, f := range g {
			names = append(names, f.Name)
		}
		fmt.Fprintf(&gb, "\n### GROUP %d: %s\n", groups, strings.Join(names, ", "))
		for _, f := range g {
			full[f.Name] = true
			fmt.Fprintf(&gb, "\n#### fiche %s\n%s\n", head(f), f.Content)
		}
	}
	if groups > 0 {
		b.WriteString("\n## FICHES THAT LOOK RELATED (given in full: deal with these FIRST)\n")
		b.WriteString(`Each group was matched by name or content; their full text is here, do not aidros_read them again. For each pair in a group, decide:
- SAME TASK (one is a step, an older version, a status log or a follow-up of the other; the user would ask for them the same way): MERGE. Pick the reference (the most complete fiche, or the one other fiches already point to), then ONE call: aidros_merge from=<other> into=<reference>. The server copies the other fiche in full as a new section and archives it: nothing is lost, the size limit is higher for a merge. Then, if the new section repeats lines of the reference, remove the repeats with aidros_patch. A pointer line is NOT a merge.
- NEIGHBOURS (different tasks that only share a topic or a tool): keep both. Remove from each what belongs to the other (keep it only where it belongs), at most one pointer line.
Key test: when one fiche's "when" already covers the other's request (a broad fiche "any request about X" and a narrow fiche about one part of X, one past run of X, or one status of X), they are the SAME TASK: the narrow one becomes a section of the broad one. Two fiches the user would reach with the same question must never coexist: future you would open the wrong one.
Expect at least one merge when two fiches describe the same thing; never merge neighbours.
`)
		b.WriteString(gb.String())
	}
	last, _ := aidrosMemTimes()
	var recent []string
	for _, f := range fs {
		if full[f.Name] || !time.UnixMilli(f.ModTime).After(last) || aidrosFicheLen(f) > budget {
			continue
		}
		if len(recent) == 0 {
			b.WriteString("\n## FICHES CHANGED SINCE THE LAST SLEEP (given in full)\n")
		}
		budget -= aidrosFicheLen(f)
		full[f.Name] = true
		recent = append(recent, f.Name)
		fmt.Fprintf(b, "\n### fiche %s\n%s\n", head(f), f.Content)
	}
	b.WriteString("\n## OTHER FICHES (index only, aidros_read to open)\n")
	for _, f := range fs {
		if !full[f.Name] {
			fmt.Fprintf(b, "- %s · %d chars\n", head(f), aidrosFicheLen(f))
		}
	}
	return groups
}

func aidrosSleepV2Prompt() string {
	p := aidrosConsolidatePrompt()
	extra := `
Also:
- Start with FICHES THAT LOOK RELATED when that section is there: it is where the duplicates are.
- A lesson that is only a fact about the user (a name, a date, a taste, with no mistake behind it): aidros_remember it in the profile, then aidros_forget that lesson.
- Take a line out only with aidros_forget or aidros_patch: a line that disappears any other way (a whole fiche rewritten without it) is put back by the memory guard.
- No dash as punctuation (a comma or a colon instead).`
	return strings.Replace(p, "\nRules: never invent anything;", extra+"\nRules: never invent anything;", 1)
}

func aidrosRollback(snap aidrosMemSnap) error {
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	dir := aidrosDir()
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() {
			continue
		}
		if strings.HasPrefix(n, aidrosFichePrefix) && strings.HasSuffix(n, ".md") {
			if _, ok := snap[n]; !ok {
				_ = os.Remove(filepath.Join(dir, n))
			}
		}
		if strings.HasPrefix(n, aidrosArchivePrefix) {
			orig := aidrosFichePrefix + strings.TrimPrefix(n, aidrosArchivePrefix)
			if _, ok := snap[orig]; ok {
				_ = os.Remove(filepath.Join(dir, n))
			}
		}
	}
	for n, s := range snap {
		out, err := encodeMemContent([]byte(s))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, n), out, 0o600); err != nil {
			return err
		}
	}
	return nil
}

const (
	jeanMergeMaxChars  = 32000
	aidrosMergeWhenMax = 400
)

func AidrosMerge(from, into string) (string, error) {
	from, into = normFicheName(from), normFicheName(into)
	if from == "" || into == "" || from == into {
		return "", fmt.Errorf("donne deux fiches différentes : from (absorbée) et into (référence)")
	}
	aidrosMu.Lock()
	src, err := aidrosRead(ficheFile(from))
	if err == nil && src == "" {
		err = fmt.Errorf("fiche « %s » introuvable", from)
	}
	dst, err2 := aidrosRead(ficheFile(into))
	if err == nil && err2 == nil && dst == "" {
		err2 = fmt.Errorf("fiche « %s » introuvable", into)
	}
	if err != nil || err2 != nil {
		aidrosMu.Unlock()
		if err != nil {
			return "", err
		}
		return "", err2
	}
	sf, df := parseFiche(from, src), parseFiche(into, dst)
	var body strings.Builder
	for _, l := range strings.Split(strings.TrimSpace(sf.Content), "\n") {
		if strings.HasPrefix(l, "#") {
			l = "#" + l
		}
		body.WriteString(l + "\n")
	}
	sec := "\n\n## " + strings.ReplaceAll(from, "-", " ") + " (ex-fiche " + from + ")\n"
	if sf.When != "" {
		sec += "_Quand : " + sf.When + "_\n\n"
	}
	df.Content = strings.TrimSpace(df.Content) + sec + strings.TrimSpace(body.String())
	if sf.When != "" && !strings.Contains(df.When, sf.When) {
		df.When = clipRunes(strings.TrimSpace(df.When)+" ; aussi : "+sf.When, aidrosMergeWhenMax)
	}
	if n := len([]rune(df.Content)); n > jeanMergeMaxChars {
		aidrosMu.Unlock()
		return "", fmt.Errorf("fusion trop longue (%d car., max %d) : resserre d'abord une des deux fiches", n, jeanMergeMaxChars)
	}
	err = aidrosWrite(ficheFile(into), "# "+into+"\nwhen: "+df.When+"\n\n"+df.Content+"\n")
	if err == nil {
		_ = aidrosAppendLocked("fiche", fmt.Sprintf("Fiche « %s » fusionnée dans « %s »", from, into))
	}
	aidrosMu.Unlock()
	if err != nil {
		return "", err
	}
	if err := aidrosArchiveFiche(from); err != nil {
		return "", err
	}
	return fmt.Sprintf("[ok] « %s » versée en entier dans « %s » (nouvelle section), puis archivée. Resserre la section avec aidros_patch si des lignes y répètent la fiche.", from, into), nil
}
