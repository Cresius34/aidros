package aidros

import (
	"encoding/json"
	"net/http"
	"strings"
)

func readSysPrompt() string {
	return getStr(bkState, "sysprompt")
}

func activePresetID() string {
	list, err := ListPresets()
	if err != nil {
		return ""
	}
	for _, p := range list {
		if p.Active {
			return p.ID
		}
	}
	return ""
}

func activePresetName() string {
	list, err := ListPresets()
	if err != nil {
		return ""
	}
	for _, p := range list {
		if p.Active {
			return p.Name
		}
	}
	return ""
}

func presetSysPrompt(id string) string {
	if id == "" {
		return ""
	}
	return getStr(bkState, "sysprompt/"+id)
}

func setPresetSysPrompt(id, text string) error {
	if id == "" {
		return nil
	}
	return putStr(bkState, "sysprompt/"+id, strings.TrimSpace(text))
}

func deletePresetSysPrompt(id string) {
	if id != "" {
		_ = putStr(bkState, "sysprompt/"+id, "")
	}
}

func saveSysPrompt(text string) error {
	return putStr(bkState, "sysprompt", strings.TrimSpace(text))
}

func handleSysPrompt(w http.ResponseWriter, r *http.Request) {
	if !allowReadOrPost(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		sendJSON(w, 200, map[string]any{"ok": true, "text": readSysPrompt()})
	case http.MethodPost:
		var body struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if err := saveSysPrompt(body.Text); err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true, "text": readSysPrompt()})
	default:
		sendJSON(w, 405, map[string]any{"ok": false, "error": "méthode non autorisée"})
	}
}
