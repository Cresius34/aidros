package aidros

// aidros_fiche_life.go — la vie des fiches : ce qui garde la mémoire de Jean
// propre et son contexte léger, à vie, sans que personne n'ait à trier.
//
//   - USAGE : chaque ouverture d'une fiche est comptée (usage-fiches.json). C'est
//     ce qui distingue ce qui sert de ce qui dort.
//   - INDEX BORNÉ : la liste injectée en tête de conversation a un budget fixe
//     en caractères. Les fiches qui servent passent devant ; les autres restent
//     trouvables par jean_search. Mille fiches coûtent autant qu'une trentaine.
//   - ARCHIVE : oublier une fiche (jean_forget, typiquement à la consolidation)
//     l'archive au lieu de l'effacer : elle sort de la liste, jean_search la
//     trouve encore, et la rouvrir la ramène d'elle-même. Rien ne se perd, et
//     ce qui ne sert plus ne fait plus de bruit.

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
	aidrosFicheIndexBudget = 3000 // caractères de liste injectée (~750 tokens), à vie
)

type aidrosFicheUse struct {
	N         int   `json:"n"`
	Last      int64 `json:"last"`                // epoch ms de la dernière ouverture
	Corrected int   `json:"corrected,omitempty"` // corrections reçues juste après l'avoir suivie
}

func archiveFile(name string) string { return aidrosArchivePrefix + name + ".md" }

// jeanUsage lit les compteurs (jeanMu tenu).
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

// JeanRead renvoie une fiche entière. Une fiche archivée qu'on rouvre revient
// dans la liste : si on en a de nouveau besoin, c'est qu'elle sert.
func JeanRead(name string) (string, error) { return aidrosReadOpt(name, false) }

// jeanReadSilent : lecture pendant une révision ou un ménage. Elle ne compte
// pas comme un usage (les compteurs décident des fiches à archiver ; vu en
// test, le ménage gonflait le compteur de chaque fiche qu'il relisait) et ne
// ressort pas une fiche des archives.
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

// jeanArchiveFiche sort une fiche de la liste sans la perdre.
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

// jeanArchivedFiches : les fiches archivées, contenu compris.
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

// jeanFicheScore : ordre de la liste injectée. La dernière fois qu'une fiche a
// servi (ou a été écrite), plus un bonus pour celles qui servent souvent.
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
	return last + bonus*24*3600*1000 // une ouverture ≈ un jour d'avance
}

// jeanFicheIndex : la liste injectée dans le bloc Jean memory, à budget fixe.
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

// jeanFicheHits : fiches (archivées comprises) qui contiennent au moins la
// moitié des termes (pour jean_search).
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
		// Au moins la moitié des mots : une requête bavarde ne doit pas tout rater.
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

// jeanFicheUsageLine : usage d'une fiche, lisible par le modèle (consolidation).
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

// jeanFichesRead : fiches ouvertes (jean_read) pendant un tour.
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

// jeanNoteFicheCorrected : ces fiches ont été suivies juste avant une correction.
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

// jeanToolCallCount : nombre d'appels d'outils d'un tour.
func aidrosToolCallCount(extra []Message) int {
	n := 0
	for _, m := range extra {
		n += len(m.ToolCalls)
	}
	return n
}

// jeanSimilarFiche : une fiche existante qui couvre déjà la même demande ?
// Compare les mots importants du nom et du « quand ». Les mots présents dans
// la plupart des fiches (« quand », « demande », le prénom de l'utilisateur…)
// ne comptent pas : ils ne distinguent rien.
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
