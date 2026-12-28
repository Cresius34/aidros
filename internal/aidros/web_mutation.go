package aidros

import "net/http"

func requirePost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		sendJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "méthode non autorisée"})
		return false
	}
	return true
}

func allowReadOrPost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodPost {
		return true
	}
	w.Header().Set("Allow", "GET, POST")
	sendJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "méthode non autorisée"})
	return false
}
