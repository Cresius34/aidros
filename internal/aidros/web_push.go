package aidros

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

func pushEndpointHost(endpoint string) string {
	if u, err := url.Parse(endpoint); err == nil && u.Host != "" {
		return u.Host
	}
	return "?"
}

func handlePushKey(w http.ResponseWriter, r *http.Request) {
	_, pub, err := vapidKeys()
	if err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "key": pub})
}

func handlePushSubscribe(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var s pushSub
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil || s.Endpoint == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "abonnement invalide"})
		return
	}
	if err := addSub(s); err != nil {
		fmt.Printf("[push] abonnement REFUSÉ (stockage) : %v\n", err)
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	fmt.Printf("[push] abonnement enregistré (%s) — %d au total\n", pushEndpointHost(s.Endpoint), len(loadSubs()))
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handlePushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	removeSub(body.Endpoint)
	sendJSON(w, 200, map[string]any{"ok": true})
}
