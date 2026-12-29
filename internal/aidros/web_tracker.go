package aidros

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

func handleTracker(w http.ResponseWriter, r *http.Request) {
	proj, err := trackerProj(r.URL.Query().Get("project"))
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	list := trackerListIn(proj)
	out := make([]map[string]any, 0, len(list))
	for _, m := range list {
		row := map[string]any{"slug": m.Slug, "name": m.Name, "count": m.Count}
		if m.Count > 0 {
			row["first"] = fmtDay(m.FirstTS)
			row["last"] = fmtDay(m.LastTS)
			row["latest"] = m.LastText
		}
		out = append(out, row)
	}
	sendJSON(w, 200, map[string]any{"ok": true, "trackers": out})
}

func handleTrackerEvents(w http.ResponseWriter, r *http.Request) {
	proj, err := trackerProj(r.URL.Query().Get("project"))
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	slug := strings.TrimSpace(r.URL.Query().Get("slug"))
	s, ok := trackerLoadIn(proj, slug)
	if !ok {
		sendJSON(w, 404, map[string]any{"ok": false, "error": "tracker introuvable"})
		return
	}
	evs := make([]map[string]any, 0, len(s.Events))
	for _, e := range s.Events {
		evs = append(evs, map[string]any{"id": e.ID, "ts": e.TS, "when": fmtEvent(e), "date_only": e.DateOnly, "text": e.Text})
	}
	sendJSON(w, 200, map[string]any{"ok": true, "name": s.Name, "slug": slug, "events": evs})
}

func handleTrackerAdd(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct{ Name, When, Text, Project string }
	_ = json.NewDecoder(r.Body).Decode(&body)
	proj, err := trackerProj(body.Project)
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	id, err := trackerAddIn(proj, body.Name, body.When, body.Text)
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "id": id})
}

func handleTrackerEdit(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct{ Slug, ID, When, Text, Project string }
	_ = json.NewDecoder(r.Body).Decode(&body)
	proj, err := trackerProj(body.Project)
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := trackerEditEventIn(proj, strings.TrimSpace(body.Slug), strings.TrimSpace(body.ID), body.When, body.Text); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleTrackerRename(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct{ Slug, Name, Project string }
	_ = json.NewDecoder(r.Body).Decode(&body)
	proj, err := trackerProj(body.Project)
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := trackerRenameIn(proj, strings.TrimSpace(body.Slug), body.Name); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleTrackerMove(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct{ Slug, ToSlug, Project string }
	_ = json.NewDecoder(r.Body).Decode(&body)
	proj, err := trackerProj(body.Project)
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := trackerMoveIn(proj, strings.TrimSpace(body.Slug), strings.TrimSpace(body.ToSlug)); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleTrackerDelete(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct{ Slug, ID, Project string }
	_ = json.NewDecoder(r.Body).Decode(&body)
	proj, err := trackerProj(body.Project)
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	slug := strings.TrimSpace(body.Slug)
	if strings.TrimSpace(body.ID) == "" {
		err = trackerDeleteIn(proj, slug)
	} else {
		err = trackerDeleteEventIn(proj, slug, strings.TrimSpace(body.ID))
	}
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func trackerProj(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return activeProjectSlug(), nil
	}
	if !projectExists(p) {
		return "", fmt.Errorf("projet introuvable : %s", p)
	}
	return p, nil
}
