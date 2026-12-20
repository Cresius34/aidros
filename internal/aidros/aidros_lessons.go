package aidros

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	aidrosLessonsFile     = "lessons.md"
	aidrosLessonsSeqFile  = "lessons-seq.txt"
	aidrosLessonsMaxChars = 2500
	aidrosLessonMaxChars  = 300
	aidrosPitfallsHead    = "## Pièges"
)

type aidrosLessonT struct {
	N    int
	Text string
}

func parseAidrosLessons(s string) []aidrosLessonT {
	var out []aidrosLessonT
	next := 1
	for _, l := range strings.Split(s, "\n") {
		t, ok := strings.CutPrefix(strings.TrimRight(l, "\r"), "- ")
		if !ok || strings.TrimSpace(t) == "" {
			continue
		}
		n := 0
		if rest, ok := strings.CutPrefix(t, "[lecon-"); ok {
			if i := strings.Index(rest, "] "); i > 0 {
				if v, err := strconv.Atoi(rest[:i]); err == nil && v > 0 {
					n, t = v, rest[i+2:]
				}
			}
		}
		if n == 0 {
			n = next
		}
		if n >= next {
			next = n + 1
		}
		out = append(out, aidrosLessonT{n, strings.TrimSpace(t)})
	}
	return out
}

func renderAidrosLessons(ls []aidrosLessonT) string {
	var b strings.Builder
	b.WriteString("# Leçons de " + nomDeLAssistant + "\n\n")
	for _, l := range ls {
		fmt.Fprintf(&b, "- [lecon-%d] %s\n", l.N, l.Text)
	}
	return b.String()
}

func aidrosLessons() ([]aidrosLessonT, error) {
	s, err := aidrosRead(aidrosLessonsFile)
	if err != nil {
		return nil, err
	}
	return parseAidrosLessons(s), nil
}

func AidrosLesson(text, fiche string) (string, error) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return "", fmt.Errorf("leçon vide")
	}
	if n := len([]rune(text)); n > aidrosLessonMaxChars {
		return "", fmt.Errorf("leçon trop longue (%d car., max %d) : une phrase, la règle à suivre et pourquoi", n, aidrosLessonMaxChars)
	}
	if strings.TrimSpace(fiche) != "" {
		name := normFicheName(fiche)
		if msg := aidrosCheckPitfall(name, text); msg != "" {
			return msg, nil
		}
		return jeanFicheAddPitfall(name, text)
	}
	if d := aidrosDupInFiches(text); d != "" {
		return fmt.Sprintf("[ok] déjà dit dans la fiche « %s » : rien ajouté", d), nil
	}
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	ls, err := aidrosLessons()
	if err != nil {
		return "", err
	}
	next := 1
	if s, _ := aidrosRead(aidrosLessonsSeqFile); s != "" {
		next, _ = strconv.Atoi(strings.TrimSpace(s))
	}
	for _, l := range ls {
		if foldSearch(l.Text) == foldSearch(text) {
			return fmt.Sprintf("[ok] leçon déjà connue (lecon-%d)", l.N), nil
		}
		if l.N >= next {
			next = l.N + 1
		}
	}
	if next < 1 {
		next = 1
	}
	all := append(ls, aidrosLessonT{next, text})
	if len(renderAidrosLessons(all)) > aidrosLessonsMaxChars {
		return "", fmt.Errorf("leçons pleines (%d car. max). Fusionne deux leçons proches (aidros_forget lecon-N puis une seule aidros_lesson qui les résume) ou oublie la moins utile. Leçons :\n%s",
			aidrosLessonsMaxChars, numberedLessons(ls))
	}
	if err := aidrosWrite(aidrosLessonsFile, renderAidrosLessons(all)); err != nil {
		return "", err
	}
	_ = aidrosWrite(aidrosLessonsSeqFile, strconv.Itoa(next+1))
	_ = aidrosAppendLocked("lecon", text)
	return fmt.Sprintf("[ok] leçon retenue (lecon-%d)", next), nil
}

func numberedLessons(ls []aidrosLessonT) string {
	var b strings.Builder
	for _, l := range ls {
		fmt.Fprintf(&b, "lecon-%d: %s\n", l.N, l.Text)
	}
	return strings.TrimRight(b.String(), "\n")
}

func aidrosForgetLesson(key string) (string, bool, error) {
	k, isLesson := strings.ToLower(strings.TrimSpace(key)), false
	for _, p := range []string{"lecon-", "leçon-", "lecon ", "leçon "} {
		if rest, ok := strings.CutPrefix(k, p); ok {
			k, isLesson = rest, true
			break
		}
	}
	if !isLesson {
		return "", false, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(k))
	if err != nil {
		return "", true, fmt.Errorf("« %s » : une leçon s'oublie par son numéro, ex. lecon-3", key)
	}
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	ls, err := aidrosLessons()
	if err != nil {
		return "", true, err
	}
	for i, l := range ls {
		if l.N != n {
			continue
		}
		ls = append(ls[:i], ls[i+1:]...)
		if err := aidrosWrite(aidrosLessonsFile, renderAidrosLessons(ls)); err != nil {
			return "", true, err
		}
		_ = aidrosAppendLocked("lecon", "Leçon retirée : "+l.Text)
		return fmt.Sprintf("[ok] lecon-%d retirée", n), true, nil
	}
	return "", true, fmt.Errorf("lecon-%d n'existe pas. Leçons :\n%s", n, numberedLessons(ls))
}

func aidrosLessonsBlock() string {
	ls, err := aidrosLessons()
	if err != nil || len(ls) == 0 {
		return ""
	}
	return "\nLessons you learned (follow them; edit with aidros_lesson / aidros_forget lecon-N):\n" + numberedLessons(ls) + "\n"
}

func jeanFicheAddPitfall(name, text string) (string, error) {
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	s, err := aidrosRead(ficheFile(name))
	if err != nil {
		return "", err
	}
	if s == "" {
		return "", fmt.Errorf("fiche « %s » introuvable (sans fiche, la leçon est générale : omets 'fiche')", name)
	}
	f := parseFiche(name, s)
	if strings.Contains(foldSearch(f.Content), foldSearch(text)) {
		return "[ok] piège déjà noté dans la fiche", nil
	}
	if i := strings.Index(f.Content, aidrosPitfallsHead); i >= 0 {
		rest := f.Content[i+len(aidrosPitfallsHead):]
		end := len(f.Content)
		if j := strings.Index(rest, "\n## "); j >= 0 {
			end = i + len(aidrosPitfallsHead) + j
		}
		f.Content = strings.TrimRight(f.Content[:end], "\n") + "\n- " + text + "\n" + f.Content[end:]
	} else {
		f.Content += "\n\n" + aidrosPitfallsHead + "\n- " + text
	}
	if n := len([]rune(f.Content)); n > aidrosFicheMaxChars {
		return "", fmt.Errorf("fiche « %s » pleine : raccourcis-la (aidros_patch) avant d'ajouter un piège", name)
	}
	if err := aidrosWrite(ficheFile(name), "# "+name+"\nwhen: "+f.When+"\n\n"+strings.TrimSpace(f.Content)+"\n"); err != nil {
		return "", err
	}
	_ = aidrosAppendLocked("lecon", fmt.Sprintf("Fiche « %s », piège ajouté : %s", name, text))
	return fmt.Sprintf("[ok] piège ajouté à la fiche « %s »", name), nil
}

func AidrosPatch(name, old, repl string) (string, error) {
	name = normFicheName(name)
	if old == "" {
		return "", fmt.Errorf("'old' vide : donne le passage exact à remplacer (pour ajouter un piège : aidros_lesson avec fiche)")
	}
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	s, err := aidrosRead(ficheFile(name))
	if err != nil {
		return "", err
	}
	if s == "" {
		return "", fmt.Errorf("fiche « %s » introuvable", name)
	}
	f := parseFiche(name, s)
	limit := aidrosFicheLimit(len([]rune(f.Content)))
	switch n := strings.Count(f.Content, old); {
	case n == 0:
		return "", fmt.Errorf("passage introuvable dans « %s » : aidros_read la fiche et recopie-le exactement", name)
	case n > 1:
		return "", fmt.Errorf("passage présent %d fois dans « %s » : allonge 'old' pour qu'il soit unique", n, name)
	}
	f.Content = strings.TrimSpace(strings.Replace(f.Content, old, repl, 1))
	if n := len([]rune(f.Content)); n > limit {
		return "", fmt.Errorf("fiche trop longue après modification (%d car., max %d)", n, limit)
	}
	if err := aidrosWrite(ficheFile(name), "# "+name+"\nwhen: "+f.When+"\n\n"+f.Content+"\n"); err != nil {
		return "", err
	}
	_ = aidrosAppendLocked("fiche", fmt.Sprintf("Fiche « %s » retouchée", name))
	return fmt.Sprintf("[ok] fiche « %s » modifiée", name), nil
}
