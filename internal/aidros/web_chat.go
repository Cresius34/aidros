package aidros

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func capsFromBody(body chatReq) Caps {
	caps := globalCaps()
	switch {
	case body.Agent != nil:
		caps.Agent = caps.Agent && *body.Agent
	case body.Tools != nil || body.Skills != nil:
		want := (body.Tools != nil && *body.Tools) || (body.Skills != nil && *body.Skills)
		caps.Agent = caps.Agent && want
	}
	if body.Internet != nil {
		caps.Internet = caps.Internet && *body.Internet
	}
	if body.Computer != nil {
		caps.ComputerUse = caps.ComputerUse && *body.Computer
	}
	if body.Fast {
		caps.Terminal, caps.Web = true, true
		caps.Mem = MemOff
		caps.Internet = false
		caps.ComputerUse = false
	}
	if body.Raw {
		caps = Caps{Mem: MemOff}
	}
	if body.Mode == aidrosModeVal {
		caps.Mem = MemOff
		caps.Aidros = true
	}
	if !caps.Agent {
		caps.Internet = false
		caps.ComputerUse = false
	}
	return caps
}

func sseHeartbeat(w http.ResponseWriter, flusher http.Flusher) (*sync.Mutex, func()) {
	mu := &sync.Mutex{}
	done := make(chan struct{})
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		t := time.NewTicker(4 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				mu.Lock()
				select {
				case <-done:
					mu.Unlock()
					return
				default:
				}
				_, err := w.Write([]byte(": ping\n\n"))
				if err == nil && flusher != nil {
					flusher.Flush()
				}
				mu.Unlock()
				if err != nil {
					return
				}
			}
		}
	}()
	var once sync.Once
	return mu, func() {
		once.Do(func() { close(done) })
		<-exited
	}
}

func runChatStream(ctx context.Context, body chatReq, emit func(map[string]any) bool) {
	tail := -1
	if body.Tail != nil {
		tail = *body.Tail
	}
	conv.SubscribeTail(ctx, body.From, body.ConvID, tail, emit)
}

func handleChatSend(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body chatReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	files := attachFiles(body.Files)
	if strings.TrimSpace(body.Message) == "" && len(files) == 0 {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "message vide"})
		return
	}
	rememberUserTZ(body.TZ)
	if err := conv.alignConvForMode(requestedMode(body)); err != nil {
		sendJSON(w, 409, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	mode, fresh := conv.lockMode(requestedMode(body))
	rememberChatMode(mode)
	applyChatMode(&body, mode)
	if mode == aidrosModeVal {
		files = moveUploadsToAidros(files)
	} else {
		kept := files[:0]
		for _, f := range files {
			if !f.duDossierMode() {
				kept = append(kept, f)
			}
		}
		files = kept
	}
	queued, err := conv.EnqueueOrStart(body.Message, files, capsFromBody(body), body.Temperature)
	if err != nil {
		if fresh {
			conv.unlockMode(mode)
		}
		sendJSON(w, 503, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "queued": queued})
}

func handleChatStop(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	conv.Stop()
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleChatReset(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	id := conv.NewSession()
	sendJSON(w, 200, map[string]any{"ok": true, "active": id})
}

func handleChatHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var list []convArchiveMeta
	if p := strings.TrimSpace(q.Get("project")); p != "" {
		list = listArchivesForProject(p)
	} else if q.Get("all") == "1" {
		list = listAllArchives()
	} else {
		list = historyList(q.Get("scope"))
	}
	state, terms := "ok", []string{}
	if needle := foldSearch(q.Get("q")); needle != "" {
		var body map[string]int
		body, terms, state = histBodyScores(q.Get("q"))
		names := map[string]string{}
		for _, p := range listProjects() {
			names[p.Slug] = p.Name
		}
		score := map[string]int{}
		kept := list[:0:0]
		for _, m := range list {
			sc := body[m.ID]
			if strings.Contains(foldSearch(m.Title+" "+names[archiveProject(m)]), needle) {
				sc += 2
			}
			if sc > 0 {
				score[m.ID] = sc
				kept = append(kept, m)
			}
		}
		sort.SliceStable(kept, func(i, j int) bool { return score[kept[i].ID] > score[kept[j].ID] })
		list = kept
	}
	total := len(list)
	if limit, _ := strconv.Atoi(q.Get("limit")); limit > 0 {
		limit = min(limit, 200)
		off, _ := strconv.Atoi(q.Get("offset"))
		off = max(0, min(off, total))
		fin := total
		if limit < total-off {
			fin = off + limit
		}
		list = list[off:fin]
	}
	names := map[string]string{}
	defNameDefault := false
	for _, p := range listProjects() {
		names[p.Slug] = p.Name
		if p.Slug == defaultProjectSlug {
			defNameDefault = p.Name == defaultProjectName
		}
	}
	if list == nil {
		list = []convArchiveMeta{}
	}
	sendJSON(w, 200, map[string]any{"ok": true, "conversations": list, "total": total,
		"state": state, "terms": terms, "indexed": 0, "indexed_total": 0,
		"active": conv.currentID(), "generating": conv.isGenerating(),
		"projects": names, "default_project": defaultProjectSlug,
		"default_name_default": defNameDefault})
}

func handleChatPeek(w http.ResponseWriter, r *http.Request) {
	id := convIDDuJour(strings.TrimSpace(r.URL.Query().Get("id")))
	if id == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "id manquant"})
		return
	}
	syncActiveArchive(id)
	a, ok := loadArchive(id)
	if !ok {
		sendJSON(w, 404, map[string]any{"ok": false, "error": "conversation introuvable"})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "id": a.ID, "title": a.Title,
		"project": a.Project, "log": a.Log})
}

func handleChatHistoryRestore(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	body.ID = convIDDuJour(strings.TrimSpace(body.ID))
	if body.ID == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "id manquant"})
		return
	}
	if a, ok := loadArchive(body.ID); ok && !quickMode(a.Mode) {
		if p := archiveProject(convArchiveMeta{Project: a.Project}); p != activeProjectSlug() && projectExists(p) {
			if err := setActiveProject(p); err != nil {
				sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
	}
	if err := conv.OpenSession(body.ID); err != nil {
		sendJSON(w, 404, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "project": activeProjectSlug()})
}

func handleChatHistoryDelete(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	body.ID = convIDDuJour(strings.TrimSpace(body.ID))
	if body.ID == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "id manquant"})
		return
	}
	if err := conv.DeleteSession(body.ID); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleChatHistoryRename(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	body.ID = convIDDuJour(strings.TrimSpace(body.ID))
	if body.ID == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "id manquant"})
		return
	}
	syncActiveArchive(body.ID)
	if err := renameArchive(body.ID, body.Title); err != nil {
		sendJSON(w, 404, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	conv.setActiveTitleIfMatch(body.ID, body.Title)
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleChatHistoryFav(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		ID  string `json:"id"`
		Fav bool   `json:"fav"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	body.ID = convIDDuJour(strings.TrimSpace(body.ID))
	if body.ID == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "id manquant"})
		return
	}
	syncActiveArchive(body.ID)
	if err := setArchiveFav(body.ID, body.Fav); err != nil {
		sendJSON(w, 404, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	conv.setActiveFavIfMatch(body.ID, body.Fav)
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleChatHistoryClear(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		Scope *string `json:"scope"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	if err := dec.Decode(&body); err != nil || body.Scope == nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "corps JSON invalide ou scope manquant"})
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "corps JSON invalide"})
		return
	}
	scope := strings.TrimSpace(*body.Scope)
	switch scope {
	case "", "fast", "base", "quick":
	default:
		sendJSON(w, 400, map[string]any{"ok": false, "error": "scope d'historique inconnu"})
		return
	}
	n := deleteNonFavIn(historyList(scope), conv.currentID())
	sendJSON(w, 200, map[string]any{"ok": true, "deleted": n})
}

func handleChatCompact(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	if err := conv.CompactNow(); err != nil {
		code := 503
		if err == ErrBusy {
			code = 409
		}
		sendJSON(w, code, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleChatState(w http.ResponseWriter, r *http.Request) {
	sendJSON(w, 200, conv.state())
}

func handleToolResult(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		sendJSON(w, 400, map[string]any{"error": "id manquant"})
		return
	}
	if s, ok := loadToolResult(id); ok {
		sendJSON(w, 200, map[string]any{"result": s})
		return
	}
	if sid := convIDDuJour(strings.TrimSpace(r.URL.Query().Get("sid"))); sid != "" && sid != conv.currentID() {
		if a, ok := loadArchive(sid); ok {
			for _, m := range a.Messages {
				if s, isStr := m.Content.(string); isStr && m.Role == "tool" && m.ToolCallID == id {
					sendJSON(w, 200, map[string]any{"result": s})
					return
				}
			}
		}
	}
	conv.mu.Lock()
	var found string
	ok := false
	for _, m := range conv.Messages {
		if m.Role == "tool" && m.ToolCallID == id {
			if s, isStr := m.Content.(string); isStr {
				found = s
				ok = true
			}
			break
		}
	}
	conv.mu.Unlock()
	if !ok {
		sendJSON(w, 404, map[string]any{"error": "résultat non disponible"})
		return
	}
	sendJSON(w, 200, map[string]any{"result": found})
}

func handleChat(w http.ResponseWriter, r *http.Request) {
	var body chatReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := w.(http.Flusher)
	mu, stop := sseHeartbeat(w, flusher)
	defer stop()
	emit := func(obj map[string]any) bool {
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": obj}}})
		mu.Lock()
		defer mu.Unlock()
		if _, err := w.Write([]byte("data: " + string(b) + "\n\n")); err != nil {
			return false
		}
		if flusher != nil {
			flusher.Flush()
		}
		return true
	}
	runChatStream(r.Context(), body, emit)
}

func foldSearch(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if f, ok := accentFold[r]; ok {
			r = f
		}
		b.WriteRune(r)
	}
	return b.String()
}

var accentFold = map[rune]rune{
	'à': 'a', 'â': 'a', 'ä': 'a', 'á': 'a', 'ã': 'a', 'ç': 'c',
	'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e', 'î': 'i', 'ï': 'i', 'í': 'i',
	'ô': 'o', 'ö': 'o', 'ó': 'o', 'õ': 'o', 'ù': 'u', 'û': 'u', 'ü': 'u', 'ú': 'u', 'ÿ': 'y', 'ñ': 'n',
}

func requestedMode(b chatReq) string {
	switch {
	case b.Mode == "fast" || b.Mode == "project" || b.Mode == "base" || b.Mode == aidrosModeVal:
		return b.Mode
	case b.Mode == jeanModeValAvant:
		return aidrosModeVal
	case b.Raw:
		return "base"
	case b.Fast:
		return "fast"
	}
	return "project"
}

func applyChatMode(b *chatReq, mode string) {
	b.Mode = mode
	b.Fast = mode == "fast"
	b.Raw = mode == "base"
}
