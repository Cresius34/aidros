package aidros

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	aidrosBriefDays  = 90
	aidrosBriefLines = 8
)

func aidrosRecurringErrors(all []aidrosEntry, now time.Time) string {
	since := now.AddDate(0, 0, -aidrosBriefDays)
	type agg struct {
		n   int
		fix string
		at  time.Time
	}
	by := map[string]*agg{}
	for _, e := range all {
		if e.Kind != aidrosFixKind || e.When.Before(since) {
			continue
		}
		f, ok := parseAidrosFix(e.Text)
		if !ok {
			continue
		}
		a := by[f.sig]
		if a == nil {
			a = &agg{}
			by[f.sig] = a
		}
		a.n++
		if e.When.After(a.at) {
			a.fix, a.at = f.fix, e.When
		}
	}
	var sigs []string
	for s, a := range by {
		if a.n >= 2 {
			sigs = append(sigs, s)
		}
	}
	sort.Slice(sigs, func(i, j int) bool { return by[sigs[i]].n > by[sigs[j]].n })
	var b strings.Builder
	for _, s := range sigs[:min(len(sigs), aidrosBriefLines)] {
		fmt.Fprintf(&b, "- %s (%d times) · last fix: %s\n", s, by[s].n, clipRunes(squashSpaces(by[s].fix), 200))
	}
	return b.String()
}

func aidrosBriefSections() string {
	all := aidrosJournalAll()
	now := time.Now()
	var b strings.Builder
	if s := aidrosRecurringErrors(all, now); s != "" {
		b.WriteString("\n## ERRORS MET AGAIN AND AGAIN (last 90 days)\n" + s)
	}
	return b.String()
}
