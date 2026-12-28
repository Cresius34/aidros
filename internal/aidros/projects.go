package aidros

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Project struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
	Desc      string `json:"desc,omitempty"`
	MemMode   string `json:"mem_mode,omitempty"`
}

const (
	defaultProjectSlug = "generale"
	defaultProjectName = "Générale"
	stProjectsKey      = "projects"
	stActiveProjectKey = "active_project"
)

func projectsRoot() string { return filepath.Join(AidrosHome(), "memory") }

func projectMemoryDir(slug string) string {
	if slug == "" {
		slug = defaultProjectSlug
	}
	return filepath.Join(projectsRoot(), slug)
}

var (
	activeProjMu    sync.Mutex
	activeProjCache string

	projOverrideMu sync.Mutex
	projOverride   string
)

func activeProjectSlug() string {
	projOverrideMu.Lock()
	o := projOverride
	projOverrideMu.Unlock()
	if o != "" {
		return o
	}
	activeProjMu.Lock()
	defer activeProjMu.Unlock()
	if activeProjCache != "" {
		return activeProjCache
	}
	s := strings.TrimSpace(getStr(bkState, stActiveProjectKey))
	if s == "" {
		s = defaultProjectSlug
	}
	activeProjCache = s
	return s
}

func setActiveProject(slug string) error {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return fmt.Errorf("slug vide")
	}
	if !validProjectSlug(slug) {
		return fmt.Errorf("slug de projet invalide")
	}
	if err := putStr(bkState, stActiveProjectKey, slug); err != nil {
		return err
	}
	activeProjMu.Lock()
	activeProjCache = slug
	activeProjMu.Unlock()
	return nil
}

func setProjectOverride(slug string) {
	projOverrideMu.Lock()
	projOverride = slug
	projOverrideMu.Unlock()
}

func listProjects() []Project {
	var out []Project
	if b := getBytes(bkState, stProjectsKey); len(b) > 0 {
		_ = json.Unmarshal(b, &out)
	}
	if len(out) == 0 {
		out = []Project{{Slug: defaultProjectSlug, Name: defaultProjectName, CreatedAt: time.Now().UnixMilli()}}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt < out[j].CreatedAt })
	return out
}

func saveProjects(list []Project) error {
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return putBytes(bkState, stProjectsKey, b)
}

func projectExists(slug string) bool {
	for _, p := range listProjects() {
		if p.Slug == slug {
			return true
		}
	}
	return false
}

func projectName(slug string) string {
	for _, p := range listProjects() {
		if p.Slug == slug {
			return p.Name
		}
	}
	return slug
}

func projectDesc(slug string) string {
	for _, p := range listProjects() {
		if p.Slug == slug {
			return p.Desc
		}
	}
	return ""
}

const caracteresParJetonContexte = 2.8

func caracteresDuContexte() int {
	return int(float64(ctxWindow()) * caracteresParJetonContexte)
}

func setProjectDesc(slug, desc string) error {
	desc = strings.TrimSpace(desc)
	list := listProjects()
	found := false
	for i := range list {
		if list[i].Slug == slug {
			list[i].Desc = desc
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("projet introuvable")
	}
	return saveProjects(list)
}

func projectMemMode(slug string) string {
	for _, p := range listProjects() {
		if p.Slug == slug {
			return p.MemMode
		}
	}
	return ""
}

func setProjectMemMode(slug, mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	switch mode {
	case "", "off", "ondemand", "always", "search":
	default:
		return fmt.Errorf("mode mémoire invalide: %s", mode)
	}
	list := listProjects()
	found := false
	for i := range list {
		if list[i].Slug == slug {
			list[i].MemMode = mode
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("projet introuvable")
	}
	return saveProjects(list)
}

var slugStripRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	repl := map[rune]string{'à': "a", 'â': "a", 'ä': "a", 'á': "a", 'ã': "a",
		'é': "e", 'è': "e", 'ê': "e", 'ë': "e", 'î': "i", 'ï': "i", 'í': "i",
		'ô': "o", 'ö': "o", 'ó': "o", 'õ': "o", 'ù': "u", 'û': "u", 'ü': "u", 'ú': "u",
		'ç': "c", 'ñ': "n"}
	var b strings.Builder
	for _, r := range s {
		if v, ok := repl[r]; ok {
			b.WriteString(v)
		} else {
			b.WriteRune(r)
		}
	}
	slug := slugStripRe.ReplaceAllString(b.String(), "-")
	slug = strings.Trim(slug, "-")
	if len(slug) > 40 {
		slug = strings.Trim(slug[:40], "-")
	}
	return slug
}

func memorySeed(name string) string {
	return "# Index mémoire — " + name + "\n\n" +
		"Une ligne par page de ce projet (`- [titre](fichier.md) — accroche`). " +
		"Tiens cet index à jour quand tu ajoutes, modifies ou supprimes une page.\n"
}

func createProject(name string) (Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Project{}, fmt.Errorf("nom vide")
	}
	if len([]rune(name)) > 60 {
		name = string([]rune(name)[:60])
	}
	base := slugify(name)
	if base == "" {
		base = "projet"
	}
	list := listProjects()
	taken := map[string]bool{}
	for _, p := range list {
		taken[p.Slug] = true
	}
	slug := base
	for i := 2; taken[slug]; i++ {
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	dir, err := projectMemoryDirChecked(slug)
	if err != nil {
		return Project{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Project{}, err
	}
	idx := filepath.Join(dir, "MEMORY.md")
	if _, err := os.Stat(idx); os.IsNotExist(err) {
		_ = os.WriteFile(idx, []byte(memorySeed(name)), 0o600)
	}
	p := Project{Slug: slug, Name: name, CreatedAt: time.Now().UnixMilli()}
	list = append(list, p)
	if err := saveProjects(list); err != nil {
		return Project{}, err
	}
	return p, nil
}

func renameProject(slug, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("nom vide")
	}
	if len([]rune(name)) > 60 {
		name = string([]rune(name)[:60])
	}
	list := listProjects()
	found := false
	for i := range list {
		if list[i].Slug == slug {
			list[i].Name = name
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("projet introuvable")
	}
	return saveProjects(list)
}

func deleteProject(slug string) error {
	dir, err := projectMemoryDirChecked(slug)
	if err != nil {
		return err
	}
	list := listProjects()
	if len(list) <= 1 {
		return fmt.Errorf("impossible de supprimer le dernier projet")
	}
	kept := make([]Project, 0, len(list))
	found := false
	for _, p := range list {
		if p.Slug == slug {
			found = true
			continue
		}
		kept = append(kept, p)
	}
	if !found {
		return fmt.Errorf("projet introuvable")
	}
	for _, m := range listArchivesForProject(slug) {
		if quickMode(m.Mode) {
			if a, ok := loadArchive(m.ID); ok {
				a.Project = kept[0].Slug
				_ = saveArchive(a)
			}
			continue
		}
		_ = deleteArchive(m.ID)
	}
	_ = os.RemoveAll(dir)
	if err := saveProjects(kept); err != nil {
		return err
	}
	if activeProjectSlug() == slug {
		_ = setActiveProject(kept[0].Slug)
	}
	return nil
}

func withProject(slug string, fn func()) {
	setProjectOverride(slug)
	defer setProjectOverride("")
	fn()
}

func moveMemPage(name, fromSlug, toSlug string) error {
	fromSlug = strings.TrimSpace(fromSlug)
	toSlug = strings.TrimSpace(toSlug)
	if fromSlug == "" {
		fromSlug = activeProjectSlug()
	}
	if fromSlug == toSlug {
		return fmt.Errorf("déjà dans ce projet")
	}
	fromDir, err := projectMemoryDirChecked(fromSlug)
	if err != nil {
		return err
	}
	toDir, err := projectMemoryDirChecked(toSlug)
	if err != nil {
		return err
	}
	if !projectExists(fromSlug) {
		return fmt.Errorf("projet source introuvable")
	}
	if !projectExists(toSlug) {
		return fmt.Errorf("projet cible introuvable")
	}
	fn, err := memFileName(name)
	if err != nil {
		return err
	}
	if strings.EqualFold(fn, memIndexFile) {
		return fmt.Errorf("l'index du projet n'est pas déplaçable")
	}
	srcLexical := filepath.Join(fromDir, fn)
	fi, err := os.Lstat(srcLexical)
	if err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("page introuvable")
	}
	src, err := projectMemoryPathWithin(fromDir, srcLexical)
	if err != nil {
		return err
	}
	dstLexical := filepath.Join(toDir, fn)
	if _, err := os.Lstat(dstLexical); err == nil {
		return fmt.Errorf("une page du même nom existe déjà dans le projet cible")
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(toDir, 0o755); err != nil {
		return err
	}
	dst, err := projectMemoryPathWithin(toDir, dstLexical)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("page introuvable")
	}
	if err := memWriteFileVerified(dst, raw, 0o600); err != nil {
		return err
	}
	_ = os.Remove(src)
	withProject(fromSlug, func() { memIndexRemove(fn) })
	withProject(toSlug, func() { memIndexAdd(fn) })
	return nil
}

func ensureDefaultProject() {
	var stored []Project
	if b := getBytes(bkState, stProjectsKey); len(b) > 0 {
		_ = json.Unmarshal(b, &stored)
	}
	hasDefault := false
	for _, p := range stored {
		if p.Slug == defaultProjectSlug {
			hasDefault = true
			break
		}
	}
	if !hasDefault {
		stored = append([]Project{{Slug: defaultProjectSlug, Name: defaultProjectName, CreatedAt: time.Now().UnixMilli()}}, stored...)
		_ = saveProjects(stored)
	}

	genMem, err := projectMemoryDirChecked(defaultProjectSlug)
	if err != nil {
		return
	}
	_ = os.MkdirAll(genMem, 0o755)

	oldMem := projectsRoot()
	if oldMem != genMem {
		if entries, err := os.ReadDir(oldMem); err == nil {
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				name := e.Name()
				src := filepath.Join(oldMem, name)
				if name == ".keyvault" {
					dst := filepath.Join(AidrosHome(), ".keyvault")
					if _, err := os.Stat(dst); os.IsNotExist(err) {
						_ = os.Rename(src, dst)
					}
					continue
				}
				dst := filepath.Join(genMem, name)
				if _, err := os.Stat(dst); os.IsNotExist(err) {
					_ = os.Rename(src, dst)
				}
			}
		}
	}

	idx := filepath.Join(genMem, "MEMORY.md")
	if _, err := os.Stat(idx); os.IsNotExist(err) {
		_ = os.WriteFile(idx, []byte(memorySeed(defaultProjectName)), 0o600)
	}

	tagOrphanArchives(defaultProjectSlug)

	if strings.TrimSpace(getStr(bkState, stActiveProjectKey)) == "" {
		_ = setActiveProject(defaultProjectSlug)
	}

	setProjectOverride(defaultProjectSlug)
	reconcileMemIndex()
	setProjectOverride("")
}
