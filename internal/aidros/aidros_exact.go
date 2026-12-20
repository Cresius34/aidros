package aidros

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const (
	aidrosRRFK       = 60
	aidrosExactBonus = 1.0 / aidrosRRFK
)

var (
	jeanMeasureRe = regexp.MustCompile(`^\d+(?:[.,]\d+)?\p{L}{1,4}\d{0,2}$`)
	aidrosHexRe   = regexp.MustCompile(`^0[xX][0-9a-fA-F]{2,}$`)
)

func aidrosExactTokens(q string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(q, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("\"'`«»“”‘’()[]{}<>,;!?", r)
	}) {
		w = strings.TrimRight(w, ".:")
		if f := foldSearch(w); aidrosExactToken(w) && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

func aidrosExactToken(w string) bool {
	if len([]rune(w)) < 4 {
		return false
	}
	if aidrosHexRe.MatchString(w) {
		return true
	}
	if jeanMeasureRe.MatchString(w) {
		return false
	}
	letters, upper, digits, marks := 0, 0, 0, 0
	for _, r := range w {
		switch {
		case unicode.IsDigit(r):
			digits++
		case unicode.IsLetter(r):
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
		case strings.ContainsRune("._/\\", r):
			marks++
		}
	}
	switch {
	case letters > 0 && (digits > 0 || marks > 0):
		return true
	case letters == 0 && digits > 0 && strings.Count(w, ".") >= 2:
		return true
	}
	return letters >= 5 && upper == letters
}

func jeanExactHits(text string, exact []string) int {
	if len(exact) == 0 {
		return 0
	}
	f, n := foldSearch(text), 0
	for _, t := range exact {
		if strings.Contains(f, t) {
			n++
		}
	}
	return n
}

func aidrosFuse(all []aidrosEntry, rankings [][]int, exact []string, keep func(i, exactHits int) bool) []int {
	score := map[int]float64{}
	for _, r := range rankings {
		for k, i := range r {
			score[i] += 1 / float64(aidrosRRFK+k+1)
		}
	}
	hits := map[int]int{}
	if len(exact) > 0 {
		for i, e := range all {
			if n := jeanExactHits(e.Text, exact); n > 0 {
				hits[i] = n
				score[i] += aidrosExactBonus * float64(n)
			}
		}
	}
	var out []int
	for i := range score {
		if keep(i, hits[i]) {
			out = append(out, i)
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if sa, sb := score[out[a]], score[out[b]]; sa != sb {
			return sa > sb
		}
		return out[a] > out[b]
	})
	return out
}
