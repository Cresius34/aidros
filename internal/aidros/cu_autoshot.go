package aidros

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const cuShotRing = 8

var (
	cuShotMu   sync.Mutex
	cuShotData = map[string][]byte{}
	cuShotIDs  []string
)

func cuAutoShotTool(name string) bool {
	switch name {
	case "browser_open", "browser_click", "browser_click_xy", "browser_type", "browser_key", "browser_scroll", "browser_find":
		return true
	}
	return false
}

func cuLog(format string, a ...any) { fmt.Fprintf(os.Stderr, "[cu] "+format+"\n", a...) }

func cuAutoShot() string {
	s, err := cdpGet()
	if err != nil {
		cuLog("aperçu : navigateur indisponible : %v", err)
		return ""
	}
	raw, err := s.screenshot()
	if err != nil {
		cuLog("aperçu : capture impossible : %v", err)
		return ""
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		cuLog("aperçu : image illisible (%d octets) : %v", len(raw), err)
		return ""
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		return ""
	}
	id := fmt.Sprintf("%x", time.Now().UnixNano())
	cuShotMu.Lock()
	cuShotData[id] = buf.Bytes()
	cuShotIDs = append(cuShotIDs, id)
	for len(cuShotIDs) > cuShotRing {
		delete(cuShotData, cuShotIDs[0])
		cuShotIDs = cuShotIDs[1:]
	}
	cuShotMu.Unlock()
	return id
}

func handleCUShot(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	cuShotMu.Lock()
	b := cuShotData[id]
	cuShotMu.Unlock()
	if b == nil {
		sendJSON(w, 404, map[string]any{"ok": false, "error": "capture expirée"})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "mime": "image/jpeg", "data": base64.StdEncoding.EncodeToString(b)})
}
