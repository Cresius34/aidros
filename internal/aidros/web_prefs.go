package aidros

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
)

var webPrefsMu sync.Mutex

var webPrefsAllowed = map[string]map[string]bool{
	"theme":          {"light": true, "dark": true},
	"hide_reasoning": {"0": true, "1": true},
	"hide_tools":     {"0": true, "1": true},
	"fold_tools":     {"0": true, "1": true},
	"hide_side":      {"0": true, "1": true},
	"hide_stats":     {"0": true, "1": true},
	"enter_newline":  {"0": true, "1": true},
	"lang":           {"en": true, "fr": true, "es": true, "de": true, "it": true, "nl": true, "pt": true},
	"link_browser":   {"auto": true, "chrome": true, "edge": true, "brave": true, "chromium": true},
}

func loadWebPrefs() map[string]string {
	out := map[string]string{}
	for k, v := range allKV(bkPrefs) {
		out[k] = v
	}
	return out
}

func saveWebPrefs(in map[string]string) (map[string]string, error) {
	webPrefsMu.Lock()
	defer webPrefsMu.Unlock()
	prefs := loadWebPrefs()
	for k, v := range in {
		allowed, ok := webPrefsAllowed[k]
		if !ok {
			continue
		}
		v = strings.ToLower(strings.TrimSpace(v))
		if !allowed[v] {
			continue
		}
		prefs[k] = v
	}
	return prefs, replaceKV(bkPrefs, prefs)
}

func handleWebPrefs(w http.ResponseWriter, r *http.Request) {
	if !allowReadOrPost(w, r) {
		return
	}
	if r.Method == http.MethodPost {
		var req map[string]string
		_ = json.NewDecoder(r.Body).Decode(&req)
		prefs, err := saveWebPrefs(req)
		if err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true, "prefs": prefs})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "prefs": loadWebPrefs()})
}
