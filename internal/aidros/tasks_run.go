package aidros

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

func (c *Conversation) RunAutonomous(ctx context.Context, taskID, taskName, prompt, lastReport string, caps Caps, temperature float64) (string, error) {
	if !healthCheck() {
		return "", errModelLoading
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c.mu.Lock()
	if c.Generating {
		c.mu.Unlock()
		return "", ErrBusy
	}
	c.Generating = true
	c.genStart = time.Now()
	c.cancel = cancel
	aidrosReflectAbort()
	c.runningTaskID = taskID
	c.runningTaskName = taskName
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.Generating = false
		c.cancel = nil
		c.runningTaskID = ""
		c.runningTaskName = ""
		c.mu.Unlock()
	}()

	if temperature == 0 {
		temperature = 0.7
	}
	if note := taskContextNote(taskName, lastReport); note != "" {
		prompt = note + "\n\n" + prompt
	}
	msgs := []Message{{Role: "user", Content: prompt}}
	final := msgs
	if sys := readSysPrompt(); sys != "" {
		final = append([]Message{{Role: "system", Content: sys}}, msgs...)
	}

	var content strings.Builder
	if caps.Aidros {
		c.aidrosTaskStart(taskName)
		defer c.aidrosTaskEnd()
	}
	extra, err := runChat(ctx, InjectSkills(final, caps), temperature, caps, func(ev StreamEvent) bool {
		if caps.Aidros && ev.ToolUsed != nil && !ev.ToolUsed.Done && !ev.ToolUsed.Typing {
			c.aidrosTaskAct(ev.ToolUsed.Name)
		}
		if ev.ToolUsed != nil {
			content.Reset()
		}
		if ev.Content != "" {
			content.WriteString(ev.Content)
		}
		return true
	}, nil)
	report := strings.TrimSpace(content.String())
	if caps.Aidros && err == nil && ctx.Err() == nil && aidrosReflectEnabled() && aidrosTaskWorthReview(extra) {
		aidrosReviewTask(ctx, InjectSkills(final, caps), extra, report, caps, temperature)
	}
	return report, err
}

func taskContextNote(taskName, lastReport string) string {
	var b strings.Builder
	b.WriteString("[Tâche planifiée")
	if taskName != "" {
		b.WriteString(" « " + taskName + " »")
	}
	b.WriteString("] Tu es exécuté automatiquement en arrière-plan, sans utilisateur " +
		"présent pour te répondre. Mène la tâche à son terme de façon autonome, puis " +
		"termine par un compte-rendu clair et court de ce que tu as fait ou trouvé.")
	if r := strings.TrimSpace(lastReport); r != "" {
		if len(r) > reportMax {
			r = r[:reportMax] + "…"
		}
		b.WriteString("\n\nCompte-rendu de ta dernière exécution (pour la continuité — " +
			"appuie-toi dessus, ne le répète pas tel quel) :\n" + r)
	}
	return b.String()
}

const reportMax = 4000

func runTask(t Task) {
	if t.Kind == "script" {
		runScriptTask(t)
		return
	}

	start := time.Now()

	if conv.isGenerating() {
		return
	}

	prev := activePresetID()
	if err := ensureTaskPreset(t.Preset); err != nil {
		recordTaskEnd(t.ID, start, "", fmt.Errorf("changement de preset : %w", err))
		return
	}
	if t.Preset != "" && prev != "" && prev != t.Preset {
		defer func() {
			if activePresetID() != t.Preset || conv.isGenerating() {
				return
			}
			if err := ensureTaskPreset(prev); err != nil {
				fmt.Fprintf(os.Stderr, "[tâches] retour au preset %s après « %s » : %v\n", prev, t.Name, err)
			}
		}()
	}

	p := strings.TrimSpace(t.Project)
	if p == "" || !projectExists(p) {
		p = defaultProjectSlug
	}
	setProjectOverride(p)
	defer setProjectOverride("")

	prompt := t.Prompt
	if t.Aidros {
		prompt = aidrosTaskPrompt(prompt)
	}
	report, err := conv.RunAutonomous(context.Background(), t.ID, t.Name, prompt, t.LastReport, taskCaps(t), 0)

	if err == ErrBusy || err == errModelLoading {
		return
	}
	recordTaskEnd(t.ID, start, report, err)
	if t.Aidros && err == nil {
		go conv.AidrosPost(report)
	}
}

func taskCaps(t Task) Caps {
	c := Caps{Agent: agentEnabled()}
	if !c.Agent {
		return c
	}
	if t.NoWeb {
		c.Internet = false
	} else {
		c.Internet = internetEnabled()
	}
	if t.Aidros {
		c.Mem, c.Aidros = MemOff, true
	} else if t.NoMem {
		c.Mem = MemOff
	} else if m := memMode(); m == MemOff {
		c.Mem = MemOnDemand
	} else {
		c.Mem = m
	}
	return c
}

func ensureTaskPreset(id string) error {
	return ensurePreset(id, 4*time.Minute)
}

func ensurePreset(id string, wait time.Duration) error {
	if id == "" {
		return nil
	}
	list, err := ListPresets()
	if err != nil {
		return err
	}
	var target *Preset
	for i := range list {
		if list[i].ID == id {
			target = &list[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("preset introuvable : %s", id)
	}
	if target.Active {
		return nil
	}
	if err := SwitchToPreset(target.Path); err != nil {
		return err
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if healthCheck() {
			return nil
		}
		time.Sleep(3 * time.Second)
	}
	return fmt.Errorf("le modèle n'a pas fini de charger après le changement de preset")
}

func recordTaskEnd(id string, start time.Time, report string, err error) {
	now := time.Now()
	cur, ok := getTask(id)
	if !ok {
		return
	}
	cur.LastDurMs = now.Sub(start).Milliseconds()
	cur.LastRun = now.UnixMilli()
	cur.NextRun = computeNextRun(cur.Schedule, cur.TZ, now)
	if isOnce(cur.Schedule) {
		cur.Enabled, cur.NextRun = false, 0
	}
	run := TaskRun{At: cur.LastRun, DurMs: cur.LastDurMs}
	if errors.Is(err, context.Canceled) {
		cur.LastOK = true
		cur.LastError = ""
		cur.LastReport = "(interrompue manuellement)"
		run.Status = "stopped"
	} else if err != nil {
		cur.LastOK = false
		cur.LastError = err.Error()
		run.Status, run.Error = "error", clipRunes(err.Error(), 500)
	} else {
		cur.LastOK = true
		cur.LastError = ""
		if len(report) > reportMax {
			report = report[:reportMax] + "…"
		}
		cur.LastReport = report
		run.Status, run.Report = "ok", report
	}
	cur.History = pushTaskRun(cur.History, run)
	_ = saveTask(cur)
}
