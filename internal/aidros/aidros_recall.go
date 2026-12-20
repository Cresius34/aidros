package aidros

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	aidrosRecallFicheChars  = 2500
	aidrosRecallPast        = 2
	aidrosRecallPastChars   = 250
	aidrosRecallFicheFloor  = 0.30
	aidrosRecallFollowFloor = 0.45
	aidrosRecallPastFloor   = 0.32
	aidrosRecallBand        = 0.10
	aidrosRecallSame        = 0.92
	aidrosRecallFileFloor   = aidrosRecallPastFloor
	aidrosRecallFiles       = 2
	aidrosRecallWait        = 3 * time.Second
	aidrosRecallMark        = "\n\n[Recalled from memory for this message"
)

var jeanRecalled struct {
	mu    sync.Mutex
	names []string
}

func aidrosTakeRecalled() []string {
	jeanRecalled.mu.Lock()
	defer jeanRecalled.mu.Unlock()
	n := jeanRecalled.names
	jeanRecalled.names = nil
	return n
}

var jeanFicheVecs = struct {
	sync.Mutex
	m map[string][]float32
}{m: map[string][]float32{}}

func aidrosFichePurpose(f aidrosFiche) string { return "title: " + f.Name + " | text: " + f.When }

const jeanCarryMark = "[Before the pause, the last exchange was. "

func aidrosCarryNote(old []Message) string {
	user := clipRunes(squashSpaces(aidrosTurnUserText(old)), 300)
	if user == "" {
		return ""
	}
	answer := ""
	for i := len(old) - 1; i >= 0; i-- {
		if old[i].Role == "assistant" {
			if t := strings.TrimSpace(msgText(old[i])); t != "" && t != "null" {
				answer = clipRunes(squashSpaces(t), 300)
				break
			}
		}
		if old[i].Role == "user" && !aidrosHarnessUserMsg(lastUserText(old[i:i+1])) {
			break
		}
	}
	note := jeanCarryMark + "User: " + user
	if answer != "" {
		note += " | " + nomDeLAssistant + ": " + answer
	}
	return note + "]\n"
}

func aidrosStripCarry(s string) string {
	if strings.HasPrefix(s, jeanCarryMark) {
		if i := strings.Index(s, "]\n"); i > 0 {
			return s[i+2:]
		}
	}
	return s
}

func aidrosContextSince(log []LogEvent, fresh bool) time.Time {
	if fresh || len(log) == 0 {
		return time.Now()
	}
	for i := len(log) - 1; i >= 0; i-- {
		if _, ok := log[i].Delta["ctx_cleared"]; ok {
			return time.UnixMilli(log[i].TS)
		}
	}
	return time.UnixMilli(log[0].TS)
}

func aidrosRecallFor(text string, since time.Time) string {
	jeanRecalled.mu.Lock()
	jeanRecalled.names = nil
	jeanRecalled.mu.Unlock()
	clean := aidrosCleanUserText(text)
	if len(strings.Fields(clean)) < 3 {
		return ""
	}
	terms := aidrosSearchTerms(clean)
	exact := aidrosExactTokens(clean)
	from := since.Truncate(time.Minute)
	fiches := aidrosFiches(true)
	aidrosMu.Lock()
	var past []aidrosEntry
	for _, e := range aidrosJournalAll() {
		switch e.Kind {
		case "echange", "note", aidrosFixKind:
			if e.When.Before(from) {
				past = append(past, e)
			}
		}
	}
	aidrosMu.Unlock()

	var top []aidrosFiche
	var topCos float32
	var order []int
	var vecs map[string][]float32
	var files []aidrosFileHit
	meaning := false
	if aidrosEmbedEnabled() {
		ctx, cancel := context.WithTimeout(context.Background(), aidrosRecallWait)
		vs, err := aidrosEmbed(ctx, []string{aidrosEmbedQueryText(clean)})
		cancel()
		if err == nil {
			q := vs[0]
			files = aidrosFileHits(q, aidrosRecallFileFloor, aidrosRecallBand, aidrosRecallFiles)
			top, topCos, meaning = jeanFichesByMeaning(q, fiches)
			vecs = aidrosJournalVecs()
			cos := make([]float32, len(past))
			var near []int
			best := float32(0)
			for i, e := range past {
				if v, ok := vecs[e.ID]; ok {
					cos[i] = dotVec(q, v)
					best = max(best, cos[i])
				} else {
					cos[i] = -1
				}
			}
			for i, c := range cos {
				if c >= aidrosRecallPastFloor && c >= best-aidrosRecallBand {
					near = append(near, i)
				}
			}
			sort.SliceStable(near, func(a, b int) bool { return cos[near[a]] > cos[near[b]] })
			in := map[int]bool{}
			for _, i := range near {
				in[i] = true
			}
			var unindexed []int
			for i, c := range cos {
				if c < 0 {
					unindexed = append(unindexed, i)
				}
			}
			order = aidrosFuse(past, [][]int{near, jeanRecallByWords(terms, past, unindexed)}, exact, func(i, n int) bool {
				return in[i] || n > 0 || cos[i] < 0 && jeanRecallCovers(terms, past[i].Text)
			})
		}
	}
	if !meaning {
		every := make([]int, len(past))
		for i := range every {
			every[i] = i
		}
		order = aidrosFuse(past, [][]int{jeanRecallByWords(terms, past, every)}, exact, func(i, n int) bool {
			return n > 0 || jeanRecallCovers(terms, past[i].Text)
		})
		top = jeanFichesByWords(terms, fiches)
	}

	var b strings.Builder
	var followed []string
	if len(top) > 0 {
		f := top[0]
		if !meaning || topCos >= aidrosRecallFollowFloor {
			content := f.Content
			if len([]rune(content)) > aidrosRecallFicheChars {
				content = string([]rune(content)[:aidrosRecallFicheChars]) + "\n[… fiche coupée ici : aidros_read " + f.Name + " pour la suite]"
			}
			fmt.Fprintf(&b, "Fiche %s (when: %s):\n%s\n", f.Name, f.When, content)
			followed = []string{f.Name}
		} else {
			fmt.Fprintf(&b, "Maybe relevant: fiche %s (when: %s), aidros_read to open.\n", f.Name, f.When)
		}
	}
	var shown []int
	for _, i := range order {
		if len(shown) >= aidrosRecallPast {
			break
		}
		if !jeanRecallSameAs(past, vecs, i, shown) {
			shown = append(shown, i)
		}
	}
	sort.SliceStable(shown, func(a, b int) bool { return past[shown[a]].When.After(past[shown[b]].When) })
	userLoc := loc(defaultTaskTZ())
	for k, i := range shown {
		if k == 0 {
			b.WriteString("From your journal (newest first; an older line that disagrees with a newer one, your profile or your lessons is outdated):\n")
		}
		e := past[i]
		fmt.Fprintf(&b, "- [%s · %s] %s\n", e.When.In(userLoc).Format("2006-01-02"), e.Kind, clipRunes(squashSpaces(e.Text), aidrosRecallPastChars))
	}
	if len(files) > 0 {
		b.WriteString("From your files (paths in your workspace):\n" + aidrosFormatFileHits(files, aidrosRecallPastChars))
	}
	if b.Len() == 0 {
		return ""
	}
	jeanRecalled.mu.Lock()
	jeanRecalled.names = followed
	jeanRecalled.mu.Unlock()
	return aidrosRecallMark + ". Follow the fiche if it fits the request; ignore what does not apply.]\n" + strings.TrimRight(b.String(), "\n")
}

func jeanFichesByMeaning(q []float32, fiches []aidrosFiche) (_ []aidrosFiche, top float32, ok bool) {
	jeanFicheVecs.Lock()
	defer jeanFicheVecs.Unlock()
	var missing []string
	for _, f := range fiches {
		if p := aidrosFichePurpose(f); jeanFicheVecs.m[p] == nil {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), aidrosRecallWait)
		vs, err := aidrosEmbed(ctx, missing)
		cancel()
		if err != nil {
			return nil, 0, false
		}
		k := 0
		for _, f := range fiches {
			if p := aidrosFichePurpose(f); jeanFicheVecs.m[p] == nil {
				jeanFicheVecs.m[p] = vs[k]
				k++
			}
		}
	}
	cos := map[string]float32{}
	var out []aidrosFiche
	for _, f := range fiches {
		if v := jeanFicheVecs.m[aidrosFichePurpose(f)]; v != nil {
			if c := dotVec(q, v); c >= aidrosRecallFicheFloor {
				cos[f.Name] = c
				out = append(out, f)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return cos[out[i].Name] > cos[out[j].Name] })
	if len(out) > 0 {
		top = cos[out[0].Name]
	}
	for k, f := range out {
		if cos[f.Name] < top-aidrosRecallBand {
			return out[:k], top, true
		}
	}
	return out, top, true
}

func jeanRecallNeed(terms []string) int { return max(2, (len(terms)+2)/3) }

func aidrosRecallCount(terms []string, text string) int {
	f, n := foldSearch(text), 0
	for _, t := range terms {
		if strings.Contains(f, t) {
			n++
		}
	}
	return n
}

func jeanRecallCovers(terms []string, text string) bool {
	return len(terms) > 0 && aidrosRecallCount(terms, text) >= jeanRecallNeed(terms)
}

func jeanRecallByWords(terms []string, past []aidrosEntry, idx []int) []int {
	var out []int
	for _, i := range idx {
		if jeanRecallCovers(terms, past[i].Text) {
			out = append(out, i)
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		return aidrosRecallCount(terms, past[out[a]].Text) > aidrosRecallCount(terms, past[out[b]].Text)
	})
	return out
}

func jeanFichesByWords(terms []string, fiches []aidrosFiche) []aidrosFiche {
	if len(terms) == 0 {
		return nil
	}
	need := jeanRecallNeed(terms)
	score := map[string]int{}
	var out []aidrosFiche
	for _, f := range fiches {
		purpose := aidrosRecallCount(terms, f.Name+" "+f.When)
		if all := aidrosRecallCount(terms, f.Name+" "+f.When+" "+f.Content); purpose > 0 && all >= need {
			score[f.Name] = all + 2*purpose
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return score[out[i].Name] > score[out[j].Name] })
	return out
}

func jeanRecallSameAs(past []aidrosEntry, vecs map[string][]float32, i int, chosen []int) bool {
	for _, j := range chosen {
		a, b := vecs[past[i].ID], vecs[past[j].ID]
		if a != nil && b != nil {
			if dotVec(a, b) > aidrosRecallSame {
				return true
			}
			continue
		}
		if foldSearch(squashSpaces(past[i].Text)) == foldSearch(squashSpaces(past[j].Text)) {
			return true
		}
	}
	return false
}
