package aidros

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	llmPrewarmUserText = "ok"
	llmPrewarmTimeout  = 30 * time.Second
	llmPrewarmMaxTries = 2
	llmPrewarmRecheck  = 15 * time.Second
	lastChatModeKey    = "last_chat_mode"
)

var llmInFlight atomic.Int32

var llmTurnsActive atomic.Int32

var llmWarm struct {
	mu        sync.Mutex
	healthy   bool
	sig       string
	warmed    bool
	inflight  bool
	attempts  int
	nextTry   time.Time
	lastCheck time.Time
	cancel    context.CancelFunc
}

const prewarmStateKey = "prewarm"

func prewarmEnabled() bool { return getStr(bkState, prewarmStateKey) != "off" }

func setPrewarmEnabled(on bool) error {
	v := ""
	if !on {
		v = "off"
	}
	if err := putStr(bkState, prewarmStateKey, v); err != nil {
		return err
	}
	if !on {
		llmWarm.mu.Lock()
		cancel := llmWarm.cancel
		llmWarm.cancel = nil
		llmWarm.sig, llmWarm.warmed, llmWarm.attempts = "", false, 0
		llmWarm.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	}
	return nil
}

func prewarmModeValid(mode string) bool {
	switch mode {
	case "project", "fast", "base", aidrosModeVal:
		return true
	}
	return false
}

func rememberChatMode(mode string) {
	if prewarmModeValid(mode) && getStr(bkState, lastChatModeKey) != mode {
		_ = putStr(bkState, lastChatModeKey, mode)
	}
}

func prewarmCaps(mode string) Caps {
	var b chatReq
	applyChatMode(&b, mode)
	return capsFromBody(b)
}

func prewarmTarget() (mode string, ok bool) {
	conv.mu.Lock()
	id, cmode := conv.ID, conv.Mode
	idle := len(conv.Messages) == 0 && !conv.Generating
	conv.mu.Unlock()
	if !idle {
		return "", false
	}
	mode = cmode
	if mode == "" {
		mode = getStr(bkState, lastChatModeKey)
	}
	mode = modeDuJour(mode)
	if !prewarmModeValid(mode) {
		return "", false
	}
	if (mode == aidrosModeVal) != convIDAdmis(id) {
		return "", false
	}
	return mode, true
}

func prewarmPrefix(caps Caps) (system string, tools []Tool, ok bool) {
	var parts []string
	if bp := baseSystemPrompt(caps); bp != "" {
		parts = append(parts, bp)
	}
	if mp := machineSystemPrompt(caps); mp != "" {
		parts = append(parts, mp)
	}
	if sp := readSysPrompt(); sp != "" && caps.Agent && !caps.Terminal {
		parts = append(parts, sp)
	}
	system = strings.Join(parts, "\n\n")
	tools = withRecallTools(EnabledTools(caps), nil)
	if caps.Aidros {
		tools, _ = withToolDesc(tools)
	}
	return system, tools, system != "" || len(tools) > 0
}

func prewarmSignature(ep chatEndpoint, system string, tools []Tool) string {
	h := sha256.New()
	h.Write([]byte(ep.URL))
	h.Write([]byte{0})
	h.Write([]byte(ep.Model))
	h.Write([]byte{0})
	h.Write([]byte(system))
	for _, t := range tools {
		b, _ := json.Marshal(t)
		h.Write([]byte{0})
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil)[:12])
}

func prewarmPayload(ep chatEndpoint, system string, tools []Tool) map[string]any {
	msgs := make([]Message, 0, 2)
	if system != "" {
		msgs = append(msgs, Message{Role: "system", Content: system})
	}
	msgs = append(msgs, Message{Role: "user", Content: llmPrewarmUserText})
	p := map[string]any{
		"model":        ep.Model,
		"messages":     msgs,
		"max_tokens":   1,
		"temperature":  0,
		"stream":       false,
		"cache_prompt": true,
	}
	if len(tools) > 0 {
		p["tools"] = tools
		p["parallel_tool_calls"] = false
	}
	return p
}

func LLMPrewarm(healthy bool) {
	if !prewarmEnabled() {
		return
	}
	mode, canWarm := prewarmTarget()

	llmWarm.mu.Lock()
	if !healthy {
		llmWarm.healthy = false
		llmWarm.mu.Unlock()
		return
	}
	if !llmWarm.healthy {
		llmWarm.healthy = true
		llmWarm.sig, llmWarm.warmed, llmWarm.attempts = "", false, 0
		llmWarm.lastCheck = time.Time{}
	}
	if !canWarm {
		llmWarm.mu.Unlock()
		return
	}
	if llmInFlight.Load() > 0 || llmTurnsActive.Load() > 0 || llmWarm.inflight {
		llmWarm.mu.Unlock()
		return
	}
	if llmWarm.warmed && time.Since(llmWarm.lastCheck) < llmPrewarmRecheck {
		llmWarm.mu.Unlock()
		return
	}
	if !llmWarm.warmed && time.Now().Before(llmWarm.nextTry) {
		llmWarm.mu.Unlock()
		return
	}
	llmWarm.lastCheck = time.Now()
	llmWarm.mu.Unlock()

	cfg := ReadConfig()
	if isExternalConfig(cfg) {
		return
	}
	ep := resolveChatEndpoint()
	if ep.URL == "" {
		return
	}
	system, tools, ok := prewarmPrefix(prewarmCaps(mode))
	if !ok {
		return
	}
	sig := prewarmSignature(ep, system, tools)

	llmWarm.mu.Lock()
	if llmWarm.sig != sig {
		llmWarm.sig, llmWarm.warmed, llmWarm.attempts = sig, false, 0
	}
	if llmWarm.warmed || llmWarm.inflight || llmInFlight.Load() > 0 || llmTurnsActive.Load() > 0 ||
		llmWarm.attempts >= llmPrewarmMaxTries || time.Now().Before(llmWarm.nextTry) {
		llmWarm.mu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), llmPrewarmTimeout)
	llmWarm.cancel = cancel
	llmWarm.inflight = true
	llmWarm.mu.Unlock()

	payload := prewarmPayload(ep, system, tools)
	go func(sig string) {
		skipped := false
		var err error
		if m, ok := prewarmTarget(); !ok || m != mode {
			skipped = true
		} else {
			err = sendLLMPrewarm(ctx, ep, payload)
		}
		cancel()
		llmWarm.mu.Lock()
		llmWarm.inflight = false
		llmWarm.cancel = nil
		if llmWarm.sig == sig && !skipped {
			if err != nil {
				llmWarm.attempts++
				llmWarm.nextTry = time.Now().Add(time.Duration(llmWarm.attempts) * 15 * time.Second)
			} else {
				llmWarm.warmed = true
				llmWarm.attempts = 0
			}
		}
		llmWarm.mu.Unlock()
	}(sig)
}

func cancelLLMPrewarmForTurn() {
	llmWarm.mu.Lock()
	cancel := llmWarm.cancel
	if cancel != nil {
		llmWarm.cancel = nil
		llmWarm.warmed = true
	}
	llmWarm.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func sendLLMPrewarm(ctx context.Context, ep chatEndpoint, payload map[string]any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if ep.External {
		if ep.Key != "" {
			req.Header.Set("Authorization", "Bearer "+ep.Key)
		}
	} else {
		authHeader(req)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("pré-chauffage : HTTP %d", resp.StatusCode)
	}
	return nil
}

func doLLM(req *http.Request) (*http.Response, error) {
	llmInFlight.Add(1)
	defer llmInFlight.Add(-1)
	return http.DefaultClient.Do(req)
}
