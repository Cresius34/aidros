package aidros

import (
	"encoding/json"
	"net/http"
	"strings"
)

func handleTracker(w http.ResponseWriter, r *http.Request) {
	list := trackerListIn(trackerProj(r.URL.Query().Get("project")))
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
	slug := strings.TrimSpace(r.URL.Query().Get("slug"))
	s, ok := trackerLoadIn(trackerProj(r.URL.Query().Get("project")), slug)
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
	id, err := trackerAddIn(trackerProj(body.Project), body.Name, body.When, body.Text)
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
	if err := trackerEditEventIn(trackerProj(body.Project), strings.TrimSpace(body.Slug), strings.TrimSpace(body.ID), body.When, body.Text); err != nil {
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
	if err := trackerRenameIn(trackerProj(body.Project), strings.TrimSpace(body.Slug), body.Name); err != nil {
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
	if err := trackerMoveIn(trackerProj(body.Project), strings.TrimSpace(body.Slug), strings.TrimSpace(body.ToSlug)); err != nil {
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
	slug := strings.TrimSpace(body.Slug)
	var err error
	if strings.TrimSpace(body.ID) == "" {
		err = trackerDeleteIn(trackerProj(body.Project), slug)
	} else {
		err = trackerDeleteEventIn(trackerProj(body.Project), slug, strings.TrimSpace(body.ID))
	}
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func trackerProj(p string) string {
	if p = strings.TrimSpace(p); p != "" && projectExists(p) {
		return p
	}
	return activeProjectSlug()
}
