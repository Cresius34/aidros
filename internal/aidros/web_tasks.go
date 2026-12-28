package aidros

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

func handleTasks(w http.ResponseWriter, r *http.Request) {
	tasks := listTasks()
	for i := range tasks {
		if tasks[i].Aidros {
			tasks[i].Project = aidrosTaskSlug
		}
	}
	conv.mu.Lock()
	runningID := conv.runningTaskID
	conv.mu.Unlock()
	if runningID == "" {
		if sid, _ := scriptRunningAny(); sid != "" {
			runningID = sid
		}
	}
	presets := []map[string]any{}
	if list, err := ListPresets(); err == nil {
		for _, p := range list {
			presets = append(presets, map[string]any{"id": p.ID, "name": p.Name, "active": p.Active})
		}
	}
	scripts, _ := listScripts()
	if scripts == nil {
		scripts = []scriptInfo{}
	}
	aidrosScripts, _ := listScriptsIn(aidrosScriptsDir())
	if aidrosScripts == nil {
		aidrosScripts = []scriptInfo{}
	}
	projects := []map[string]any{{"slug": aidrosTaskSlug, "name": nomDeLAssistant}}
	for _, p := range listProjects() {
		projects = append(projects, map[string]any{"slug": p.Slug, "name": p.Name})
	}
	sendJSON(w, 200, map[string]any{
		"ok":                true,
		"tasks":             tasks,
		"paused":            tasksPaused(),
		"agent":             agentEnabled(),
		"running_id":        runningID,
		"presets":           presets,
		"scripts":           scripts,
		aidrosScriptsCle:    aidrosScripts,
		jeanScriptsCleAvant: aidrosScripts,
		"projects":          projects,
		"mem_on":            memMode() != MemOff,
		"web_on":            internetEnabled(),
	})
}

func handleTaskSave(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Prompt    string `json:"prompt"`
		Schedule  string `json:"schedule"`
		TZ        string `json:"tz"`
		Preset    string `json:"preset"`
		Project   string `json:"project"`
		NoMem     bool   `json:"no_mem"`
		NoWeb     bool   `json:"no_web"`
		NoCatchup bool   `json:"no_catchup"`
		Enabled   bool   `json:"enabled"`
		Kind      string `json:"kind"`
		Script    string `json:"script"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Prompt = strings.TrimSpace(req.Prompt)
	req.Schedule = strings.TrimSpace(req.Schedule)
	req.Kind = strings.TrimSpace(req.Kind)
	req.Script = strings.TrimSpace(req.Script)
	if req.Name == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "nom obligatoire"})
		return
	}
	if req.Kind == "script" {
		if req.Script == "" {
			sendJSON(w, 400, map[string]any{"ok": false, "error": "script obligatoire pour une tâche script"})
			return
		}
		if err := scriptExistsIn(scriptsDirFor(estTacheDuMode(req.Project)), req.Script); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	} else if req.Prompt == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "consigne obligatoire"})
		return
	}
	if err := validateSchedule(req.Schedule, req.TZ); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "fréquence invalide : " + err.Error()})
		return
	}

	var t Task
	if req.ID != "" {
		if cur, ok := getTask(req.ID); ok {
			t = cur
		} else {
			t.ID = req.ID
		}
	}
	if t.ID == "" {
		t.ID = newTaskID()
	}
	if t.ID == "" {
		sendJSON(w, 500, map[string]any{"ok": false, "error": "impossible de créer une tâche sans identifiant aléatoire"})
		return
	}
	t.Name, t.Prompt, t.Enabled = req.Name, req.Prompt, req.Enabled
	t.TZ, t.Preset = req.TZ, req.Preset
	t.Project = req.Project
	t.Aidros = estTacheDuMode(req.Project)
	t.NoMem, t.NoWeb = req.NoMem, req.NoWeb
	t.NoCatchup = req.NoCatchup
	t.Kind, t.Script = req.Kind, req.Script
	if t.Schedule != req.Schedule || t.NextRun == 0 {
		t.NextRun = computeNextRun(req.Schedule, req.TZ, time.Now())
	}
	t.Schedule = req.Schedule
	if err := saveTask(t); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "id": t.ID})
}

func handleTaskDelete(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.ID == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "id manquant"})
		return
	}
	if err := deleteTask(req.ID); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleTaskToggle(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		ID string `json:"id"`
		On bool   `json:"on"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	t, ok := getTask(req.ID)
	if !ok {
		sendJSON(w, 404, map[string]any{"ok": false, "error": "tâche introuvable"})
		return
	}
	t.Enabled = req.On
	if req.On {
		t.NextRun = computeNextRun(t.Schedule, t.TZ, time.Now())
	}
	if err := saveTask(t); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleTasksPause(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		On bool `json:"on"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	was := tasksPaused()
	if err := setTasksPaused(req.On); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if was && !req.On {
		rescheduleEnabledFromNow()
	}
	sendJSON(w, 200, map[string]any{"ok": true, "paused": tasksPaused()})
}

func handleTaskRun(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	t, ok := getTask(req.ID)
	if !ok {
		sendJSON(w, 404, map[string]any{"ok": false, "error": "tâche introuvable"})
		return
	}
	if t.Kind != "script" {
		conv.mu.Lock()
		busy := conv.Generating
		conv.mu.Unlock()
		if busy {
			sendJSON(w, 409, map[string]any{"ok": false, "error": ErrBusy.Error()})
			return
		}
		if !healthCheck() {
			sendJSON(w, 503, map[string]any{"ok": false, "error": errModelLoading.Error()})
			return
		}
	}
	go runTask(t)
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleTaskStop(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.ID != "" && scriptRunStop(req.ID) {
		sendJSON(w, 200, map[string]any{"ok": true})
		return
	}
	conv.Stop()
	sendJSON(w, 200, map[string]any{"ok": true})
}
