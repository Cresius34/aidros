package aidros

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	uploadMaxBytes = 1 << 30

	uploadChunkMax = 8 << 20

	downloadChunkMax = 8 << 20
)

func uploadsDir() (string, error) {
	dir := filepath.Join(agentWorkspace(), "uploads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func safeUploadName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(filepath.FromSlash(name))
	var b strings.Builder
	for _, r := range name {
		switch {
		case unicode.IsControl(r), r == '/', r == '\\', r == ':', r == '*',
			r == '?', r == '"', r == '<', r == '>', r == '|':
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	name = strings.TrimSpace(b.String())
	name = strings.Trim(name, ".")
	if name == "" {
		name = "fichier"
	}
	if len(name) > 120 {
		ext := filepath.Ext(name)
		if len(ext) > 16 {
			ext = ""
		}
		name = name[:120-len(ext)] + ext
	}
	return name
}

func uniqueUploadPath(dir, name string) string {
	free := func(n string) bool {
		_, e1 := os.Stat(filepath.Join(dir, n))
		_, e2 := os.Stat(filepath.Join(aidrosWorkspace(), "uploads", n))
		return os.IsNotExist(e1) && os.IsNotExist(e2)
	}
	if free(name) {
		return filepath.Join(dir, name)
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	n := name
	for i := 2; i < 1000; i++ {
		n = fmt.Sprintf("%s-%d%s", base, i, ext)
		if free(n) {
			break
		}
	}
	return filepath.Join(dir, n)
}

type attachInfo struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (f attachInfo) modelPath() string {
	rel, _ := sousPrefixeDossierMode(filepath.ToSlash(f.Path))
	return filepath.ToSlash(rel)
}

func (f attachInfo) duDossierMode() bool {
	_, ok := sousPrefixeDossierMode(filepath.ToSlash(f.Path))
	return ok
}

func readAttach(f attachInfo) ([]byte, error) {
	if f.duDossierMode() {
		abs, err := aidrosFilesPath(f.modelPath())
		if err != nil {
			return nil, err
		}
		return os.ReadFile(abs)
	}
	dir, err := uploadsDir()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, f.Name))
	if err != nil {
		b, err = os.ReadFile(filepath.Join(aidrosWorkspace(), "uploads", f.Name))
	}
	return b, err
}

func attachFiles(files []string) []attachInfo {
	dir, err := uploadsDir()
	if err != nil {
		return nil
	}
	var out []attachInfo
	for _, f := range files {
		if rel, ok := sousPrefixeDossierMode(filepath.ToSlash(f)); ok {
			abs, err := aidrosFilesPath(rel)
			if err != nil {
				continue
			}
			st, err := os.Stat(abs)
			if err != nil || st.IsDir() {
				continue
			}
			out = append(out, attachInfo{Name: filepath.Base(abs), Path: aidrosWSPrefix + aidrosRelSlash(aidrosFilesRoot(), abs), Size: st.Size()})
			continue
		}
		name := safeUploadName(f)
		st, err := os.Stat(filepath.Join(dir, name))
		if err != nil || st.IsDir() {
			continue
		}
		out = append(out, attachInfo{Name: name, Path: "uploads/" + name, Size: st.Size()})
	}
	return out
}

func moveUploadsToAidros(files []attachInfo) []attachInfo {
	src, err := uploadsDir()
	if err != nil || len(files) == 0 {
		return files
	}
	dst := filepath.Join(aidrosWorkspace(), "uploads")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return files
	}
	for _, f := range files {
		if f.duDossierMode() {
			continue
		}
		from, to := filepath.Join(src, f.Name), filepath.Join(dst, f.Name)
		if err := os.Rename(from, to); err != nil {
			if b, rerr := os.ReadFile(from); rerr == nil && os.WriteFile(to, b, 0o644) == nil {
				_ = os.Remove(from)
			}
		}
	}
	return files
}

func attachNote(files []attachInfo) string {
	if len(files) == 0 {
		return ""
	}
	head := "Fichier joint à ce message, déposé dans ton dossier de travail :"
	if len(files) > 1 {
		head = "Fichiers joints à ce message, déposés dans ton dossier de travail :"
	}
	var lines []string
	video := false
	for _, f := range files {
		lines = append(lines, fmt.Sprintf("- %s (%s)", f.modelPath(), humanBytes(f.Size)))
		video = video || videoMime(f.Name) != ""
	}
	note := head + "\n" + strings.Join(lines, "\n") + "\n"
	if video && visionEnabled() && !videoInputSupported() {
		note += videoFallbackNote
	}
	return note + "\n"
}

var imageMimes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".bmp": "image/bmp",
}

func imageMime(name string) string {
	return imageMimes[strings.ToLower(filepath.Ext(name))]
}

var videoMimes = map[string]string{
	".mp4":  "video/mp4",
	".webm": "video/webm",
	".mov":  "video/quicktime",
	".mkv":  "video/x-matroska",
	".avi":  "video/x-msvideo",
}

func videoMime(name string) string {
	return videoMimes[strings.ToLower(filepath.Ext(name))]
}

func visionEnabled() bool {
	if strings.TrimSpace(ReadConfig()["MMPROJ"]) != "" {
		return true
	}
	return externalVisionActive()
}

func visionMediaNote(files []attachInfo) string {
	if len(files) == 0 {
		return ""
	}
	head := "Média joint à ce message, que tu vois directement ci-dessous : ne le rouvre PAS avec see_image ou see_video, tu l'as déjà sous les yeux. Son chemin ne sert que si tu dois le manipuler comme fichier :"
	if len(files) > 1 {
		head = "Médias joints à ce message, que tu vois directement ci-dessous : ne les rouvre PAS avec see_image ou see_video, tu les as déjà sous les yeux. Leur chemin ne sert que si tu dois les manipuler comme fichiers :"
	}
	var lines []string
	for _, f := range files {
		lines = append(lines, fmt.Sprintf("- %s (%s)", f.modelPath(), humanBytes(f.Size)))
	}
	return head + "\n" + strings.Join(lines, "\n") + "\n\n"
}

func userMessageContent(files []attachInfo, prompt string) any {
	if !visionEnabled() {
		return attachNote(files) + prompt
	}
	var imgParts, vidParts []map[string]any
	var mediaFiles, otherFiles []attachInfo
	for _, f := range files {
		if mime := imageMime(f.Name); mime != "" {
			b, err := readAttach(f)
			if err != nil {
				otherFiles = append(otherFiles, f)
				continue
			}
			b, mime = prepareImageForModel(b, mime)
			imgParts = append(imgParts, map[string]any{
				"type": "image_url",
				"image_url": map[string]any{
					"url": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b),
				},
			})
			mediaFiles = append(mediaFiles, f)
			continue
		}
		if mime := videoMime(f.Name); mime != "" && videoInputSupported() {
			b, err := readAttach(f)
			if err != nil {
				otherFiles = append(otherFiles, f)
				continue
			}
			vidParts = append(vidParts, map[string]any{
				"type": "input_video",
				"input_video": map[string]any{
					"url": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b),
				},
			})
			mediaFiles = append(mediaFiles, f)
			continue
		}
		otherFiles = append(otherFiles, f)
	}
	if len(imgParts) == 0 && len(vidParts) == 0 {
		return attachNote(files) + prompt
	}
	note := attachNote(otherFiles) + visionMediaNote(mediaFiles)
	parts := []map[string]any{{"type": "text", "text": note + prompt}}
	parts = append(parts, imgParts...)
	parts = append(parts, vidParts...)
	return parts
}

func dirRel(root, abs string) (string, bool) {
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	if a, err := filepath.EvalSymlinks(abs); err == nil {
		abs = a
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

const e2eInnerHeader = "X-Aidros-E2E"

func handleChatFile(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("path")
	if strings.TrimSpace(rel) == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "chemin manquant"})
		return
	}
	roots := []string{agentWorkspace(), aidrosWorkspace()}
	if r2, ok := sousPrefixeDossierMode(filepath.ToSlash(rel)); ok {
		rel, roots = r2, roots[1:]
	}
	abs := filepath.Join(roots[0], filepath.FromSlash(rel))
	localOK, inside := false, false
	for _, root := range roots {
		cand := filepath.Join(root, filepath.FromSlash(rel))
		if _, ok := dirRel(root, cand); !ok {
			continue
		}
		inside = true
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			abs, localOK = cand, true
			break
		}
	}
	if !localOK && inside && !strings.Contains(filepath.ToSlash(rel), "/") {
		if found := findUniqueByName(roots, filepath.Base(rel)); found != "" {
			abs, localOK = found, true
		}
	}
	if !localOK {
		if !inside {
			sendJSON(w, 403, map[string]any{"ok": false, "error": "hors du dossier de travail"})
			return
		}
		sendJSON(w, 404, map[string]any{"ok": false, "error": "fichier introuvable"})
		return
	}
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		sendJSON(w, 404, map[string]any{"ok": false, "error": "fichier introuvable"})
		return
	}
	name := filepath.Base(abs)
	q := r.URL.Query()
	if q.Get("meta") != "" {
		sendJSON(w, 200, map[string]any{
			"ok": true, "name": name, "size": st.Size(),
			"e2e": lireEnTeteProtocole(r.Header, e2eInnerHeader) != "",
		})
		return
	}
	if t := q.Get("thumb"); t != "" {
		px, _ := strconv.Atoi(t)
		data, mime, err := chatThumb(abs, st, px)
		if err != nil {
			sendJSON(w, 415, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true, "mime": mime, "data": base64.StdEncoding.EncodeToString(data)})
		return
	}
	if q.Get("b64") != "" {
		off, _ := strconv.ParseInt(q.Get("offset"), 10, 64)
		length, _ := strconv.ParseInt(q.Get("len"), 10, 64)
		if length <= 0 || length > downloadChunkMax {
			length = downloadChunkMax
		}
		if off < 0 || off > st.Size() {
			sendJSON(w, 400, map[string]any{"ok": false, "error": "position hors du fichier"})
			return
		}
		if off+length > st.Size() {
			length = st.Size() - off
		}
		f, err := os.Open(abs)
		if err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		defer f.Close()
		buf := make([]byte, length)
		n, err := f.ReadAt(buf, off)
		if err != nil && err != io.EOF {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{
			"ok": true, "name": name, "size": st.Size(), "offset": off,
			"data": base64.StdEncoding.EncodeToString(buf[:n]),
			"eof":  off+int64(n) >= st.Size(),
		})
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	http.ServeFile(w, r, abs)
}

type uploadReq struct {
	Name string  `json:"name"`
	Data string  `json:"data"`
	ID   string  `json:"id"`
	More bool    `json:"more"`
	Size int64   `json:"size"`
	Dest *string `json:"dest,omitempty"`
}

type upSession struct {
	mu      sync.Mutex
	busy    bool
	f       *os.File
	name    string
	dest    string
	written int64
	last    time.Time
}

var (
	upMu       sync.Mutex
	upSessions = map[string]*upSession{}
)

const uploadSpaceMargin = 512 << 20

const upSessionTTL = 10 * time.Minute

func sweepUploadSessions() {
	now := time.Now()
	for id, s := range upSessions {
		if !s.busy && now.Sub(s.last) > upSessionTTL {
			name := s.f.Name()
			s.f.Close()
			os.Remove(name)
			delete(upSessions, id)
		}
	}
}

func handleChatUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		sendJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "méthode non autorisée"})
		return
	}
	var body uploadReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*uploadChunkMax)).Decode(&body); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "morceau trop gros ou requête invalide"})
		return
	}
	data := body.Data
	if strings.HasPrefix(data, "data:") {
		if i := strings.Index(data, ","); i >= 0 {
			data = data[i+1:]
		}
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(data))
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "contenu illisible (base64 attendu)"})
		return
	}

	upMu.Lock()
	sweepUploadSessions()
	s := upSessions[body.ID]
	if s == nil {
		if body.ID != "" {
			upMu.Unlock()
			sendJSON(w, 409, map[string]any{"ok": false, "error": "envoi expiré — recommence le fichier"})
			return
		}
		dir, err := uploadsDir()
		if err != nil {
			upMu.Unlock()
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if free := diskFree(dir); free > 0 && body.Size > 0 && free < body.Size+uploadSpaceMargin {
			upMu.Unlock()
			sendJSON(w, 507, map[string]any{"ok": false,
				"error": fmt.Sprintf("espace insuffisant : %s libres, %s nécessaires", humanBytes(free), humanBytes(body.Size+uploadSpaceMargin))})
			return
		}
		dest := ""
		if body.Dest != nil {
			d, err := aidrosFilesPath(*body.Dest)
			if err == nil {
				if st, serr := os.Stat(d); serr != nil || !st.IsDir() {
					err = fmt.Errorf("dossier introuvable")
				}
			}
			if err != nil {
				upMu.Unlock()
				sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			dest = d
		}
		f, err := os.CreateTemp(dir, ".upload-*.part")
		if err != nil {
			upMu.Unlock()
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		s = &upSession{f: f, name: safeUploadName(body.Name), dest: dest}
		body.ID = filepath.Base(f.Name())
		upSessions[body.ID] = s
	}
	s.last = time.Now()
	s.busy = true
	upMu.Unlock()

	s.mu.Lock()
	defer func() {
		s.mu.Unlock()
		upMu.Lock()
		s.busy = false
		upMu.Unlock()
	}()

	drop := func() string {
		name := s.f.Name()
		s.f.Close()
		upMu.Lock()
		delete(upSessions, body.ID)
		upMu.Unlock()
		return name
	}
	abort := func(code int, msg string) {
		os.Remove(drop())
		sendJSON(w, code, map[string]any{"ok": false, "error": msg})
	}
	if s.written+int64(len(raw)) > uploadMaxBytes {
		abort(413, fmt.Sprintf("fichier trop gros (max %s)", humanBytes(uploadMaxBytes)))
		return
	}
	if len(raw) > 0 {
		if _, err := s.f.Write(raw); err != nil {
			abort(500, err.Error())
			return
		}
		s.written += int64(len(raw))
	}
	if body.More {
		sendJSON(w, 200, map[string]any{"ok": true, "id": body.ID, "received": s.written})
		return
	}

	part := s.f.Name()
	syncErr := s.f.Sync()
	drop()
	if syncErr != nil {
		os.Remove(part)
		sendJSON(w, 500, map[string]any{"ok": false, "error": syncErr.Error()})
		return
	}
	if s.written == 0 {
		os.Remove(part)
		sendJSON(w, 400, map[string]any{"ok": false, "error": "fichier vide"})
		return
	}
	if s.dest != "" {
		dst, err := aidrosSaveUpload(part, s.dest, s.name)
		if err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		aidrosEmbedKick()
		rel := aidrosRelSlash(aidrosFilesRoot(), dst)
		sendJSON(w, 200, map[string]any{"ok": true, "path": aidrosWSPrefix + rel, "rel": rel, "size": s.written})
		return
	}
	dest := uniqueUploadPath(filepath.Dir(part), s.name)
	if err := os.Rename(part, dest); err != nil {
		os.Remove(part)
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{
		"ok":   true,
		"path": "uploads/" + filepath.Base(dest),
		"abs":  dest,
		"size": s.written,
	})
}

func cleanStaleUploadParts() {
	dir, err := uploadsDir()
	if err != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() && strings.HasPrefix(n, ".upload-") && strings.HasSuffix(n, ".part") {
			os.Remove(filepath.Join(dir, n))
		}
	}
}

func findUniqueByName(roots []string, name string) string {
	found := ""
	for _, root := range roots {
		base := strings.Count(filepath.Clean(root), string(filepath.Separator))
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if strings.Count(p, string(filepath.Separator))-base >= 3 || (p != root && strings.HasPrefix(d.Name(), ".")) {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Name() == name {
				if found != "" && found != p {
					found = "\x00"
					return filepath.SkipAll
				}
				found = p
			}
			return nil
		})
		if found == "\x00" {
			return ""
		}
	}
	return found
}
