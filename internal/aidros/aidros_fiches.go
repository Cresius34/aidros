package aidros

// aidros_fiches.go — 3ᵉ rangement de la mémoire de Jean : les FICHES (procédures,
// recettes, notices, guides de style…). Même principe que les skills : le NOM et
// une ligne « quand s'en servir » sont toujours sous les yeux de Jean (quelques
// tokens par fiche, dans le bloc Jean memory) ; le CONTENU, lui, n'entre dans le
// contexte que quand Jean l'ouvre avec jean_read. Un petit modèle oublie souvent
// de chercher : voir que la fiche existe est ce qui lui fait penser à l'ouvrir.
//
// Une fiche = <dossier du mode>/fiche-<nom>.md, soit memory/_aidros aujourd'hui
// et memory/_jean sur un poste qui n'a pas encore basculé (à plat, comme le
// reste : chiffrement
// et sauvegarde la prennent en charge). Format :
//
//	# <nom>
//	when: <quand s'en servir>
//
//	<contenu>

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	aidrosFichePrefix     = "fiche-"
	aidrosFicheMaxChars   = 20000
	aidrosFicheWhenMax    = 160
	aidrosFicheIndexLimit = 100 // au-delà, l'index n'affiche que les plus récentes (le reste par aidros_search)
)

var aidrosFicheNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)

type aidrosFiche struct {
	Name, When, Content string
	ModTime             int64 // epoch ms
}

// normFicheName : « Déployer AJEAN » → « deployer-aidros ».
func normFicheName(n string) string {
	n = foldSearch(n)
	var b strings.Builder
	dash := false
	for _, r := range n {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func ficheFile(name string) string { return aidrosFichePrefix + name + ".md" }

func parseFiche(name, s string) aidrosFiche {
	f := aidrosFiche{Name: name}
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	i := 0
	if i < len(lines) && strings.HasPrefix(lines[i], "# ") {
		i++
	}
	if i < len(lines) && strings.HasPrefix(lines[i], "when: ") {
		f.When = strings.TrimSpace(strings.TrimPrefix(lines[i], "when: "))
		i++
	}
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	f.Content = strings.TrimRight(strings.Join(lines[i:], "\n"), "\n")
	return f
}

// jeanFiches liste les fiches (sans le contenu si full=false), récentes d'abord.
func aidrosFiches(full bool) []aidrosFiche {
	ents, _ := os.ReadDir(aidrosDir())
	var out []aidrosFiche
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasPrefix(n, aidrosFichePrefix) || !strings.HasSuffix(n, ".md") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(n, aidrosFichePrefix), ".md")
		s, err := aidrosRead(n)
		if err != nil {
			continue // chiffrée et verrouillée
		}
		f := parseFiche(name, s)
		if info, err := e.Info(); err == nil {
			f.ModTime = info.ModTime().UnixMilli()
		}
		if !full {
			f.Content = ""
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ModTime > out[j].ModTime })
	return out
}

// JeanSave crée ou REMPLACE une fiche (même nom = nouvelle version).
func AidrosSave(name, when, content string) (string, error) {
	name = normFicheName(name)
	if !aidrosFicheNameRe.MatchString(name) {
		return "", fmt.Errorf("nom invalide : court, ex. « deployer-aidros »")
	}
	when = strings.Join(strings.Fields(when), " ")
	if when == "" {
		return "", fmt.Errorf("'when' obligatoire : une ligne qui dit quand se servir de cette fiche")
	}
	prevLen, prevWhen := 0, 0
	if old, err := aidrosRead(ficheFile(name)); err == nil && old != "" {
		pf := parseFiche(name, old)
		prevLen, prevWhen = len([]rune(pf.Content)), len([]rune(pf.When))
	}
	if whenMax := min(max(aidrosFicheWhenMax, prevWhen), aidrosMergeWhenMax); len([]rune(when)) > whenMax {
		return "", fmt.Errorf("'when' trop long (%d car. max)", whenMax)
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return "", fmt.Errorf("contenu vide")
	}
	if n := len([]rune(content)); n > aidrosFicheLimit(prevLen) {
		return "", fmt.Errorf("fiche trop longue (%d car., max %d) : découpe-la en plusieurs fiches", n, aidrosFicheLimit(prevLen))
	}
	// Nouvelle fiche qui double une existante : refusée, sinon la mémoire se
	// remplit de deux procédures pour la même chose (vu en vrai : youtube-vues
	// puis youtube-alice-views). Jean complète l'existante à la place.
	if !aidrosFicheExists(name) {
		if f, dup := aidrosSimilarFiche(name, when); dup {
			return "", fmt.Errorf("une fiche couvre déjà ça : « %s » (when: %s). Ne crée pas de doublon : complète-la (aidros_read puis aidros_patch, ou aidros_save sous le nom « %s »)", f.Name, f.When, f.Name)
		}
	}
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	old, _ := aidrosRead(ficheFile(name))
	if err := aidrosWrite(ficheFile(name), "# "+name+"\nwhen: "+when+"\n\n"+content+"\n"); err != nil {
		return "", err
	}
	if old != "" {
		_ = aidrosAppendLocked("fiche", fmt.Sprintf("Fiche « %s » mise à jour (%s)", name, when))
		return fmt.Sprintf("[ok] fiche « %s » mise à jour", name), nil
	}
	_ = aidrosAppendLocked("fiche", fmt.Sprintf("Fiche « %s » créée (%s)", name, when))
	return fmt.Sprintf("[ok] fiche « %s » enregistrée", name), nil
}

// jeanDeleteFiche supprime une fiche (trace gardée au journal).
func aidrosDeleteFiche(name string) error {
	name = normFicheName(name)
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	p := filepath.Join(aidrosDir(), ficheFile(name))
	if _, err := os.Stat(p); err != nil {
		return fmt.Errorf("fiche « %s » introuvable", name)
	}
	if err := os.Remove(p); err != nil {
		return err
	}
	_ = os.Remove(p + ".bak")
	_ = aidrosAppendLocked("fiche", fmt.Sprintf("Fiche « %s » supprimée", name))
	return nil
}

func aidrosFicheExists(name string) bool {
	_, err := os.Stat(filepath.Join(aidrosDir(), ficheFile(name)))
	return err == nil
}
