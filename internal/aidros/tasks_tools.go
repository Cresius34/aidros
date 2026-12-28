package aidros

import (
	"fmt"
	"strings"
	"time"
)

func str(v any) string {
	s, _ := v.(string)
	return s
}

func taskListTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "task_list",
			Description: "List your scheduled tasks with their state, next run, and last result. Pass an id to get that task's full last report.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "description": "Show only this task, with its full last report"},
				},
			},
		},
	}
}

func taskCreateTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "task_create",
			Description: "Schedule work to run later, once or repeating. Give 'prompt' for an AI task, OR 'script' (a saved script name) for a script task that runs with no model and no tokens.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":       map[string]any{"type": "string"},
					"prompt":     map[string]any{"type": "string", "description": "AI task: self-contained instruction to run each time (omit if using script)"},
					"script":     map[string]any{"type": "string", "description": "Script task: name of a script file you put in the scripts folder, run each time with no AI involved"},
					"schedule":   map[string]any{"type": "string", "description": "Repeating: \"@every 2h\" (interval), \"@every 1d@09:00\" (daily time), or a 5-field cron \"min hour dom mon dow\". Omit for a one-time task (use in_minutes or at)"},
					"in_minutes": map[string]any{"type": "integer", "description": "One-time task, N minutes from now"},
					"at":         map[string]any{"type": "string", "description": "One-time task at this local time: \"HH:MM\" (next occurrence) or \"YYYY-MM-DD HH:MM\""},
					"enabled":    map[string]any{"type": "boolean", "description": "Start active (default true)"},
				},
				"required": []string{"name"},
			},
		},
	}
}

func taskUpdateTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "task_update",
			Description: "Change one or more fields of a scheduled task by id.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":       map[string]any{"type": "string"},
					"name":     map[string]any{"type": "string"},
					"prompt":   map[string]any{"type": "string"},
					"schedule": map[string]any{"type": "string"},
					"enabled":  map[string]any{"type": "boolean", "description": "false pauses, true resumes"},
				},
				"required": []string{"id"},
			},
		},
	}
}

func taskDeleteTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "task_delete",
			Description: "Delete a scheduled task by id.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string"},
				},
				"required": []string{"id"},
			},
		},
	}
}

const stUserTZKey = "user_tz"

func rememberUserTZ(tz string) {
	tz = strings.TrimSpace(tz)
	if tz == "" || tz == getStr(bkState, stUserTZKey) {
		return
	}
	if _, err := time.LoadLocation(tz); err == nil {
		_ = putStr(bkState, stUserTZKey, tz)
	}
}

func defaultTaskTZ() string {
	if tz := getStr(bkState, stUserTZKey); tz != "" {
		return tz
	}
	for _, t := range listTasks() {
		if strings.TrimSpace(t.TZ) != "" {
			return t.TZ
		}
	}
	return ""
}

func tzLabel(tz string) string {
	if tz == "" {
		return "server time"
	}
	return tz
}

func toolTaskList(args map[string]any) string {
	proj := taskScope(args)
	tasks := listTasksForProject(proj)
	if id := strings.TrimSpace(str(args["id"])); id != "" {
		t, ok := getTask(id)
		if !ok || taskProject(t) != proj {
			return "[erreur] tâche introuvable : " + id
		}
		return formatTask(t, true)
	}
	if len(tasks) == 0 {
		return "[aucune tâche planifiée dans ce projet]"
	}
	var b strings.Builder
	for _, t := range tasks {
		b.WriteString(formatTask(t, false) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func formatTask(t Task, full bool) string {
	var b strings.Builder
	state := "off"
	if t.Enabled {
		state = "on"
	}
	fmt.Fprintf(&b, "- %s [%s] « %s » — %s", t.ID, state, t.Name, t.Schedule)
	if t.NextRun > 0 && t.Enabled {
		fmt.Fprintf(&b, " (prochaine : %s)", time.UnixMilli(t.NextRun).In(loc(t.TZ)).Format("2006-01-02 15:04"))
	}
	if t.LastRun > 0 {
		when := time.UnixMilli(t.LastRun).In(loc(t.TZ)).Format("2006-01-02 15:04")
		if t.LastOK {
			fmt.Fprintf(&b, " ✓ dernier run %s", when)
		} else {
			fmt.Fprintf(&b, " ✗ dernier run %s : %s", when, t.LastError)
		}
		if r := strings.TrimSpace(t.LastReport); r != "" {
			if full {
				b.WriteString("\n  compte-rendu complet :\n" + r)
			} else {
				b.WriteString("\n    compte-rendu : " + previewReport(r))
			}
		}
	}
	return b.String()
}

func previewReport(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	const max = 300
	if len(s) > max {
		return s[:max] + " […] (id pour le compte-rendu complet)"
	}
	return s
}

func toolTaskCreate(args map[string]any) string {
	name := strings.TrimSpace(str(args["name"]))
	prompt := strings.TrimSpace(str(args["prompt"]))
	script := strings.TrimSpace(str(args["script"]))
	schedule := strings.TrimSpace(str(args["schedule"]))
	tz := defaultTaskTZ()
	if schedule == "" {
		now := time.Now().In(loc(tz))
		if v, ok := args["in_minutes"].(float64); ok && v >= 1 {
			schedule = "@once " + now.Add(time.Duration(v)*time.Minute).Format("2006-01-02 15:04")
		} else if at := strings.TrimSpace(str(args["at"])); at != "" {
			if t, err := time.ParseInLocation("2006-01-02 15:04", at, loc(tz)); err == nil {
				schedule = "@once " + t.Format("2006-01-02 15:04")
			} else if hh, mm, err := parseHHMM(at); err == nil {
				t := time.Date(now.Year(), now.Month(), now.Day(), hh, mm, 0, 0, loc(tz))
				if !t.After(now) {
					t = t.AddDate(0, 0, 1)
				}
				schedule = "@once " + t.Format("2006-01-02 15:04")
			} else {
				return "[erreur] 'at' invalide : « HH:MM » ou « AAAA-MM-JJ HH:MM »"
			}
		}
	}
	if name == "" || schedule == "" {
		return "[erreur] name obligatoire, et schedule (tâche répétée) ou in_minutes / at (tâche unique)"
	}
	kind := ""
	if script != "" {
		kind = "script"
		if err := scriptExistsIn(scriptsDirFor(taskScope(args) == aidrosTaskSlug), script); err != nil {
			return "[erreur] " + err.Error()
		}
	} else if prompt == "" {
		return "[erreur] fournis soit 'prompt' (tâche IA) soit 'script' (tâche script)"
	}
	if err := validateSchedule(schedule, tz); err != nil {
		return "[erreur] fréquence invalide : " + err.Error()
	}
	enabled := true
	if v, ok := args["enabled"].(bool); ok {
		enabled = v
	}
	t := Task{
		ID: newTaskID(), Name: name, Prompt: prompt, Schedule: schedule,
		TZ: tz, Enabled: enabled, Kind: kind, Script: script,
		Project: taskScope(args),
		Aidros:  taskScope(args) == aidrosTaskSlug,
	}
	if t.ID == "" {
		return "[erreur] impossible de créer une tâche sans identifiant aléatoire"
	}
	t.NextRun = computeNextRun(schedule, tz, time.Now())
	if err := saveTask(t); err != nil {
		return "[erreur] " + err.Error()
	}
	when := ""
	if t.NextRun > 0 && enabled {
		when = ", prochaine exécution " + time.UnixMilli(t.NextRun).In(loc(tz)).Format("2006-01-02 15:04") + " (" + tzLabel(tz) + ")"
	}
	return fmt.Sprintf("[ok] tâche '%s' créée (id %s)%s", name, t.ID, when)
}

func toolTaskUpdate(args map[string]any) string {
	id := strings.TrimSpace(str(args["id"]))
	if id == "" {
		return "[erreur] id manquant"
	}
	t, ok := getTask(id)
	if !ok || taskProject(t) != taskScope(args) {
		return "[erreur] tâche introuvable : " + id
	}
	if v, ok := args["name"].(string); ok && strings.TrimSpace(v) != "" {
		t.Name = strings.TrimSpace(v)
	}
	if v, ok := args["prompt"].(string); ok && strings.TrimSpace(v) != "" {
		t.Prompt = strings.TrimSpace(v)
	}
	if v, ok := args["schedule"].(string); ok && strings.TrimSpace(v) != "" {
		sched := strings.TrimSpace(v)
		if err := validateSchedule(sched, t.TZ); err != nil {
			return "[erreur] fréquence invalide : " + err.Error()
		}
		t.Schedule = sched
		t.NextRun = computeNextRun(sched, t.TZ, time.Now())
	}
	if v, ok := args["enabled"].(bool); ok {
		t.Enabled = v
		if v && t.NextRun == 0 {
			t.NextRun = computeNextRun(t.Schedule, t.TZ, time.Now())
		}
	}
	if err := saveTask(t); err != nil {
		return "[erreur] " + err.Error()
	}
	return fmt.Sprintf("[ok] tâche '%s' (id %s) mise à jour", t.Name, t.ID)
}

func toolTaskDelete(args map[string]any) string {
	id := strings.TrimSpace(str(args["id"]))
	if id == "" {
		return "[erreur] id manquant"
	}
	t, ok := getTask(id)
	if !ok || taskProject(t) != taskScope(args) {
		return "[erreur] tâche introuvable : " + id
	}
	if err := deleteTask(id); err != nil {
		return "[erreur] " + err.Error()
	}
	return fmt.Sprintf("[ok] tâche '%s' (id %s) supprimée", t.Name, id)
}
