package aidros

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	aidrosGuardDir      = "consolidation-avant"
	aidrosGuardCoverage = 0.6
)

type aidrosMemSnap map[string]string

func aidrosSnapMemory() aidrosMemSnap {
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	snap := aidrosMemSnap{}
	ents, _ := os.ReadDir(aidrosDir())
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !(n == aidrosProfileFile || n == aidrosLessonsFile || strings.HasPrefix(n, aidrosFichePrefix) && strings.HasSuffix(n, ".md")) {
			continue
		}
		if s, err := aidrosRead(n); err == nil {
			snap[n] = s
		}
	}
	id := time.Now().Format("20060102-150405")
	dir := filepath.Join(aidrosDir(), aidrosGuardDir, id)
	aidrosLastSnapID = id
	aidrosPruneSleepsLocked()
	if os.MkdirAll(dir, 0o755) == nil {
		for n, s := range snap {
			if out, err := encodeMemContent([]byte(s)); err == nil {
				_ = os.WriteFile(filepath.Join(dir, n), out, 0o600)
			}
		}
	}
	return snap
}

func jeanUnits(name, s string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "when: ") || t == "```" {
			continue
		}
		if len([]rune(t)) < 12 {
			continue
		}
		out = append(out, t)
	}
	return out
}

func jeanKeyTerms(line string) []string {
	if m := aidrosLineRe.FindStringSubmatch(line); m != nil {
		line = m[2]
	}
	if i := strings.Index(line, "] "); strings.HasPrefix(line, "- [lecon-") && i > 0 {
		line = line[i+2:]
	}
	var out []string
	for _, t := range uniqueTerms(foldSearch(line)) {
		if len([]rune(t)) >= 4 {
			out = append(out, t)
		}
	}
	return out
}

func aidrosGuardCheck(before aidrosMemSnap) []string {
	after := aidrosSnapCurrent()
	var all strings.Builder
	for _, s := range after {
		all.WriteString(foldSearch(s) + "\n")
	}
	hay := all.String()
	newFacts := map[string]bool{}
	for _, f := range parseAidrosProfile(after[aidrosProfileFile]) {
		newFacts[f.Key] = true
	}
	var restored []string
	for name, old := range before {
		cur := after[name]
		var lost []string
		for _, u := range jeanUnits(name, old) {
			if strings.Contains(cur, u) {
				continue
			}
			terms := jeanKeyTerms(u)
			if len(terms) == 0 {
				continue
			}
			found := 0
			for _, t := range terms {
				if strings.Contains(hay, t) {
					found++
				}
			}
			if float64(found)/float64(len(terms)) >= aidrosGuardCoverage {
				continue
			}
			if m := aidrosLineRe.FindStringSubmatch(u); m != nil && name == aidrosProfileFile && newFacts[m[1]] {
				continue
			}
			lost = append(lost, u)
		}
		if len(lost) == 0 {
			continue
		}
		switch {
		case name == aidrosProfileFile:
			for _, u := range lost {
				if m := aidrosLineRe.FindStringSubmatch(u); m != nil {
					if _, err := AidrosRemember(m[1], m[2]); err == nil {
						restored = append(restored, "profil "+m[1])
					}
				}
			}
		case name == aidrosLessonsFile:
			for _, u := range lost {
				text := strings.TrimPrefix(u, "- ")
				if i := strings.Index(text, "] "); strings.HasPrefix(text, "[lecon-") && i > 0 {
					text = text[i+2:]
				}
				if _, err := AidrosLesson(text, ""); err == nil {
					restored = append(restored, "leçon « "+clipRunes(text, 60)+" »")
				}
			}
		default:
			content := old
			if cur != "" {
				content = strings.TrimRight(cur, "\n") + "\n\n" + jeanRestoredHead + "\n"
				for _, u := range lost {
					if !strings.HasPrefix(u, "- ") && !startsWithDigitDot(u) {
						u = "- " + u
					}
					content += u + "\n"
				}
			}
			aidrosMu.Lock()
			err := aidrosWrite(name, content)
			aidrosMu.Unlock()
			if err == nil {
				restored = append(restored, "fiche "+strings.TrimSuffix(strings.TrimPrefix(name, aidrosFichePrefix), ".md"))
			}
		}
	}
	return restored
}

func aidrosSnapCurrent() aidrosMemSnap {
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	snap := aidrosMemSnap{}
	ents, _ := os.ReadDir(aidrosDir())
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !(n == aidrosProfileFile || n == aidrosLessonsFile || (strings.HasPrefix(n, aidrosFichePrefix) || strings.HasPrefix(n, aidrosArchivePrefix)) && strings.HasSuffix(n, ".md")) {
			continue
		}
		if s, err := aidrosRead(n); err == nil {
			snap[n] = s
		}
	}
	return snap
}

func aidrosGuardReport(restored []string) string {
	if len(restored) == 0 {
		return ""
	}
	return fmt.Sprintf("Garde-fou : %d élément(s) que la consolidation avait perdus, restaurés : %s", len(restored), strings.Join(restored, " · "))
}

const jeanRestoredHead = "## Restauré (à réintégrer)"

func startsWithDigitDot(s string) bool {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i > 0 && i < len(s) && s[i] == '.'
}
