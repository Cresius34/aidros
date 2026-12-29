package aidros

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

func handleProjects(w http.ResponseWriter, r *http.Request) {
	list := listProjects()
	out := make([]map[string]any, 0, len(list))
	for _, p := range list {
		out = append(out, map[string]any{"slug": p.Slug, "name": p.Name, "created_at": p.CreatedAt, "desc": p.Desc,
			"name_default": p.Slug == defaultProjectSlug && p.Name == defaultProjectName})
	}
	sendJSON(w, 200, map[string]any{"ok": true, "projects": out, "active": activeProjectSlug(),
		"contexte_caracteres": caracteresDuContexte()})
}

func handleProjectCreate(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	p, err := createProject(body.Name)
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "slug": p.Slug, "name": p.Name})
}

func handleProjectRename(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := renameProject(strings.TrimSpace(body.Slug), body.Name); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleProjectDescribe(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		Slug string `json:"slug"`
		Desc string `json:"desc"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := setProjectDesc(strings.TrimSpace(body.Slug), body.Desc); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleProjectMoveSession(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		ID   string `json:"id"`
		Slug string `json:"slug"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := moveArchiveToProject(convIDDuJour(strings.TrimSpace(body.ID)), strings.TrimSpace(body.Slug)); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleProjectMoveMem(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
		From string `json:"from"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	from := strings.TrimSpace(body.From)
	if from == "" {
		from = activeProjectSlug()
	}
	if err := moveMemPage(strings.TrimSpace(body.Name), from, strings.TrimSpace(body.Slug)); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleProjectDelete(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body *struct {
		Slug string `json:"slug"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	if err := dec.Decode(&body); err != nil || body == nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "corps JSON invalide"})
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "corps JSON invalide"})
		return
	}
	slug := strings.TrimSpace(body.Slug)
	if slug == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "slug de projet requis"})
		return
	}
	wasActive := activeProjectSlug() == slug
	if err := deleteProject(slug); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if wasActive {
		_ = conv.SwitchProject(activeProjectSlug())
	}
	sendJSON(w, 200, map[string]any{"ok": true, "active": activeProjectSlug()})
}

func handleProjectSwitch(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body struct {
		Slug string `json:"slug"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := conv.SwitchProject(strings.TrimSpace(body.Slug)); err != nil {
		sendJSON(w, 404, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "active": activeProjectSlug()})
}
