package aidros

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	aidrosConvID      = "aidros"
	jeanConvIDAvant   = "jean"
	aidrosTaskSlug    = "_aidros"
	jeanTaskSlugAvant = "_jean"
	jeanSilence       = "SILENCE"

	aidrosModeVal       = "aidros"
	jeanModeValAvant    = "jean"
	aidrosTaskDelta     = "aidros_task"
	jeanTaskDeltaAvant  = "jean_task"
	aidrosPostDelta     = "aidros_post"
	jeanPostDeltaAvant  = "jean_post"
	aidrosScriptsCle    = "aidros_scripts"
	jeanScriptsCleAvant = "jean_scripts"
)

var deltasModeAvant = map[string]string{
	jeanTaskDeltaAvant: aidrosTaskDelta,
	jeanPostDeltaAvant: aidrosPostDelta,
}

func deltaDuMode(log map[string]any, neuf string) (v any, trouvé bool) {
	if v, ok := log[neuf]; ok {
		return v, true
	}
	for avant, courant := range deltasModeAvant {
		if courant != neuf {
			continue
		}
		if v, ok := log[avant]; ok {
			return v, true
		}
	}
	return nil, false
}

func modeDuJour(m string) string {
	if m == jeanModeValAvant {
		return aidrosModeVal
	}
	return m
}

func convIDDuJour(id string) string {
	if id == jeanConvIDAvant {
		return aidrosConvID
	}
	return id
}

func convIDAdmis(id string) bool { return convIDDuJour(id) == aidrosConvID }

func tousLesNomsDeConv(id string) []string {
	if convIDAdmis(id) {
		return []string{aidrosConvID, jeanConvIDAvant}
	}
	return []string{id}
}

func (c *Conversation) OpenAidros() error {
	if convIDAdmis(c.currentID()) {
		return nil
	}
	defer c.jeanTaskReplay()
	if live := liveConvOnDisk(); live != nil && convIDAdmis(live.ID) {
		c.restoreLive(live)
		return nil
	}
	if _, ok := loadArchive(aidrosConvID); ok {
		return c.OpenSession(aidrosConvID)
	}
	c.upsertSession()
	c.Reset()
	c.mu.Lock()
	c.ID = aidrosConvID
	c.Mode = aidrosModeVal
	c.ActiveTitle = nomDeLAssistant
	c.mu.Unlock()
	c.persist()
	return nil
}

func handleChatAidros(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	if err := conv.OpenAidros(); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "active": aidrosConvID})
}

func (c *Conversation) ClearAidrosContext() error {
	c.mu.Lock()
	if !convIDAdmis(c.ID) {
		c.mu.Unlock()
		return fmt.Errorf("la conversation %s n'est pas ouverte", nomDeLAssistant)
	}
	if c.Generating && c.runningTaskID == "" {
		c.mu.Unlock()
		return ErrBusy
	}
	old := c.Messages
	c.Messages = nil
	c.CtxUsed = 0
	epoch := c.epoch
	c.mu.Unlock()
	aidrosReflectBeforeClear(old)
	c.appendDelta(epoch, map[string]any{"ctx_cleared": true})
	c.appendDelta(epoch, map[string]any{"ctx_used": 0})
	c.persist()
	return nil
}

func handleChatAidrosClear(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	if err := conv.ClearAidrosContext(); err != nil {
		sendJSON(w, 409, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func (c *Conversation) AidrosPost(text string) {
	text = strings.TrimSpace(aidrosApplyRules(text))
	if text == "" || strings.EqualFold(strings.Trim(text, " .\n"), jeanSilence) {
		return
	}
	deadline := time.Now().Add(30 * time.Minute)
	for {
		c.mu.Lock()
		active := convIDAdmis(c.ID)
		if active && c.Generating && c.runningTaskID == "" && time.Now().Before(deadline) {
			c.mu.Unlock()
			time.Sleep(2 * time.Second)
			continue
		}
		if active {
			c.Messages = append(c.Messages, Message{Role: "assistant", Content: text})
			epoch := c.epoch
			c.mu.Unlock()
			c.appendDelta(epoch, map[string]any{aidrosPostDelta: text})
			c.persist()
			c.upsertSessionMeta()
		} else {
			c.mu.Unlock()
			if err := jeanPostToArchive(text); err != nil {
				fmt.Fprintf(os.Stderr, "[aidros] message non déposé : %v\n", err)
				return
			}
		}
		break
	}
	aidrosMu.Lock()
	_ = aidrosAppendLocked("message", nomDeLAssistant+" (de lui-même) : "+clipRunes(text, aidrosAutoExcerpt))
	aidrosMu.Unlock()
	if hasPushSubs() {
		go sendPushToAll(nomDeLAssistant, nomDeLAssistant+" t'a envoyé un message")
	}
}

func jeanPostToArchive(text string) error {
	a, ok := loadArchive(aidrosConvID)
	if !ok {
		a = &convArchive{ID: aidrosConvID, Project: aidrosTaskSlug, Title: nomDeLAssistant, Mode: aidrosModeVal}
	}
	now := time.Now().UnixMilli()
	a.Messages = append(a.Messages, Message{Role: "assistant", Content: text})
	a.Seq++
	a.Log = append(a.Log, LogEvent{Seq: a.Seq, TS: now, Delta: map[string]any{aidrosPostDelta: text}})
	a.SavedAt = now
	return saveArchive(a)
}

func taskScope(args map[string]any) string {
	if args[aidrosTaskSlug] == true || args[jeanTaskSlugAvant] == true {
		return aidrosTaskSlug
	}
	return activeProjectSlug()
}

func estTacheDuMode(slug string) bool {
	return slug == aidrosTaskSlug || slug == jeanTaskSlugAvant
}

func aidrosTaskPrompt(p string) string {
	return p + "\n\n(Your final answer is sent to the user as a message in your conversation with them: write it directly to them, short and natural, in their language. If there is nothing worth telling them this time, answer exactly " + jeanSilence + ".)"
}

var (
	aidrosTaskMu   sync.Mutex
	aidrosTaskName string
	aidrosTaskTool string
)

func (c *Conversation) jeanTaskDelta(d map[string]any) {
	c.mu.Lock()
	active, epoch := convIDAdmis(c.ID), c.epoch
	c.mu.Unlock()
	if active {
		c.appendDelta(epoch, map[string]any{aidrosTaskDelta: d})
	}
}

func (c *Conversation) aidrosTaskStart(name string) {
	aidrosTaskMu.Lock()
	aidrosTaskName, aidrosTaskTool = name, ""
	aidrosTaskMu.Unlock()
	c.jeanTaskDelta(map[string]any{"name": name})
}

func (c *Conversation) aidrosTaskAct(tool string) {
	aidrosTaskMu.Lock()
	same := tool == aidrosTaskTool
	aidrosTaskTool = tool
	name := aidrosTaskName
	aidrosTaskMu.Unlock()
	if !same {
		c.jeanTaskDelta(map[string]any{"name": name, "tool": tool})
	}
}

func (c *Conversation) aidrosTaskEnd() {
	aidrosTaskMu.Lock()
	aidrosTaskName, aidrosTaskTool = "", ""
	aidrosTaskMu.Unlock()
	c.jeanTaskDelta(map[string]any{"done": true})
}

func (c *Conversation) jeanTaskReplay() {
	aidrosTaskMu.Lock()
	name, tool := aidrosTaskName, aidrosTaskTool
	aidrosTaskMu.Unlock()
	if name != "" {
		c.jeanTaskDelta(map[string]any{"name": name, "tool": tool})
	}
}

func aidrosIdleHours() float64 {
	if v := strings.TrimSpace(ReadConfig()["JEAN_IDLE_HOURS"]); v != "" {
		if h, err := strconv.ParseFloat(v, 64); err == nil && h >= 0 {
			return h
		}
	}
	return 3
}

func aidrosIdleExpired(log []LogEvent, now time.Time) bool {
	h := aidrosIdleHours()
	if h <= 0 {
		return false
	}
	for i := len(log) - 1; i >= 0; i-- {
		if _, ok := log[i].Delta["user"]; ok {
			return now.Sub(time.UnixMilli(log[i].TS)) > time.Duration(h*float64(time.Hour))
		}
	}
	return false
}

var errOtherConvBusy = fmt.Errorf("une réponse est en cours dans une autre conversation (sur un autre appareil ?) : attends qu'elle finisse")

func (c *Conversation) alignConvForMode(want string) error {
	onAidros := convIDAdmis(c.currentID())
	if (want == aidrosModeVal) == onAidros {
		return nil
	}
	if c.isGenerating() {
		return errOtherConvBusy
	}
	if want == aidrosModeVal {
		return c.OpenAidros()
	}
	c.NewSession()
	return nil
}

func liveConvOnDisk() *Conversation {
	b, err := getStoreBytesErr(bkChat, "conversation")
	if err != nil || len(b) == 0 {
		return nil
	}
	var live Conversation
	if json.Unmarshal(b, &live) != nil || live.ID == "" {
		return nil
	}
	return &live
}

func (c *Conversation) restoreLive(live *Conversation) {
	c.upsertSession()
	c.Stop()
	c.mu.Lock()
	c.ID = live.ID
	c.Project = activeProjectSlug()
	c.Messages = live.Messages
	c.Log = live.Log
	c.Seq = live.Seq
	c.CtxUsed = live.CtxUsed
	c.CompactCount = live.CompactCount
	c.ActiveTitle = live.ActiveTitle
	c.ActiveFav = live.ActiveFav
	c.Mode = aidrosModeVal
	c.epoch++
	c.pendingReplay = true
	c.Generating = false
	c.cancel = nil
	c.cond.Broadcast()
	c.mu.Unlock()
	convLoadSuspect.Store(false)
}
