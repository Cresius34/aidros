package aidros

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	aidrosWSPrefix    = aidrosWSNom + "/"
	jeanWSPrefixAvant = jeanWSNomAvant + "/"
)

func sousPrefixeDossierMode(p string) (string, bool) {
	if r, ok := strings.CutPrefix(p, aidrosWSPrefix); ok {
		return r, true
	}
	return strings.CutPrefix(p, jeanWSPrefixAvant)
}

var errAidrosFilesOut = errors.New("en dehors du dossier de " + nomDeLAssistant)

func jeanFilesDir() (string, error) {
	root := aidrosFilesRoot()
	if root == "" {
		return "", errors.New("dossier de " + nomDeLAssistant + " introuvable")
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	return root, nil
}

func aidrosFilesPath(rel string) (string, error) {
	root, err := jeanFilesDir()
	if err != nil {
		return "", err
	}
	return aidrosInSpace(root, rel)
}

func aidrosInSpace(root, rel string) (string, error) {
	p := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(strings.ReplaceAll(rel, `\`, "/"), "/")))
	if !jeanWithin(root, p) {
		return "", errAidrosFilesOut
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	q, rest := p, ""
	for {
		if r, err := filepath.EvalSymlinks(q); err == nil {
			q = filepath.Join(r, rest)
			break
		}
		parent := filepath.Dir(q)
		if parent == q {
			return "", errAidrosFilesOut
		}
		rest, q = filepath.Join(filepath.Base(q), rest), parent
	}
	if !jeanWithin(realRoot, q) {
		return "", errAidrosFilesOut
	}
	return p, nil
}

func jeanWithin(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

func aidrosIsRoot(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r == "."
}

var jeanReserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d)(\..*)?$`)

func aidrosCleanName(name string) (string, error) {
	name = strings.TrimSpace(path.Base(path.Clean("/" + strings.ReplaceAll(name, `\`, "/"))))
	if name == "" || name == "." || name == "/" || name == ".." || strings.HasPrefix(name, ".") ||
		strings.ContainsAny(name, `:*?"<>|()`) || strings.HasSuffix(name, ".") || jeanReserved.MatchString(name) || len(name) > 160 {
		return "", errors.New(`nom non valide (sans / \ : * ? " < > | ( ), ni point au début ou à la fin)`)
	}
	return name, nil
}

func jeanFreeName(dir, name string) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	cand := name
	for n := 2; n < 10000; n++ {
		if _, err := os.Lstat(filepath.Join(dir, cand)); errors.Is(err, os.ErrNotExist) {
			return cand
		}
		cand = fmt.Sprintf("%s-%d%s", base, n, ext)
	}
	return cand
}

func jeanSameContent(a, b string) bool {
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	if err1 != nil || err2 != nil || !ib.Mode().IsRegular() || ia.Size() != ib.Size() {
		return false
	}
	ha, hb := aidrosFileHash(a), aidrosFileHash(b)
	return ha != nil && bytes.Equal(ha, hb)
}

func aidrosFileHash(p string) []byte {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil
	}
	return h.Sum(nil)
}

func jeanMoveFile(from, to string) error {
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		src.Close()
		return err
	}
	_, err = io.Copy(dst, src)
	src.Close()
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(to)
		return err
	}
	return os.Remove(from)
}

func aidrosSaveUpload(tmp, dir, name string) (string, error) {
	if same := filepath.Join(dir, name); jeanSameContent(tmp, same) {
		_ = os.Remove(tmp)
		return same, nil
	}
	dst := filepath.Join(dir, jeanFreeName(dir, name))
	if err := jeanMoveFile(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return dst, nil
}

type aidrosFileEntry struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size"`
	Mod  int64  `json:"mod"`
}

type aidrosFilesReq struct {
	Dir   string   `json:"dir"`
	Path  string   `json:"path"`
	Paths []string `json:"paths"`
	To    string   `json:"to"`
	Name  string   `json:"name"`
	Q     string   `json:"q"`
}

func aidrosFilesDecode(w http.ResponseWriter, r *http.Request) (aidrosFilesReq, bool) {
	var req aidrosFilesReq
	if r.Method != http.MethodPost {
		sendJSON(w, 405, map[string]any{"ok": false, "error": "POST attendu"})
		return req, false
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "requête illisible"})
		return req, false
	}
	return req, true
}

func aidrosFilesFail(w http.ResponseWriter, err error) {
	sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
}

func handleAidrosFiles(w http.ResponseWriter, r *http.Request) {
	req, ok := aidrosFilesDecode(w, r)
	if !ok {
		return
	}
	dir, err := aidrosFilesPath(req.Dir)
	if err != nil {
		aidrosFilesFail(w, err)
		return
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		aidrosFilesFail(w, errors.New("dossier introuvable"))
		return
	}
	list := []aidrosFileEntry{}
	for _, e := range ents {
		info, err := e.Info()
		if err != nil || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&fs.ModeSymlink != 0 {
			if _, err := aidrosInSpace(aidrosFilesRoot(), aidrosRelSlash(aidrosFilesRoot(), filepath.Join(dir, e.Name()))); err != nil {
				continue
			}
			if st, err := os.Stat(filepath.Join(dir, e.Name())); err == nil {
				info, isDir = st, st.IsDir()
			}
		}
		list = append(list, aidrosFileEntry{e.Name(), isDir, info.Size(), info.ModTime().UnixMilli()})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Dir != list[j].Dir {
			return list[i].Dir
		}
		return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
	})
	indexed, total := aidrosFilesCount()
	sendJSON(w, 200, map[string]any{"ok": true, "root": aidrosFilesRoot(), "entries": list,
		"indexed": indexed, "total": total, "meaning": aidrosEmbedEnabled()})
}

func handleAidrosFilesMkdir(w http.ResponseWriter, r *http.Request) {
	req, ok := aidrosFilesDecode(w, r)
	if !ok {
		return
	}
	dir, err := aidrosFilesPath(req.Dir)
	if err != nil {
		aidrosFilesFail(w, err)
		return
	}
	name, err := aidrosCleanName(req.Name)
	if err == nil {
		err = os.Mkdir(filepath.Join(dir, name), 0o755)
		if errors.Is(err, os.ErrExist) {
			err = errors.New(name + " existe déjà ici")
		}
	}
	if err != nil {
		aidrosFilesFail(w, err)
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "name": name})
}

func handleAidrosFilesDelete(w http.ResponseWriter, r *http.Request) {
	req, ok := aidrosFilesDecode(w, r)
	if !ok {
		return
	}
	if req.Path != "" {
		req.Paths = append(req.Paths, req.Path)
	}
	root := aidrosFilesRoot()
	var failed []string
	done := 0
	for _, rel := range req.Paths {
		p, err := aidrosFilesPath(rel)
		if err == nil && aidrosIsRoot(root, p) {
			err = errors.New("le dossier de Jean lui-même reste")
		}
		if err == nil {
			err = os.RemoveAll(p)
		}
		if err != nil {
			failed = append(failed, rel+" : "+err.Error())
			continue
		}
		done++
	}
	if done > 0 {
		aidrosEmbedKick()
	}
	if len(failed) > 0 {
		sendJSON(w, 400, map[string]any{"ok": false, "done": done, "error": strings.Join(failed, " ; ")})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "done": done})
}

func handleAidrosFilesMove(w http.ResponseWriter, r *http.Request) {
	req, ok := aidrosFilesDecode(w, r)
	if !ok {
		return
	}
	if req.Path != "" {
		req.Paths = append(req.Paths, req.Path)
	}
	to, err := aidrosFilesPath(req.To)
	if err != nil {
		aidrosFilesFail(w, err)
		return
	}
	if st, err := os.Stat(to); err != nil || !st.IsDir() {
		aidrosFilesFail(w, errors.New("ce n'est pas un dossier"))
		return
	}
	root := aidrosFilesRoot()
	var failed []string
	done := 0
	for _, rel := range req.Paths {
		from, err := aidrosFilesPath(rel)
		switch {
		case err != nil:
		case aidrosIsRoot(root, from) || jeanWithin(from, to):
			err = errors.New("un dossier ne peut pas aller dans lui-même")
		case filepath.Dir(from) == to:
			continue
		default:
			err = os.Rename(from, filepath.Join(to, jeanFreeName(to, filepath.Base(from))))
		}
		if err != nil {
			failed = append(failed, rel+" : "+err.Error())
			continue
		}
		done++
	}
	if done > 0 {
		aidrosEmbedKick()
	}
	if len(failed) > 0 {
		sendJSON(w, 400, map[string]any{"ok": false, "done": done, "error": strings.Join(failed, " ; ")})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "done": done})
}

func handleAidrosFilesRename(w http.ResponseWriter, r *http.Request) {
	req, ok := aidrosFilesDecode(w, r)
	if !ok {
		return
	}
	from, err := aidrosFilesPath(req.Path)
	if err != nil {
		aidrosFilesFail(w, err)
		return
	}
	name, err := aidrosCleanName(req.Name)
	info, serr := os.Stat(from)
	switch {
	case err != nil:
	case aidrosIsRoot(aidrosFilesRoot(), from):
		err = errors.New("le dossier de Jean garde son nom")
	case serr != nil:
		err = errors.New("introuvable")
	}
	if err != nil {
		aidrosFilesFail(w, err)
		return
	}
	if !info.IsDir() && filepath.Ext(name) == "" {
		name += filepath.Ext(from)
	}
	to := filepath.Join(filepath.Dir(from), name)
	if to != from {
		if other, err := os.Stat(to); err == nil && !os.SameFile(info, other) {
			aidrosFilesFail(w, errors.New(name+" existe déjà ici"))
			return
		}
		if err := os.Rename(from, to); err != nil {
			aidrosFilesFail(w, err)
			return
		}
		aidrosEmbedKick()
	}
	sendJSON(w, 200, map[string]any{"ok": true, "name": name})
}

func handleAidrosFilesSearch(w http.ResponseWriter, r *http.Request) {
	req, ok := aidrosFilesDecode(w, r)
	if !ok {
		return
	}
	q := strings.TrimSpace(req.Q)
	if q == "" {
		sendJSON(w, 200, map[string]any{"ok": true, "hits": []aidrosFileHit{}})
		return
	}
	if aidrosEmbedEnabled() {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		vs, err := aidrosEmbed(ctx, []string{aidrosEmbedQueryText(q)})
		cancel()
		if err == nil {
			hits := aidrosFileHits(vs[0], aidrosSemanticFloor, 1, 30)
			for i := range hits {
				hits[i].Passage = clipRunes(squashSpaces(hits[i].Passage), 240)
			}
			if hits == nil {
				hits = []aidrosFileHit{}
			}
			sendJSON(w, 200, map[string]any{"ok": true, "hits": hits, "by": "meaning"})
			return
		}
	}
	terms := uniqueTerms(foldSearch(q))
	hits := []aidrosFileHit{}
	if root := aidrosFilesRoot(); root != "" && len(terms) > 0 {
		aidrosFilesWalk(root, func(p string, d fs.DirEntry) {
			rel := aidrosRelSlash(root, p)
			f := foldSearch(rel)
			for _, t := range terms {
				if !strings.Contains(f, t) {
					return
				}
			}
			if len(hits) < 30 {
				hits = append(hits, aidrosFileHit{Rel: rel, Kind: aidrosFileKind(rel)})
			}
		})
	}
	sendJSON(w, 200, map[string]any{"ok": true, "hits": hits, "by": "name"})
}
