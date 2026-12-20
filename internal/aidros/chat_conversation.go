package aidros

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const maxLogEvents = 200000

type LogEvent struct {
	Seq   int            `json:"seq"`
	TS    int64          `json:"ts"`
	Delta map[string]any `json:"delta"`
}

type Conversation struct {
	mu   sync.Mutex
	cond *sync.Cond

	ID string `json:"id"`

	Project string `json:"project,omitempty"`

	Messages []Message  `json:"messages"`
	Log      []LogEvent `json:"log"`
	Seq      int        `json:"seq"`
	CtxUsed  int        `json:"ctx_used"`

	CompactCount int `json:"compact_count,omitempty"`

	ActiveTitle string `json:"active_title,omitempty"`
	ActiveFav   bool   `json:"active_fav,omitempty"`
	Mode        string `json:"mode,omitempty"`

	Generating    bool `json:"-"`
	genStart      time.Time
	pendingReplay bool
	cancel        context.CancelFunc
	epoch         int

	runningTaskID   string
	runningTaskName string

	queued []queuedMsg

	canalTurnToken int
}

type queuedMsg struct {
	text  string
	files []attachInfo
	caps  Caps
	temp  float64
}

var conv = func() *Conversation {
	c := &Conversation{ID: newSessionID()}
	c.cond = sync.NewCond(&c.mu)
	return c
}()

func LoadConversation() {
	var b []byte
	var err error
	for attempt := 0; attempt < 20; attempt++ {
		b, err = getStoreBytesErr(bkChat, "conversation")
		if err == nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[conv] conversation active illisible au démarrage (%v), repli sur une conversation vide ; copie de secours avant toute réécriture\n", err)
		convLoadSuspect.Store(true)
		return
	}
	if len(b) == 0 {
		if !memLocked() && len(getBytes(bkChat, "conversation")) > 0 {
			fmt.Fprintf(os.Stderr, "[conv] conversation active indéchiffrable au démarrage ; copie de secours avant toute réécriture\n")
			convLoadSuspect.Store(true)
		}
		return
	}
	conv.mu.Lock()
	defer conv.mu.Unlock()
	if err := json.Unmarshal(b, conv); err != nil {
		fmt.Fprintf(os.Stderr, "[conv] conversation active illisible (%v) ; copie de secours avant toute réécriture\n", err)
		convLoadSuspect.Store(true)
	}
	if conv.ID == "" {
		conv.ID = newSessionID()
	}
	if conv.Project == "" {
		conv.Project = activeProjectSlug()
	}
	conv.Mode = modeDuJour(conv.Mode)
	conv.ID = convIDDuJour(conv.ID)
	conv.Generating = false
	conv.cancel = nil
}

var convLoadSuspect atomic.Bool

func backupConvBlob() {
	raw, err := getBytesErr(bkChat, "conversation")
	if err != nil || len(raw) == 0 {
		return
	}
	key := "conversation.secours." + time.Now().Format("20060102-150405")
	if putBytes(bkChat, key, raw) == nil {
		fmt.Fprintf(os.Stderr, "[conv] copie de secours de la conversation enregistrée : %s (%d octets)\n", key, len(raw))
	}
}

func newSessionID() string { return fmt.Sprintf("%d", time.Now().UnixNano()) }

func reloadEncryptedStores() {
	conv.mu.Lock()
	empty := len(conv.Log) == 0
	conv.mu.Unlock()
	if empty {
		LoadConversation()
	}
}

func (c *Conversation) persist() {
	c.mu.Lock()
	c.Messages = repairToolPairs(c.Messages)
	refImagesInMessages(c.Messages)
	refVideosInMessages(c.Messages)
	b, err := json.Marshal(c)
	c.mu.Unlock()
	if err != nil {
		return
	}
	if convLoadSuspect.Swap(false) {
		backupConvBlob()
	}
	_ = putStoreBytes(bkChat, "conversation", b)
	c.upsertSessionMeta()
}

func (c *Conversation) appendDelta(epoch int, delta map[string]any) {
	c.mu.Lock()
	if c.epoch != epoch {
		c.mu.Unlock()
		return
	}
	c.Seq++
	c.Log = append(c.Log, LogEvent{Seq: c.Seq, TS: time.Now().UnixMilli(), Delta: delta})
	if len(c.Log) > maxLogEvents {
		c.Log = c.Log[len(c.Log)-maxLogEvents:]
	}
	c.cond.Broadcast()
	c.mu.Unlock()
}

func evToks(d map[string]any) int {
	switch v := d["toks"].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 1
}

func evTS0(d map[string]any, fallback int64) int64 {
	switch v := d["ts0"].(type) {
	case int64:
		return v
	case float64:
		return int64(v)
	}
	return fallback
}

func (c *Conversation) compactLogLocked() {
	if len(c.Log) < 2 {
		return
	}
	textKey := func(d map[string]any) string {
		if _, ok := d["content"].(string); ok {
			return "content"
		}
		if _, ok := d["reasoning_content"].(string); ok {
			return "reasoning_content"
		}
		return ""
	}
	out := make([]LogEvent, 0, len(c.Log))
	var buf strings.Builder
	bufKey := ""
	var cur LogEvent
	var toks int
	var ts0 int64
	var seq0 int
	flush := func() {
		if bufKey == "" {
			return
		}
		cur.Delta = map[string]any{bufKey: buf.String(), "toks": toks, "ts0": ts0, "seq0": seq0}
		out = append(out, cur)
		buf.Reset()
		bufKey, toks, ts0, seq0 = "", 0, 0, 0
	}
	for _, ev := range c.Log {
		if _, ok := deltaDuMode(ev.Delta, aidrosTaskDelta); ok {
			flush()
			continue
		}
		if tu, ok := ev.Delta["tool_used"].(map[string]any); ok {
			flush()
			if done, _ := tu["done"].(bool); done {
				if _, has := tu["shot"]; has {
					cp := make(map[string]any, len(tu))
					for k, v := range tu {
						if k != "shot" {
							cp[k] = v
						}
					}
					ev.Delta = map[string]any{"tool_used": cp}
				}
				out = append(out, ev)
			}
			continue
		}
		key := textKey(ev.Delta)
		if key == "" {
			flush()
			out = append(out, ev)
			continue
		}
		if bufKey != "" && bufKey != key {
			flush()
		}
		if bufKey == "" {
			bufKey = key
			cur = LogEvent{Seq: ev.Seq, TS: ev.TS}
			ts0 = evTS0(ev.Delta, ev.TS)
			seq0 = evSeq0(ev.Delta, ev.Seq)
		}
		buf.WriteString(ev.Delta[key].(string))
		cur.Seq, cur.TS = ev.Seq, ev.TS
		toks += evToks(ev.Delta)
	}
	flush()
	c.Log = out
}

func (c *Conversation) compactAndPublish(ctx context.Context, epoch int, phase string, msgs []Message, ctxUsed int, caps Caps) ([]Message, bool) {
	c.appendDelta(epoch, map[string]any{"compacting": true})
	compacted, changed := compactMessages(ctx, msgs, caps)
	c.appendDelta(epoch, map[string]any{"compacting": false})
	logCompact(phase, ctxUsed, msgs, compacted, changed)
	if !changed {
		c.appendDelta(epoch, map[string]any{"compact_noop": true})
		return msgs, false
	}
	if caps.Aidros {
		compacted = ensureAidrosContextFront(compacted)
	} else if caps.Agent && !caps.Terminal {
		compacted = remindReadMemPages(compacted, msgs)
		compacted = ensureMemIndexFront(compacted)
		compacted = ensureProjectContextFront(compacted)
		compacted = ensureTrackerIndexFront(compacted)
	}
	overhead := ctxUsed - estimateTokens(msgs)
	if overhead < 0 {
		overhead = 0
	}
	est := estimateTokens(compacted) + overhead
	c.mu.Lock()
	var count int
	if c.epoch == epoch {
		c.Messages = compacted
		c.CtxUsed = est
		c.CompactCount++
		count = c.CompactCount
	}
	c.mu.Unlock()
	c.appendDelta(epoch, map[string]any{"compacted": true})
	c.appendDelta(epoch, map[string]any{"ctx_used": est})
	c.appendDelta(epoch, map[string]any{"compact_count": count})
	return compacted, true
}

func (c *Conversation) state() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	turns := 0
	for _, ev := range c.Log {
		if _, ok := ev.Delta["user"]; ok {
			turns++
		}
	}
	var genElapsed int64
	if c.Generating && !c.genStart.IsZero() {
		genElapsed = time.Since(c.genStart).Milliseconds()
	}
	return map[string]any{
		"mode": c.Mode,
		"seq":  c.Seq, "generating": c.Generating, "ctx_used": c.CtxUsed, "turns": turns,
		"compact_count":   c.CompactCount,
		"gen_elapsed_ms":  genElapsed,
		"running_task":    c.runningTaskName,
		"running_task_id": c.runningTaskID,
		"sleeping":        aidrosSleeping.Load(),
	}
}

var ErrBusy = fmt.Errorf("génération en cours")

var errModelLoading = fmt.Errorf("⏳ Le modèle est encore en train de charger — réessaie dans quelques secondes.")

func (c *Conversation) StartTurn(text string, files []attachInfo, caps Caps, temperature float64) error {
	if !healthCheck() {
		return errModelLoading
	}
	c.mu.Lock()
	fresh := len(c.Messages) == 0
	c.mu.Unlock()
	if fresh {
		reconcileMemIndex()
	}
	recall := ""
	if caps.Aidros {
		c.mu.Lock()
		isAidros := convIDAdmis(c.ID)
		since := aidrosContextSince(c.Log, len(c.Messages) == 0 || aidrosIdleExpired(c.Log, time.Now()))
		c.mu.Unlock()
		if isAidros {
			recall = aidrosRecallFor(text, since)
		}
	}
	c.mu.Lock()
	if c.Generating {
		c.mu.Unlock()
		return ErrBusy
	}
	c.Generating = true
	c.genStart = time.Now()
	cancelLLMPrewarmForTurn()
	aidrosReflectAbort()
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	prompt := text
	if strings.TrimSpace(prompt) == "" {
		prompt = "Prends-en connaissance."
	}
	aidrosIdleCleared := false
	var aidrosOld []Message
	if caps.Aidros && convIDAdmis(c.ID) && len(c.Messages) > 0 && aidrosIdleExpired(c.Log, time.Now()) {
		aidrosOld = c.Messages
		c.Messages = nil
		c.CtxUsed = 0
		aidrosIdleCleared = true
	}
	if len(c.Messages) == 0 && caps.Aidros {
		c.Messages = append(c.Messages, aidrosContextMessage())
	} else if len(c.Messages) == 0 && caps.Agent && !caps.Terminal {
		if m, ok := projectContextMessage(); ok {
			c.Messages = append(c.Messages, m)
		}
		if m, ok := memIndexMessage(); ok {
			c.Messages = append(c.Messages, m)
		}
		if m, ok := trackerIndexMessage(); ok {
			c.Messages = append(c.Messages, m)
		}
	}
	if caps.Aidros {
		if aidrosIdleCleared {
			prompt = aidrosCarryNote(aidrosOld) + prompt
		}
		prompt = "[" + aidrosNow() + "] " + aidrosTakeNotes(len(c.Messages) <= 1) + prompt + recall
	}
	c.Messages = append(c.Messages, Message{Role: "user", Content: userMessageContent(files, prompt)})
	epoch := c.epoch
	c.mu.Unlock()
	if aidrosIdleCleared {
		aidrosReflectBeforeClear(aidrosOld)
		c.appendDelta(epoch, map[string]any{"ctx_cleared": true})
	}

	delta := map[string]any{"user": text}
	if len(files) > 0 {
		delta["files"] = files
	}
	c.appendDelta(epoch, delta)
	c.persist()
	if temperature == 0 {
		temperature = 0.7
	}
	llmTurnsActive.Add(1)
	go c.generate(ctx, caps, temperature, epoch)
	return nil
}

func (c *Conversation) EnqueueOrStart(text string, files []attachInfo, caps Caps, temperature float64) (bool, error) {
	c.mu.Lock()
	if c.Generating {
		c.queued = append(c.queued, queuedMsg{text: text, files: files, caps: caps, temp: temperature})
		c.mu.Unlock()
		return true, nil
	}
	c.mu.Unlock()
	err := c.StartTurn(text, files, caps, temperature)
	if errors.Is(err, ErrBusy) {
		c.mu.Lock()
		c.queued = append(c.queued, queuedMsg{text: text, files: files, caps: caps, temp: temperature})
		c.mu.Unlock()
		c.startQueuedIfAny()
		return true, nil
	}
	return false, err
}

func (c *Conversation) drainQueued(epoch int) []Message {
	c.mu.Lock()
	if c.epoch != epoch || len(c.queued) == 0 {
		c.mu.Unlock()
		return nil
	}
	items := c.queued
	c.queued = nil
	c.mu.Unlock()

	var out []Message
	for _, q := range items {
		delta := map[string]any{"user": q.text}
		if len(q.files) > 0 {
			delta["files"] = q.files
		}
		c.appendDelta(epoch, delta)
		prompt := q.text
		if strings.TrimSpace(prompt) == "" {
			prompt = "Prends-en connaissance."
		}
		if q.caps.Aidros {
			prompt = "[" + aidrosNow() + "] " + aidrosTakeNotes(false) + prompt
		}
		out = append(out, Message{Role: "user", Content: userMessageContent(q.files, prompt)})
	}
	return out
}

func (c *Conversation) startQueuedIfAny() {
	c.mu.Lock()
	if c.Generating || len(c.queued) == 0 {
		c.mu.Unlock()
		return
	}
	q := c.queued[0]
	c.queued = c.queued[1:]
	c.mu.Unlock()
	if err := c.StartTurn(q.text, q.files, q.caps, q.temp); err != nil {
		c.mu.Lock()
		epoch := c.epoch
		c.mu.Unlock()
		c.appendDelta(epoch, map[string]any{"error": err.Error()})
		c.startQueuedIfAny()
	}
}

func (c *Conversation) generate(ctx context.Context, caps Caps, temperature float64, epoch int) {
	turnStart := time.Now()
	turnPreset := activePresetName()
	defer func() {
		llmTurnsActive.Add(-1)
		c.mu.Lock()
		stale := c.epoch != epoch
		if !stale {
			c.Generating = false
			c.cancel = nil
		}
		c.mu.Unlock()
		if stale {
			return
		}
		c.appendDelta(epoch, map[string]any{"turn_done": true, "elapsed_ms": time.Since(turnStart).Milliseconds(), "preset": turnPreset})
		c.mu.Lock()
		c.compactLogLocked()
		c.pageOutLocked()
		c.mu.Unlock()
		c.persist()
		if hasPushSubs() && ctx.Err() == nil {
			go sendPushToAll("Aidros", "Réponse prête · "+fmtDurFR(time.Since(turnStart)))
		}
		if ctx.Err() != nil {
			c.mu.Lock()
			c.queued = nil
			c.mu.Unlock()
			return
		}
		c.startQueuedIfAny()
	}()

	c.mu.Lock()
	msgs := append([]Message(nil), c.Messages...)
	ctxUsed := c.CtxUsed
	c.mu.Unlock()

	if compactWouldTrigger(msgs, ctxUsed) {
		if out, changed := c.compactAndPublish(ctx, epoch, "début-tour", msgs, ctxUsed, caps); changed {
			msgs = out
		}
	}

	final := msgs
	if !caps.Agent || caps.Terminal {
		final = dropProjectSystem(msgs)
	}
	if sp := readSysPrompt(); sp != "" && caps.Agent && !caps.Terminal {
		final = append([]Message{{Role: "system", Content: sp}}, msgs...)
	}

	var newBase []Message
	var content strings.Builder
	var rulesF *aidrosStreamFilter
	if caps.Aidros {
		rulesF = newAidrosStreamFilter(aidrosRules())
	}
	flushRules := func() {
		if t := rulesF.Flush(); t != "" {
			content.WriteString(t)
			c.appendDelta(epoch, map[string]any{"content": t})
		}
	}
	extra, _ := runChat(ctx, InjectSkills(final, caps), temperature, caps, func(ev StreamEvent) bool {
		switch {
		case ev.Err != nil:
			if ctx.Err() != nil {
				c.appendDelta(epoch, map[string]any{"content": "\n\n_Génération interrompue._"})
			} else {
				c.appendDelta(epoch, map[string]any{"error": ev.Err.Error()})
			}
		case ev.ToolUsed != nil:
			flushRules()
			content.Reset()
			tu := map[string]any{
				"name": ev.ToolUsed.Name, "label": ev.ToolUsed.Label,
				"result": ev.ToolUsed.Result, "done": ev.ToolUsed.Done, "typing": ev.ToolUsed.Typing,
			}
			if ev.ToolUsed.ResultChars > 0 {
				tu["result_chars"] = ev.ToolUsed.ResultChars
			}
			if ev.ToolUsed.ResultID != "" {
				tu["result_id"] = ev.ToolUsed.ResultID
			}
			if ev.ToolUsed.Desc != "" {
				tu["desc"] = ev.ToolUsed.Desc
			}
			if ev.ToolUsed.Shot != "" {
				tu["shot"] = ev.ToolUsed.Shot
			}
			if ev.ToolUsed.Body != "" {
				tu["body"] = ev.ToolUsed.Body
			}
			if len(ev.ToolUsed.Diff) > 0 {
				tu["diff"] = ev.ToolUsed.Diff
				tu["added"] = ev.ToolUsed.Added
				tu["removed"] = ev.ToolUsed.Removed
			}
			if ev.ToolUsed.ArgToks > 0 {
				tu["arg_toks"] = ev.ToolUsed.ArgToks
			}
			c.appendDelta(epoch, map[string]any{"tool_used": tu})
		case ev.NewHistory != nil:
			base := ev.NewHistory
			for len(base) > 0 && base[0].Role == "system" {
				base = base[1:]
			}
			if caps.Aidros {
				base = ensureAidrosContextFront(base)
			} else if caps.Agent && !caps.Terminal {
				base = ensureMemIndexFront(base)
				base = ensureProjectContextFront(base)
				base = ensureTrackerIndexFront(base)
			}
			newBase = append([]Message(nil), base...)
			c.mu.Lock()
			cc := -1
			if c.epoch == epoch {
				c.CompactCount++
				cc = c.CompactCount
			}
			c.mu.Unlock()
			if cc >= 0 {
				c.appendDelta(epoch, map[string]any{"compact_count": cc})
			}
		case ev.Compacting != nil:
			c.appendDelta(epoch, map[string]any{"compacting": *ev.Compacting})
		case ev.Stats != nil:
			if ev.Stats.PromptTokensTotal > 0 {
				c.mu.Lock()
				if c.epoch == epoch {
					c.CtxUsed = ev.Stats.PromptTokensTotal + ev.Stats.GenTokens
				}
				c.mu.Unlock()
			}
			c.appendDelta(epoch, map[string]any{"stats": ev.Stats})
		case ev.DropReasoning:
			c.appendDelta(epoch, map[string]any{"drop_reasoning": true})
		case ev.Reasoning != "":
			c.appendDelta(epoch, map[string]any{"reasoning_content": ev.Reasoning})
		case ev.Content != "":
			if t := rulesF.Push(ev.Content); t != "" {
				content.WriteString(t)
				c.appendDelta(epoch, map[string]any{"content": t})
			}
		}
		return true
	}, func() []Message { return c.drainQueued(epoch) })
	flushRules()

	c.mu.Lock()
	if c.epoch == epoch {
		if newBase != nil {
			c.Messages = newBase
		}
		c.Messages = append(c.Messages, extra...)
		if s := content.String(); strings.TrimSpace(s) != "" {
			c.Messages = append(c.Messages, Message{Role: "assistant", Content: s})
		}
	}
	msgs = append([]Message(nil), c.Messages...)
	ctxUsed = c.CtxUsed
	stale := c.epoch != epoch
	c.mu.Unlock()

	if caps.Aidros && !stale && ctx.Err() == nil {
		aidrosLogExchange(aidrosTurnUserText(msgs), aidrosVisibleAnswer(extra, content.String()))
		read := append(aidrosFichesRead(extra), aidrosTakeRecalled()...)
		aidrosReflectNoteTurn(caps, temperature, aidrosTurnUserText(msgs), aidrosRuleViolations(content.String()), read, aidrosToolCallCount(extra))
	}

	if stale || ctx.Err() != nil || !compactWouldTrigger(msgs, ctxUsed) {
		return
	}
	c.compactAndPublish(context.Background(), epoch, "fin-tour", msgs, ctxUsed, caps)
}

func (c *Conversation) CompactNow() error {
	if !healthCheck() {
		return errModelLoading
	}
	c.mu.Lock()
	if c.Generating {
		c.mu.Unlock()
		return ErrBusy
	}
	c.Generating = true
	c.genStart = time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	msgs := append([]Message(nil), c.Messages...)
	lastReal := c.CtxUsed
	epoch := c.epoch
	c.mu.Unlock()

	go func() {
		defer func() {
			c.mu.Lock()
			if c.epoch == epoch {
				c.Generating = false
				c.cancel = nil
			}
			c.mu.Unlock()
		}()
		if _, changed := c.compactAndPublish(ctx, epoch, "manuel", msgs, lastReal, Caps{}); changed {
			c.persist()
		}
	}()
	return nil
}

func (c *Conversation) Stop() {
	c.mu.Lock()
	cancel := c.cancel
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (c *Conversation) isGenerating() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Generating
}

func (c *Conversation) Reset() {
	c.mu.Lock()
	taskRunning := c.runningTaskID != ""
	cancel := c.cancel
	c.mu.Unlock()
	if !taskRunning && cancel != nil {
		cancel()
	}
	c.mu.Lock()
	c.Messages = nil
	c.Log = nil
	c.Seq = 0
	c.CtxUsed = 0
	c.CompactCount = 0
	c.ID = newSessionID()
	c.ActiveTitle = ""
	c.ActiveFav = false
	c.Mode = ""
	c.epoch++
	c.pendingReplay = false
	c.queued = nil
	if !taskRunning {
		c.Generating = false
		c.cancel = nil
	}
	c.cond.Broadcast()
	c.mu.Unlock()
	c.persist()
}

func evSeq0(d map[string]any, fallback int) int {
	switch v := d["seq0"].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return fallback
}

func decorateEvent(ev LogEvent, from int) map[string]any {
	out := map[string]any{"seq": ev.Seq, "ts": ev.TS}
	for k, v := range ev.Delta {
		out[k] = v
	}
	if isTextDelta(ev.Delta) && evSeq0(ev.Delta, ev.Seq) <= from {
		out["replace"] = true
	}
	return out
}

func isTextDelta(d map[string]any) bool {
	if _, ok := d["content"].(string); ok {
		return true
	}
	_, ok := d["reasoning_content"].(string)
	return ok
}

func coalesceReplay(events []LogEvent, from int) []map[string]any {
	var out []map[string]any
	var buf strings.Builder
	bufKey := ""
	var bufSeq, bufToks, bufSeq0 int
	var bufTs0, bufTs int64
	flush := func() {
		if bufKey == "" {
			return
		}
		m := map[string]any{bufKey: buf.String(), "seq": bufSeq, "ts": bufTs, "ts0": bufTs0, "toks": bufToks, "seq0": bufSeq0}
		if bufSeq0 <= from {
			m["replace"] = true
		}
		out = append(out, m)
		buf.Reset()
		bufKey, bufSeq, bufToks, bufTs0, bufTs, bufSeq0 = "", 0, 0, 0, 0, 0
	}
	var pendingTool map[string]any
	flushTool := func() {
		if pendingTool != nil {
			out = append(out, pendingTool)
			pendingTool = nil
		}
	}
	for _, ev := range events {
		if ev.Seq <= from {
			continue
		}
		_, isTool := ev.Delta["tool_used"].(map[string]any)
		key := ""
		if s, ok := ev.Delta["content"].(string); ok {
			key, _ = "content", s
		} else if s, ok := ev.Delta["reasoning_content"].(string); ok {
			key, _ = "reasoning_content", s
		}
		if key != "" {
			if bufKey != "" && bufKey != key {
				flush()
			}
			if bufKey == "" {
				bufKey, bufTs0, bufSeq0 = key, evTS0(ev.Delta, ev.TS), evSeq0(ev.Delta, ev.Seq)
			}
			buf.WriteString(ev.Delta[key].(string))
			bufSeq, bufTs = ev.Seq, ev.TS
			bufToks += evToks(ev.Delta)
			continue
		}
		flush()
		m := map[string]any{"seq": ev.Seq, "ts": ev.TS}
		for k, v := range ev.Delta {
			m[k] = v
		}
		if isTool {
			tu, _ := ev.Delta["tool_used"].(map[string]any)
			done, _ := tu["done"].(bool)
			if done {
				pendingTool = nil
				out = append(out, m)
			} else {
				pendingTool = m
			}
			continue
		}
		out = append(out, m)
	}
	flush()
	flushTool()
	return out
}

const historyTailDefault = 20

func historyCut(log []LogEvent, tail int) (int, int) {
	if tail <= 0 {
		return 0, 0
	}
	seen := 0
	for i := len(log) - 1; i >= 0; i-- {
		if _, ok := log[i].Delta["user"]; !ok {
			continue
		}
		seen++
		if seen == tail {
			hidden := 0
			for _, ev := range log[:i] {
				if _, ok := ev.Delta["user"]; ok {
					hidden++
				}
			}
			if hidden == 0 {
				return 0, 0
			}
			return log[i].Seq - 1, hidden
		}
	}
	return 0, 0
}

func tailCut(log []LogEvent, convID string, tail int) (int, int) {
	cut, hidden := historyCut(log, tail)
	if paged(convID) && len(log) > 0 {
		if extra := pagedTurns(pageKeys(convID)); extra > 0 {
			if hidden == 0 {
				cut = log[0].Seq - 1
			}
			hidden += extra
		}
	}
	return cut, hidden
}

func (c *Conversation) historyHead(hidden, before int) []map[string]any {
	c.mu.Lock()
	ctxUsed, cc := c.CtxUsed, c.CompactCount
	c.mu.Unlock()
	return []map[string]any{{"history_more": hidden, "before": before}, {"ctx_used": ctxUsed}, {"compact_count": cc}}
}

func (c *Conversation) Subscribe(ctx context.Context, from int, convID string, emit func(map[string]any) bool) {
	c.SubscribeTail(ctx, from, convID, -1, emit)
}

func (c *Conversation) SubscribeTail(ctx context.Context, from int, convID string, tail int, emit func(map[string]any) bool) {
	go func() {
		<-ctx.Done()
		c.mu.Lock()
		c.cond.Broadcast()
		c.mu.Unlock()
	}()

	if !emit(map[string]any{"pad": strings.Repeat("·", 2048)}) {
		return
	}

	c.mu.Lock()
	snapshot := append([]LogEvent(nil), c.Log...)
	epoch := c.epoch
	curID, curMode := c.ID, c.Mode
	c.mu.Unlock()
	staleConv := from > 0 && convID != "" && convID != curID
	if n := len(snapshot); n > 0 && from > snapshot[n-1].Seq {
		from = 0
		staleConv = true
	}
	if staleConv {
		from = 0
		if !emit(map[string]any{"reset": true, "replay": true, "id": curID, "mode": curMode}) {
			return
		}
	}
	if from == 0 && tail > 0 {
		if cut, hidden := tailCut(snapshot, curID, tail); hidden > 0 {
			from = cut
			for _, ev := range c.historyHead(hidden, cut+1) {
				if !emit(ev) {
					return
				}
			}
		}
	}
	last := from
	for _, ev := range coalesceReplay(snapshot, from) {
		if ctx.Err() != nil {
			return
		}
		if !emit(ev) {
			return
		}
		if s, ok := ev["seq"].(int); ok {
			last = s
		}
	}
	if !emit(map[string]any{"caught_up": true, "id": curID}) {
		return
	}
	if !emit(map[string]any{"pad": strings.Repeat("·", 16384)}) {
		return
	}

	awaitingCaughtUp := false
	c.mu.Lock()
	for {
		if ctx.Err() != nil {
			c.mu.Unlock()
			return
		}
		if c.epoch != epoch {
			epoch = c.epoch
			last = 0
			replay := c.pendingReplay
			rid, rmode := c.ID, c.Mode
			cut, hidden := 0, 0
			if replay && tail >= 0 {
				cut, hidden = tailCut(c.Log, rid, historyTailDefault)
			}
			c.mu.Unlock()
			if !emit(map[string]any{"reset": true, "replay": replay, "id": rid, "mode": rmode}) {
				return
			}
			if hidden > 0 {
				last = cut
				for _, ev := range c.historyHead(hidden, cut+1) {
					if !emit(ev) {
						return
					}
				}
			}
			awaitingCaughtUp = replay
			c.mu.Lock()
			continue
		}
		i := sort.Search(len(c.Log), func(i int) bool { return c.Log[i].Seq > last })
		var pending []LogEvent
		if i < len(c.Log) {
			pending = append(pending, c.Log[i:]...)
		}
		if len(pending) == 0 {
			if awaitingCaughtUp {
				awaitingCaughtUp = false
				cid := c.ID
				c.mu.Unlock()
				if !emit(map[string]any{"caught_up": true, "id": cid}) {
					return
				}
				c.mu.Lock()
				continue
			}
			c.cond.Wait()
			continue
		}
		lastEmitted := last
		last = pending[len(pending)-1].Seq
		c.mu.Unlock()
		for _, ev := range pending {
			if !emit(decorateEvent(ev, lastEmitted)) {
				return
			}
		}
		c.mu.Lock()
	}
}

func dropProjectSystem(msgs []Message) []Message {
	out := make([]Message, 0, len(msgs))
	for _, m := range msgs {
		if !isProjectSystem(m) {
			out = append(out, m)
		}
	}
	return out
}
