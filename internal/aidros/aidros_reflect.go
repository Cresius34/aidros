package aidros

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	aidrosReflectBatch   = 3
	aidrosReflectMaxIter = 8
)

var aidrosReflectSoon, aidrosReflectLater = func() (time.Duration, time.Duration) {
	if n, err := strconv.Atoi(os.Getenv("AJEAN_JEAN_REFLECT_DELAY")); err == nil && n > 0 {
		return time.Duration(n) * time.Second, time.Duration(n) * time.Second
	}
	return 2 * time.Minute, 15 * time.Minute
}()

var jeanReflectUrgent = func() time.Duration {
	if n, err := strconv.Atoi(os.Getenv("AJEAN_JEAN_REFLECT_DELAY")); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return 45 * time.Second
}()

type aidrosReflectKey struct{}

func isAidrosReflecting(ctx context.Context) bool {
	v, _ := ctx.Value(aidrosReflectKey{}).(bool)
	return v
}

func aidrosReflectAllowed(name string) bool {
	switch name {
	case "aidros_search", "aidros_remember", "aidros_forget", "aidros_note", "aidros_save", "aidros_read", "aidros_lesson", "aidros_patch", "aidros_merge", "aidros_rule":
		return true
	}
	return false
}

var aidrosReflect struct {
	mu         sync.Mutex
	pending    int
	caps       Caps
	temp       float64
	timer      *time.Timer
	cancel     context.CancelFunc
	corr       int
	corrMsg    []string
	lastFiches []string
	orphan     []Message
	orphanN    int
	work       int
}

func aidrosReflectEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(ReadConfig()["JEAN_REFLECT"])) {
	case "off", "false", "0", "no", "non":
		return false
	}
	return true
}

func aidrosReflectNoteTurn(caps Caps, temp float64, userText string, violations []string, fichesRead []string, toolCalls int) {
	if !aidrosReflectEnabled() {
		return
	}
	aidrosReflect.mu.Lock()
	defer aidrosReflect.mu.Unlock()
	aidrosReflect.pending++
	aidrosReflect.caps, aidrosReflect.temp = caps, temp
	for _, v := range violations {
		aidrosReflect.corr = aidrosCorrRepeat
		aidrosReflect.corrMsg = append(aidrosReflect.corrMsg, "[harness check] "+v)
	}
	k := aidrosCorrectionKind(userText)
	if k != aidrosCorrNone && len(aidrosReflect.lastFiches) > 0 {
		aidrosNoteFicheCorrected(aidrosReflect.lastFiches)
		aidrosReflect.corrMsg = append(aidrosReflect.corrMsg, "[harness check] This correction came right after you followed fiche(s) "+strings.Join(aidrosReflect.lastFiches, ", ")+": fix that fiche (aidros_patch) so that following it gives what the user wanted.")
	}
	aidrosReflect.lastFiches = fichesRead
	aidrosReflect.work = max(aidrosReflect.work, toolCalls)
	if k != aidrosCorrNone {
		aidrosReflect.corr = max(aidrosReflect.corr, k)
		aidrosReflect.corrMsg = append(aidrosReflect.corrMsg, clipRunes(aidrosStripNow(userText), 400))
		if len(aidrosReflect.corrMsg) > 5 {
			aidrosReflect.corrMsg = aidrosReflect.corrMsg[len(aidrosReflect.corrMsg)-5:]
		}
	}
	aidrosConsolidateArmLocked(aidrosConsolidateDelay())
	aidrosReflectArmLocked()
}

func aidrosReflectArmLocked() {
	d := aidrosReflectLater
	if aidrosReflect.pending >= aidrosReflectBatch {
		d = aidrosReflectSoon
	}
	if aidrosReflect.orphan != nil && aidrosReflectSoon < d {
		d = aidrosReflectSoon
	}
	if (aidrosReflect.corr != aidrosCorrNone || aidrosReflect.work >= jeanWorkCalls) && jeanReflectUrgent < d {
		d = jeanReflectUrgent
	}
	if aidrosReflect.timer != nil {
		aidrosReflect.timer.Stop()
	}
	aidrosReflect.timer = time.AfterFunc(d, runAidrosReflect)
}

func aidrosReflectAbort() {
	aidrosReflect.mu.Lock()
	defer aidrosReflect.mu.Unlock()
	if aidrosReflect.cancel != nil {
		aidrosReflect.cancel()
		aidrosReflect.cancel = nil
	}
	if aidrosReflect.pending > 0 || aidrosReflect.orphan != nil {
		aidrosReflectArmLocked()
	}
}

func runAidrosReflect() {
	c := conv
	c.mu.Lock()
	busy, isAidros := c.Generating, convIDAdmis(c.ID)
	msgs := append([]Message(nil), c.Messages...)
	ctxUsed := c.CtxUsed
	c.mu.Unlock()
	aidrosReflect.mu.Lock()
	pending, caps, temp := aidrosReflect.pending, aidrosReflect.caps, aidrosReflect.temp
	corr, corrMsg := aidrosReflect.corr, append([]string(nil), aidrosReflect.corrMsg...)
	work := aidrosReflect.work
	orphan := aidrosReflect.orphan != nil
	if orphan {
		msgs, pending, isAidros, ctxUsed = aidrosReflect.orphan, aidrosReflect.orphanN, true, 0
	}
	if pending == 0 || aidrosReflect.cancel != nil {
		aidrosReflect.mu.Unlock()
		return
	}
	switch {
	case !isAidros || len(msgs) == 0:
		aidrosReflect.pending = 0
		aidrosReflect.mu.Unlock()
		return
	case busy || !healthCheck() || compactWouldTrigger(msgs, ctxUsed):
		aidrosReflectArmLocked()
		aidrosReflect.mu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	ctx = context.WithValue(ctx, aidrosReflectKey{}, true)
	aidrosReflect.cancel = cancel
	aidrosReflect.mu.Unlock()
	defer cancel()

	final := msgs
	if sp := readSysPrompt(); sp != "" {
		final = append([]Message{{Role: "system", Content: sp}}, msgs...)
	}
	shown, users := pending, 0
	for _, m := range msgs {
		if m.Role == "user" {
			users++
		}
	}
	if shown > users {
		shown = users
	}
	final = append(final, Message{Role: "user", Content: aidrosWorkBrief(work) + aidrosReflectPrompt(shown, corr, corrMsg)})

	r := aidrosSilentRun(ctx, cancel, InjectSkills(final, caps), caps, temp, aidrosReflectMaxIter, "révision")
	used, iter, err := r.used, r.iter, r.err

	aidrosReflect.mu.Lock()
	aborted := ctx.Err() == context.Canceled && iter < aidrosReflectMaxIter
	if aidrosReflect.cancel != nil {
		aidrosReflect.cancel = nil
	}
	if aborted || (err != nil && iter == 0) {
		aidrosReflect.mu.Unlock()
		return
	}
	if orphan {
		aidrosReflect.orphan, aidrosReflect.orphanN = nil, 0
		if aidrosReflect.pending > 0 {
			aidrosReflectArmLocked()
		}
	} else {
		aidrosReflect.pending -= pending
	}
	aidrosReflect.work = 0
	if len(aidrosReflect.corrMsg) <= len(corrMsg) {
		aidrosReflect.corr, aidrosReflect.corrMsg = aidrosCorrNone, nil
	} else {
		aidrosReflect.corrMsg = aidrosReflect.corrMsg[len(corrMsg):]
	}
	if aidrosReflect.pending < 0 {
		aidrosReflect.pending = 0
	}
	aidrosReflect.mu.Unlock()

	if len(used) > 0 {
		aidrosMu.Lock()
		_ = aidrosAppendLocked("revision", "Révision de la mémoire ("+fmt.Sprint(pending)+" échanges) : "+strings.Join(used, " · "))
		aidrosMu.Unlock()
	}
	fmt.Fprintf(os.Stderr, "[aidros] révision : %d échange(s), %d écriture(s), prompt %d tokens dont %d calculés\n", pending, len(used), r.totalToks, r.newToks)
}

type jeanSilent struct {
	used               []string
	said               string
	iter               int
	newToks, totalToks int
	err                error
	notes              []string
}

func aidrosSilentRun(ctx context.Context, cancel context.CancelFunc, msgs []Message, caps Caps, temp float64, maxIter int, tag string) jeanSilent {
	var r jeanSilent
	var said strings.Builder
	debug := os.Getenv("AJEAN_JEAN_REFLECT_DEBUG") != ""
	_, r.err = runChat(ctx, msgs, temp, caps, func(ev StreamEvent) bool {
		if ev.Stats != nil {
			r.newToks += ev.Stats.PromptTokens
			if r.totalToks == 0 {
				r.totalToks = ev.Stats.PromptTokensTotal
			}
		}
		if ev.ToolUsed != nil {
			said.Reset()
		}
		if ev.Content != "" {
			said.WriteString(ev.Content)
		}
		if ev.ToolUsed != nil && ev.ToolUsed.Done {
			r.iter++
			if debug {
				fmt.Fprintf(os.Stderr, "[aidros] %s → %s %s : %s\n", tag, ev.ToolUsed.Name, ev.ToolUsed.Label, clipRunes(ev.ToolUsed.Result, 200))
			}
			if (aidrosReflectAllowed(ev.ToolUsed.Name) || ev.ToolUsed.Name == "write" || ev.ToolUsed.Name == "edit") && ev.ToolUsed.Name != "aidros_search" && ev.ToolUsed.Name != "aidros_read" &&
				strings.HasPrefix(ev.ToolUsed.Result, "[ok]") {
				r.used = append(r.used, ev.ToolUsed.Name+" "+ev.ToolUsed.Label)
				if n := aidrosNoteFor(ev.ToolUsed.Name, ev.ToolUsed.Label); n != "" {
					r.notes = append(r.notes, n)
				}
			}
			if r.iter >= maxIter {
				cancel()
			}
		}
		return true
	}, nil)
	r.said = strings.TrimSpace(said.String())
	aidrosQueueNotes(r.notes)
	if debug && r.said != "" {
		fmt.Fprintf(os.Stderr, "[aidros] %s, réponse : %s\n", tag, clipRunes(r.said, 300))
	}
	return r
}

func aidrosReflectPrompt(n, corr int, corrMsg []string) string {
	return aidrosCorrectionBrief(corr, corrMsg) + fmt.Sprintf(`[MEMORY REVIEW. Silent: the user will not see this message nor your answer.]
Look back at the last %d exchange(s) of this conversation and save only what will still matter in a month:
1. A lasting fact about the user that is new or changed (person, date, preference, habit, project) and not already in your profile → aidros_remember.
2. A lesson: the user corrected you, a method failed before the one that worked, or you hit a quirk worth knowing → aidros_lesson (with fiche=<name> if it is about a fiche).
3. A procedure: steps you worked out, or how the user wants a recurring task done (where, format, rules) → aidros_save a fiche (steps + pitfalls), not a lesson. A fiche that turned out wrong or incomplete → aidros_patch it.
4. A list the user keeps updating (todo, shopping list…) that lives in journal notes or nowhere durable → put its CURRENT state in one fiche (aidros_save), to be updated in place from now on.
Write only what was actually said or shown, never a guess or a generalization (a sister you will visit on Saturday is not "visits her often").
Never save your own interpretation as a fact (a possible typo is not a nickname). When the user and a tool result disagree, note both as they are, never a rule that ignores the error.
A pitfall goes in the fiche of the task it is about; skip it if a fiche or lesson already says it. No password, key or token in the profile: those go in the service's fiche.
Do NOT save: small talk, one-off details, what is already in your profile, lessons or fiches (the journal already keeps every exchange). Most of the time there is nothing or one thing to save: that is fine.
Do not answer the user. When done, reply with just: OK`, n)
}

const aidrosTaskReviewMaxIter = 5

func aidrosTaskWorthReview(extra []Message) bool {
	calls := 0
	for _, m := range extra {
		calls += len(m.ToolCalls)
		if m.Role == "tool" {
			t := msgText(m)
			if strings.HasPrefix(t, "[erreur]") || strings.Contains(t, "exit: 1") || strings.Contains(t, "Traceback") {
				return true
			}
		}
	}
	return calls >= 3
}

func aidrosReviewTask(parent context.Context, base, extra []Message, report string, caps Caps, temp float64) {
	ctx, cancel := context.WithTimeout(parent, 3*time.Minute)
	defer cancel()
	ctx = context.WithValue(ctx, aidrosReflectKey{}, true)
	msgs := append(append([]Message(nil), base...), extra...)
	if report != "" {
		msgs = append(msgs, Message{Role: "assistant", Content: report})
	}
	msgs = append(msgs, Message{Role: "user", Content: aidrosTaskReviewPrompt})
	r := aidrosSilentRun(ctx, cancel, msgs, caps, temp, aidrosTaskReviewMaxIter, "révision de tâche")
	if len(r.used) > 0 {
		aidrosMu.Lock()
		_ = aidrosAppendLocked("revision", "Révision après tâche : "+strings.Join(r.used, " · "))
		aidrosMu.Unlock()
	}
	fmt.Fprintf(os.Stderr, "[aidros] révision de tâche : %d écriture(s), prompt %d tokens dont %d calculés\n", len(r.used), r.totalToks, r.newToks)
}

const aidrosTaskReviewPrompt = `[TASK REVIEW. Silent: nobody reads this.]
Look at the task you just ran. Did something fail before you found what works, or did you discover a better or required way to do it?
- If this task follows a fiche → fix it with aidros_patch, or add the pitfall with aidros_lesson fiche=<name>.
- A reusable procedure you had to work out → aidros_save a fiche (steps + pitfalls).
- A general rule worth remembering → aidros_lesson.
Only what will make the next run faster or safer. Nothing to learn is the usual case. When done, reply with just: OK`

const jeanWorkCalls = 5

func aidrosWorkBrief(calls int) string {
	if calls < jeanWorkCalls {
		return ""
	}
	return fmt.Sprintf("[PRIORITY] One of these requests took you %d tool calls: you had to find your way. "+
		"If the user may ask it again (or something similar), save the DIRECT path as a fiche now (aidros_save, or aidros_patch the existing fiche): "+
		"the exact steps, commands, URLs, file names and values that worked, in order, without the dead ends, plus a pitfalls section for what failed. Never store results that change (views, prices, counts): only how to get them. "+
		"Name it after the request (e.g. youtube-stats), with a 'when' line matching how the user asks. "+
		"If a script did the job, it must live in your SCRIPTS folder (durable; the workspace can be wiped): if it is only in the workspace or was a one-off command, copy the exact version that worked (from this conversation, unchanged) into a NEW file of your scripts folder (creating is allowed there during this review; changing an existing script is not, you cannot test it here), then give its exact command in the fiche. If an existing script needs a fix, write that fix in the fiche instead: you will apply and test it next time. "+
		"Next time you must answer it in one or two calls.\n\n", calls)
}

func aidrosReflectBeforeClear(old []Message) {
	aidrosReflect.mu.Lock()
	defer aidrosReflect.mu.Unlock()
	if aidrosReflect.pending == 0 || len(old) == 0 {
		return
	}
	if aidrosReflect.orphan != nil {
		aidrosReflect.orphanN = 0
	}
	aidrosReflect.orphan = append([]Message(nil), old...)
	aidrosReflect.orphanN = aidrosReflect.pending
	aidrosReflect.pending = 0
	if aidrosReflect.timer != nil {
		aidrosReflect.timer.Stop()
	}
	aidrosReflect.timer = time.AfterFunc(2*time.Second, runAidrosReflect)
}

func aidrosReflectScriptWrite(ctx context.Context, tool string, args map[string]any) bool {
	if tool != "write" {
		return false
	}
	f, _ := args["file"].(string)
	if strings.TrimSpace(f) == "" {
		return false
	}
	if !strings.ContainsAny(f, `/\`) {
		args["file"] = filepath.Join(aidrosScriptsDir(), f)
		f = args["file"].(string)
	}
	p := resolveSpacePath(ctx, f)
	rel, err := filepath.Rel(aidrosScriptsDir(), p)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return false
	}
	_, statErr := os.Stat(p)
	return os.IsNotExist(statErr)
}

var aidrosReflectReadRe = regexp.MustCompile(`^(?:type|cat)\s+"?([^"&|<>;]+?)"?\s*$`)

func aidrosReflectReadFile(ctx context.Context, tool string, args map[string]any) bool {
	if tool != "bash" {
		return false
	}
	cmd, _ := args["command"].(string)
	if aidrosReflectCopyOK(ctx, strings.TrimSpace(cmd)) {
		return true
	}
	m := aidrosReflectReadRe.FindStringSubmatch(strings.TrimSpace(cmd))
	if m == nil {
		return false
	}
	p := resolveSpacePath(ctx, m[1])
	for _, root := range []string{aidrosWorkspace(), aidrosScriptsDir()} {
		if rel, err := filepath.Rel(root, p); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			return true
		}
	}
	return false
}

var aidrosReflectCopyRe = regexp.MustCompile(`(?i)^(?:copy|cp)(?:\s+/y)?\s+("[^"]+"|[^\s"&|<>;]+)\s+("[^"]+"|[^\s"&|<>;]+)\s*$`)

func aidrosReflectCopyOK(ctx context.Context, cmd string) bool {
	m := aidrosReflectCopyRe.FindStringSubmatch(cmd)
	if m == nil {
		return false
	}
	src := resolveSpacePath(ctx, strings.Trim(m[1], `"`))
	dst := resolveSpacePath(ctx, strings.Trim(m[2], `"`))
	in := func(root, p string) bool {
		rel, err := filepath.Rel(root, p)
		return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
	}
	if !in(aidrosWorkspace(), src) || !in(aidrosScriptsDir(), dst) {
		return false
	}
	_, err := os.Stat(dst)
	return os.IsNotExist(err)
}
