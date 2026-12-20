package aidros

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

const (
	aidrosArchivePrefix    = "archive-fiche-"
	aidrosUsageFile        = "usage-fiches.json"
	aidrosFicheIndexBudget = 3000
)

type aidrosFicheUse struct {
	N         int   `json:"n"`
	Last      int64 `json:"last"`
	Corrected int   `json:"corrected,omitempty"`
}

func archiveFile(name string) string { return aidrosArchivePrefix + name + ".md" }

func aidrosUsageLocked() map[string]*aidrosFicheUse {
	u := map[string]*aidrosFicheUse{}
	if s, err := aidrosRead(aidrosUsageFile); err == nil && s != "" {
		_ = json.Unmarshal([]byte(s), &u)
	}
	return u
}

func aidrosNoteFicheUse(name string) {
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	u := aidrosUsageLocked()
	e := u[name]
	if e == nil {
		e = &aidrosFicheUse{}
		u[name] = e
	}
	e.N++
	e.Last = time.Now().UnixMilli()
	if raw, err := json.Marshal(u); err == nil {
		_ = aidrosWrite(aidrosUsageFile, string(raw))
	}
}

func JeanRead(name string) (string, error) { return aidrosReadOpt(name, false) }

func aidrosReadSilent(name string) (string, error) { return aidrosReadOpt(name, true) }

func aidrosReadOpt(name string, silent bool) (string, error) {
	name = normFicheName(name)
	aidrosMu.Lock()
	s, err := aidrosRead(ficheFile(name))
	revived := false
	if err == nil && s == "" && !silent {
		if a, aerr := aidrosRead(archiveFile(name)); aerr == nil && a != "" {
			if os.Rename(filepath.Join(aidrosDir(), archiveFile(name)), filepath.Join(aidrosDir(), ficheFile(name))) == nil {
				s, revived = a, true
				aidrosMemDirty.Store(true)
				_ = aidrosAppendLocked("fiche", fmt.Sprintf("Fiche « %s » ressortie des archives", name))
			}
		}
	}
	aidrosMu.Unlock()
	if err != nil {
		return "", err
	}
	if s == "" {
		var names []string
		for _, f := range aidrosFiches(false) {
			names = append(names, f.Name)
		}
		if len(names) == 0 {
			return "", fmt.Errorf("fiche « %s » introuvable : aucune fiche enregistrée", name)
		}
		return "", fmt.Errorf("fiche « %s » introuvable (aidros_search peut la retrouver sous un autre nom). Fiches : %s", name, strings.Join(names, ", "))
	}
	if !silent {
		aidrosNoteFicheUse(name)
	}
	f := parseFiche(name, s)
	out := "# " + f.Name + "\n(when: " + f.When + ")\n\n" + f.Content
	if revived {
		out = "(this fiche was archived as unused; it is back in your list now)\n" + out
	}
	return out, nil
}

func aidrosArchiveFiche(name string) error {
	name = normFicheName(name)
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	p := filepath.Join(aidrosDir(), ficheFile(name))
	if _, err := os.Stat(p); err != nil {
		return fmt.Errorf("fiche « %s » introuvable", name)
	}
	if err := os.Rename(p, filepath.Join(aidrosDir(), archiveFile(name))); err != nil {
		return err
	}
	_ = os.Remove(p + ".bak")
	aidrosMemDirty.Store(true)
	_ = aidrosAppendLocked("fiche", fmt.Sprintf("Fiche « %s » archivée (plus utilisée)", name))
	return nil
}

func aidrosArchivedFiches() []aidrosFiche {
	ents, _ := os.ReadDir(aidrosDir())
	var out []aidrosFiche
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasPrefix(n, aidrosArchivePrefix) || !strings.HasSuffix(n, ".md") {
			continue
		}
		if s, err := aidrosRead(n); err == nil {
			out = append(out, parseFiche(strings.TrimSuffix(strings.TrimPrefix(n, aidrosArchivePrefix), ".md"), s))
		}
	}
	return out
}

func jeanFicheScore(f aidrosFiche, u *aidrosFicheUse) int64 {
	last := f.ModTime
	n := 0
	if u != nil {
		n = u.N
		if u.Last > last {
			last = u.Last
		}
	}
	bonus := int64(n)
	if bonus > 30 {
		bonus = 30
	}
	return last + bonus*24*3600*1000
}

func aidrosFicheIndex() string {
	fs := aidrosFiches(false)
	if len(fs) == 0 {
		return ""
	}
	aidrosMu.Lock()
	u := aidrosUsageLocked()
	aidrosMu.Unlock()
	sort.SliceStable(fs, func(i, j int) bool {
		return jeanFicheScore(fs[i], u[fs[i].Name]) > jeanFicheScore(fs[j], u[fs[j].Name])
	})
	var b strings.Builder
	b.WriteString("\nYour fiches (procedures, how-tos, guides): when one matches the request, aidros_read it FIRST and follow it.\n")
	used := 0
	for i, f := range fs {
		line := "- " + f.Name + ": " + f.When + "\n"
		if used+len(line) > aidrosFicheIndexBudget || i >= aidrosFicheIndexLimit {
			fmt.Fprintf(&b, "(+%d less used fiches not listed: aidros_search finds them)\n", len(fs)-i)
			break
		}
		b.WriteString(line)
		used += len(line)
	}
	return b.String()
}

func aidrosFicheHits(terms []string) []string {
	var out []string
	match := func(f aidrosFiche) bool {
		hay := foldSearch(f.Name + " " + f.When + " " + f.Content)
		matched := 0
		for _, t := range terms {
			if strings.Contains(hay, t) {
				matched++
			}
		}
		return matched > 0 && matched*2 >= len(terms)
	}
	for _, f := range aidrosFiches(true) {
		if match(f) {
			out = append(out, "- [fiche] "+f.Name+": "+f.When+" (aidros_read to open)")
		}
	}
	for _, f := range aidrosArchivedFiches() {
		if match(f) {
			out = append(out, "- [fiche archivée] "+f.Name+": "+f.When+" (aidros_read brings it back)")
		}
	}
	return out
}

func aidrosFicheUsageLine(name string, u map[string]*aidrosFicheUse) string {
	e := u[name]
	if e == nil || e.N == 0 {
		return "never opened"
	}
	days := int(time.Since(time.UnixMilli(e.Last)).Hours() / 24)
	line := fmt.Sprintf("opened %d times, last %d days ago", e.N, days)
	if e.Corrected > 0 {
		line += fmt.Sprintf(", the user corrected you %d times right after following it (check it carefully)", e.Corrected)
	}
	return line
}

func aidrosFichesRead(extra []Message) []string {
	var out []string
	for _, m := range extra {
		for _, tc := range m.ToolCalls {
			n, a := toolCallLegacy(tc)
			if n != "aidros_read" {
				continue
			}
			if name := str(a["name"]); name != "" {
				out = append(out, normFicheName(name))
			}
		}
	}
	return out
}

func aidrosNoteFicheCorrected(names []string) {
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	u := aidrosUsageLocked()
	for _, n := range names {
		e := u[n]
		if e == nil {
			e = &aidrosFicheUse{}
			u[n] = e
		}
		e.Corrected++
	}
	if raw, err := json.Marshal(u); err == nil {
		_ = aidrosWrite(aidrosUsageFile, string(raw))
	}
}

func aidrosToolCallCount(extra []Message) int {
	n := 0
	for _, m := range extra {
		n += len(m.ToolCalls)
	}
	return n
}

func aidrosSimilarFiche(name, when string) (aidrosFiche, bool) {
	fs := aidrosFiches(false)
	terms := func(s string) map[string]bool {
		m := map[string]bool{}
		words := strings.FieldsFunc(foldSearch(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		for _, t := range words {
			if len([]rune(t)) >= 4 {
				m[t] = true
			}
		}
		return m
	}
	df := map[string]int{}
	sets := make([]map[string]bool, len(fs))
	for i, f := range fs {
		sets[i] = terms(f.Name + " " + f.When)
		for t := range sets[i] {
			df[t]++
		}
	}
	common := func(t string) bool { return len(fs) >= 3 && df[t]*2 > len(fs) }
	mine := terms(name + " " + when)
	for i, f := range fs {
		if f.Name == name {
			continue
		}
		shared, a, b := 0, 0, 0
		for t := range mine {
			if common(t) {
				continue
			}
			a++
			if sets[i][t] {
				shared++
			}
		}
		for t := range sets[i] {
			if !common(t) {
				b++
			}
		}
		if lo := min(a, b); lo >= 2 && float64(shared)/float64(lo) >= 0.6 {
			return f, true
		}
	}
	return aidrosFiche{}, false
}
