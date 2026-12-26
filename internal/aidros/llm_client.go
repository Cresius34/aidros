package aidros

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"
)

type Message struct {
	Role       string     `json:"role"`
	Content    any        `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type ToolCall struct {
	Index    *int         `json:"index,omitempty"`
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function ToolCallFunc `json:"function"`
}
type ToolCallFunc struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}
type ToolFunction struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  any    `json:"parameters"`
}

func memSearchTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "mem_search",
			Description: "Search your memory for pages matching a query.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Words or question"},
					"limit": map[string]any{"type": "integer", "description": "Default 8, max 30"},
				},
				"required": []string{"query"},
			},
		},
	}
}

func memGrepTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "mem_grep",
			Description: "Find a page of memory by its exact words (same results as mem_search).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Exact words to find"},
				},
				"required": []string{"query"},
			},
		},
	}
}

func memReadTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "mem_read",
			Description: "Read the content of a memory page.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file":   map[string]any{"type": "string", "description": "Page name"},
					"offset": map[string]any{"type": "integer", "description": "Start line (default 1)"},
					"limit":  map[string]any{"type": "integer", "description": "Lines (max 500)"},
				},
				"required": []string{"file"},
			},
		},
	}
}

func memAddTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "mem_add",
			Description: "Create a new memory page.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file":    map[string]any{"type": "string", "description": "Kebab-case page name"},
					"content": map[string]any{"type": "string", "description": "Markdown, first line = title #"},
				},
				"required": []string{"file", "content"},
			},
		},
	}
}

func memEditTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "mem_edit",
			Description: "Replace an exact, unique snippet of text in a memory page.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file": map[string]any{"type": "string", "description": "Page name"},
					"old":  map[string]any{"type": "string", "description": "Exact text to replace (unique)"},
					"new":  map[string]any{"type": "string", "description": "Replacement"},
				},
				"required": []string{"file", "old", "new"},
			},
		},
	}
}

func seeImageTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "see_image",
			Description: "Load an image file from disk so you can actually see it (png, jpg, gif, webp, bmp).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file": map[string]any{"type": "string", "description": "Path to the image (relative to your working folder unless absolute)"},
				},
				"required": []string{"file"},
			},
		},
	}
}

func seeVideoTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "see_video",
			Description: "Load a video file from disk so you can actually watch it (mp4, webm, mov, mkv, avi). The engine samples frames at ~4 fps; keep clips short (a few minutes max).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file": map[string]any{"type": "string", "description": "Path to the video (relative to your working folder unless absolute)"},
				},
				"required": []string{"file"},
			},
		},
	}
}

func memDeleteTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "mem_delete",
			Description: "Delete a memory page.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file": map[string]any{"type": "string", "description": "Page name"},
				},
				"required": []string{"file"},
			},
		},
	}
}

func trackerTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "tracker",
			Description: "Dated data that piles up (counters, readings, follow-up logs). No args: overview. name: open a tracker. name+when (\"2026\", \"2026-07\"): zoom in. action add appends a dated point (when omitted=now, creates tracker if new); edit/delete act on one point by id. Navigates by level, never dumps all.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{"type": "string", "enum": []string{"view", "add", "edit", "delete"}, "description": "Default view."},
					"name":   map[string]any{"type": "string", "description": "Tracker name; omit for overview."},
					"when":   map[string]any{"type": "string", "description": "view: slice to zoom (2026, 2026-07). add/edit: point date, omit=now."},
					"text":   map[string]any{"type": "string", "description": "Point value/note (add/edit)."},
					"id":     map[string]any{"type": "string", "description": "Point id (edit/delete), shown in brackets."},
				},
			},
		},
	}
}

func editTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "edit",
			Description: "Replace an exact, unique snippet of text in a file.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file": map[string]any{"type": "string", "description": "Path. Relative names resolve inside your working folder; pass an absolute path only for a file the user explicitly located there."},
					"old":  map[string]any{"type": "string", "description": "Exact text to replace (unique)"},
					"new":  map[string]any{"type": "string", "description": "Replacement"},
				},
				"required": []string{"file", "old", "new"},
			},
		},
	}
}

func writeTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "write",
			Description: "Create or overwrite a file with exact content. Always use this to write files, never shell redirection.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file":    map[string]any{"type": "string", "description": "Path, relative to your working folder (absolute only for a location the user named)"},
					"content": map[string]any{"type": "string", "description": "Full content"},
				},
				"required": []string{"file", "content"},
			},
		},
	}
}

func bashTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "bash",
			Description: "Run a " + shellName() + " command and return its stdout, stderr, and exit code.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command": map[string]any{"type": "string", "description": "The command"},
					"timeout": map[string]any{"type": "integer", "description": fmt.Sprintf("Timeout s (default %d, max %d)", toolDefaultTimeout, toolMaxTimeout)},
				},
				"required": []string{"command"},
			},
		},
	}
}

type Caps struct {
	Agent       bool
	Internet    bool
	Mem         MemMode
	ComputerUse bool
	Terminal    bool
	Web         bool
	Aidros      bool
}

func globalCaps() Caps {
	agent := agentEnabled()
	if !agent {
		return Caps{Agent: false, Internet: false, Mem: MemOff}
	}
	return Caps{Agent: true, Internet: internetEnabled(), Mem: memMode(), ComputerUse: computerUseEnabled()}
}

func InjectSkills(msgs []Message, caps Caps) []Message {
	var parts []string
	if bp := baseSystemPrompt(caps); bp != "" {
		parts = append(parts, bp)
	}
	if mp := machineSystemPrompt(caps); mp != "" {
		parts = append(parts, mp)
	}
	if len(parts) == 0 {
		return msgs
	}
	prefix := strings.Join(parts, "\n\n")
	if caps.Mem != MemOff {
		msgs = append([]Message{{Role: "system", Content: activeProjectPrefix + ": **" + projectName(activeProjectSlug()) + "**."}}, msgs...)
	}
	if len(msgs) > 0 && msgs[0].Role == "system" && !isProjectSystem(msgs[0]) {
		existing, _ := msgs[0].Content.(string)
		merged := append([]Message{{Role: "system", Content: prefix + "\n\n" + existing}}, msgs[1:]...)
		return merged
	}
	return append([]Message{{Role: "system", Content: prefix}}, msgs...)
}

func normalizeSystemMessages(msgs []Message) []Message {
	var sys, proj []string
	sawSystem := false
	rest := make([]Message, 0, len(msgs))
	for _, m := range msgs {
		if m.Role == "system" {
			if s, ok := m.Content.(string); ok {
				sawSystem = true
				if strings.TrimSpace(s) == "" {
					continue
				}
				if isProjectSystem(m) {
					proj = append(proj, s)
				} else {
					sys = append(sys, s)
				}
				continue
			}
		}
		rest = append(rest, m)
	}
	if !sawSystem {
		return msgs
	}
	if len(proj) > 0 {
		if !prependToFirstUser(rest, strings.Join(proj, "\n\n")) {
			sys = append(sys, proj...)
		}
	}
	if len(sys) == 0 {
		return rest
	}
	out := make([]Message, 0, len(rest)+1)
	out = append(out, Message{Role: "system", Content: strings.Join(sys, "\n\n")})
	return append(out, rest...)
}

const activeProjectPrefix = "Active project"

func isProjectSystem(m Message) bool {
	s, ok := m.Content.(string)
	if !ok || m.Role != "system" {
		return false
	}
	return strings.HasPrefix(s, activeProjectPrefix) ||
		strings.HasPrefix(s, projectContextPrefix) ||
		strings.HasPrefix(s, memIndexPrefix) ||
		strings.HasPrefix(s, trackerIndexPrefix) ||
		porteLeBlocMemoire(s)
}

func prependToFirstUser(msgs []Message, ctx string) bool {
	block := "<project_context>\n" + ctx + "\n</project_context>\n\n"
	for i, m := range msgs {
		if m.Role != "user" {
			continue
		}
		switch c := m.Content.(type) {
		case string:
			msgs[i].Content = block + c
		case []any:
			parts := append([]any{map[string]any{"type": "text", "text": block}}, c...)
			msgs[i].Content = parts
		case []map[string]any:
			msgs[i].Content = append([]map[string]any{{"type": "text", "text": block}}, c...)
		default:
			return false
		}
		return true
	}
	return false
}

func EnabledTools(caps Caps) []Tool {
	tools := []Tool{}
	if caps.Terminal {
		if !caps.Agent {
			return tools
		}
		tools = append(tools, bashTool(), writeTool(), editTool())
		if visionEnabled() {
			tools = append(tools, seeImageTool())
			if videoInputSupported() {
				tools = append(tools, seeVideoTool())
			}
		}
		return tools
	}
	if caps.Agent {
		tools = append(tools, bashTool(), writeTool(), editTool())
		tools = append(tools, taskListTool(), taskCreateTool(), taskUpdateTool(), taskDeleteTool())
		tools = append(tools, appTool())
		tools = append(tools, recallTool(), recallSearchTool())
		if parallelBuild() && peerConfigured() {
			tools = append(tools, peerTool())
		}
		if visionEnabled() {
			tools = append(tools, seeImageTool())
			if videoInputSupported() {
				tools = append(tools, seeVideoTool())
			}
		}
	}
	if caps.Mem != MemOff {
		tools = append(tools, memSearchTool(), memGrepTool(), memReadTool(), memAddTool(), memEditTool(), memDeleteTool())
		tools = append(tools, trackerTool())
	}
	if caps.Aidros {
		tools = append(tools, aidrosTools()...)
	}
	if caps.Agent && caps.Internet {
		tools = append(tools, webSearchTool(), webImagesTool(), webOpenTool(), webReadTool(), webGrepTool())
	}
	if caps.Agent && caps.ComputerUse {
		tools = append(tools, computerUseTools()...)
	}
	if caps.Agent {
		tools = append(tools, mcpTools()...)
	}
	return tools
}

type StreamEvent struct {
	Content       string
	Reasoning     string
	ToolUsed      *ToolUsedEvent
	Stats         *StatsEvent
	Err           error
	DropReasoning bool
	Compacting    *bool
	NewHistory    []Message
}
type ToolUsedEvent struct {
	Name           string
	Desc           string
	Label          string
	Result         string
	Done           bool
	Typing         bool
	Body           string
	Diff           []DiffLine
	Added, Removed int
	ArgToks        int
	ResultChars    int
	ResultID       string
	Shot           string
}

const toolPreviewChars = 1600

func toolResultPreview(s string) (string, int, bool) {
	r := []rune(s)
	if len(r) <= toolPreviewChars {
		return s, len(r), false
	}
	return string(r[:toolPreviewChars]), len(r), true
}

func fillToolResult(ev *ToolUsedEvent, result string) *ToolUsedEvent {
	prev, n, cut := toolResultPreview(result)
	ev.ResultChars = n
	ev.Result = result
	if cut {
		if id := saveToolResult(result); id != "" {
			ev.Result = prev
			ev.ResultID = id
		}
	}
	return ev
}

func dedupableTool(name string) bool {
	if name == "bash" || name == "app" || name == "see_image" || name == "see_video" {
		return false
	}
	if isLiveStateRead(name) {
		return false
	}
	return !strings.HasPrefix(name, "browser_")
}

type callMemo struct {
	result string
	epoch  int
}

const maxRevives = 1

func dedupStillHolds(memo callMemo, epoch int) bool { return memo.epoch == epoch }

func repeatedCallResult(prev string, repeats int) string {
	if repeats >= 2 {
		return "[déjà fait] Cet appel exact a déjà été exécuté " + strconv.Itoa(repeats) +
			" fois dans ce tour ; son résultat est plus haut dans la conversation. " +
			"Ne le redemande plus : réponds avec ce que tu as, ou change d'approche " +
			"(autre URL, autres arguments, web_grep pour cibler)."
	}
	return "[déjà fait] Appel identique déjà exécuté dans ce tour — non rejoué. " +
		"Voici à nouveau son résultat ; ne le redemande pas une troisième fois.\n\n" + prev
}

func writeBodyKey(tool string) string {
	switch tool {
	case "write", "mem_add":
		return "content"
	case "edit", "mem_edit":
		return "new"
	}
	return ""
}

func previewArg(args, key string) string {
	i := strings.Index(args, "\""+key+"\"")
	if i < 0 {
		return ""
	}
	rest := args[i+len(key)+2:]
	if j := strings.Index(rest, ":"); j >= 0 {
		rest = rest[j+1:]
	} else {
		return ""
	}
	q := strings.Index(rest, "\"")
	if q < 0 {
		return ""
	}
	rest = rest[q+1:]
	var b strings.Builder
	for x := 0; x < len(rest); x++ {
		c := rest[x]
		if c == '\\' && x+1 < len(rest) {
			switch rest[x+1] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			default:
				b.WriteByte(rest[x+1])
			}
			x++
			continue
		}
		if c == '"' {
			break
		}
		b.WriteByte(c)
	}
	return b.String()
}

type streamBodyWatch struct {
	seen  int
	carry bool
	marks int
}

func (w *streamBodyWatch) grew(args string) bool {
	if w.seen >= len(args) {
		return false
	}
	seg := args[w.seen:]
	w.seen = len(args)
	before := w.marks
	for i := 0; i < len(seg); i++ {
		if w.carry {
			w.carry = false
			if seg[i] == 'n' {
				w.marks++
			}
			continue
		}
		switch seg[i] {
		case '\n':
			w.marks++
		case '\\':
			w.carry = true
		}
	}
	return w.marks > before
}

type StatsEvent struct {
	PromptTokens      int     `json:"prompt_tokens,omitempty"`
	PromptPerSecond   float64 `json:"prompt_per_second,omitempty"`
	PromptMs          float64 `json:"prompt_ms,omitempty"`
	GenTokens         int     `json:"gen_tokens,omitempty"`
	GenPerSecond      float64 `json:"gen_per_second,omitempty"`
	GenMs             float64 `json:"gen_ms,omitempty"`
	PromptTokensTotal int     `json:"prompt_tokens_total,omitempty"`
	ReasoningIgnored  bool    `json:"reasoning_ignored,omitempty"`
}

type ChatCallback func(StreamEvent) bool

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content          string     `json:"content"`
			ReasoningContent string     `json:"reasoning_content"`
			ToolCalls        []ToolCall `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Timings *struct {
		PromptN         int     `json:"prompt_n"`
		PromptMs        float64 `json:"prompt_ms"`
		PromptPerSecond float64 `json:"prompt_per_second"`
		PredictedN      int     `json:"predicted_n"`
		PredictedMs     float64 `json:"predicted_ms"`
		PredictedPerSec float64 `json:"predicted_per_second"`
	} `json:"timings"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Rejected []strataRejected `json:"strata_rejected_tool_calls"`
}

type strataRejected struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

const thinkClose = "</think>"

func friendlyLLMError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return errEngineDown()
	case errors.Is(err, context.DeadlineExceeded), isNetTimeout(err):
		return fmt.Errorf("⚠️ Le moteur (llama-server) met trop de temps à répondre (port %d) — il est peut-être surchargé ou en plein chargement. Réessaie dans un instant.", LLMPort())
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.ECONNRESET):
		return errEngineReset()
	}
	low := strings.ToLower(err.Error())
	switch {
	case strings.Contains(low, "context canceled"):
		return err
	case strings.Contains(low, "connection refused"), strings.Contains(low, "actively refused"), strings.Contains(low, "connectex"), strings.Contains(low, "no connection could be made"):
		return errEngineDown()
	case strings.Contains(low, "timeout"), strings.Contains(low, "deadline exceeded"):
		return fmt.Errorf("⚠️ Le moteur (llama-server) met trop de temps à répondre (port %d) — il est peut-être surchargé ou en plein chargement. Réessaie dans un instant.", LLMPort())
	case strings.Contains(low, "eof"), strings.Contains(low, "connection reset"):
		return errEngineReset()
	}
	return err
}

func errEngineDown() error {
	return fmt.Errorf("⚠️ Le moteur (llama-server) ne répond pas sur le port %d. Il est probablement en train de démarrer ou de charger le modèle — réessaie dans quelques secondes.", LLMPort())
}

func errEngineReset() error {
	return fmt.Errorf("⚠️ Connexion au moteur (llama-server, port %d) interrompue — il a peut-être redémarré. Réessaie.", LLMPort())
}

func streamCutError(err error) error {
	if errors.Is(err, bufio.ErrTooLong) {
		return fmt.Errorf("⚠️ Réponse du moteur illisible : une ligne du flux dépasse la taille maximale (%d Mio). C'est presque toujours un appel d'outil démesuré (écriture d'un très gros fichier). Le tour est abandonné pour ne pas exécuter un appel tronqué.", 8)
	}
	return fmt.Errorf("⚠️ Le flux de réponse du moteur (llama-server, port %d) a été coupé en cours de route : %v. La réponse est incomplète et le tour est abandonné — réessaie.", LLMPort(), err)
}

func streamRetryable(ep chatEndpoint) bool { return ep.External }

func gatewayStatus(code int) bool {
	return code == http.StatusBadGateway || code == http.StatusServiceUnavailable || code == http.StatusGatewayTimeout
}

func transientNetErr(err error) bool {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && !dnsErr.IsTemporary {
		return false
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return false
	}
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		return false
	}
	low := strings.ToLower(err.Error())
	if strings.Contains(low, "unsupported protocol scheme") || strings.Contains(low, "actively refused") || strings.Contains(low, "x509") {
		return false
	}
	return true
}

func waitStreamRetry(ctx context.Context, n int) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(time.Duration(2*n) * time.Second):
		return true
	}
}

func isNetTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func runChat(ctx context.Context, messages []Message, temperature float64, caps Caps, cb ChatCallback, injectQueued func() []Message) ([]Message, error) {
	if caps.Aidros {
		ctx = withAidrosSpace(ctx)
	}
	var extra []Message
	tools := withRecallTools(EnabledTools(caps), messages)
	var descSet map[string]bool
	if isAidrosSpace(ctx) {
		tools, descSet = withToolDesc(tools)
	}
	ep := resolveChatEndpoint()
	reasoningOn := reasoningActive(ReadConfig()["REASONING"])
	disableTools := false
	dropReasoning := false
	compactedRetry := false
	shrinkRetries := 0
	compactRetryAt := 0
	doneCalls := map[string]callMemo{}
	aidrosFailed := map[string]aidrosFailure{}
	ctxEpoch := 0
	repeatCount := map[string]int{}
	reviveCount := map[string]int{}
	const maxNudges = 2
	nudgeCount := 0
	const maxRejectedRetries = 2
	rejectedRetries := 0
	var rejectsPrecedents []string
	const maxStreamRetries = 5
	streamRetries := 0
	for iter := 0; ; iter++ {
		if iter > 0 && injectQueued != nil {
			if q := injectQueued(); len(q) > 0 {
				messages = append(messages, q...)
				extra = append(extra, q...)
			}
		}
		payload := map[string]any{
			"model":          ep.Model,
			"messages":       expandVideoRefs(expandImageRefs(normalizeSystemMessages(repairToolPairs(messages)))),
			"stream":         true,
			"temperature":    temperature,
			"stream_options": map[string]any{"include_usage": true},
		}
		applySampling(payload)
		reasonLevel := ""
		reasonIgnored := false
		if ep.External {
			reasonLevel = strings.ToLower(strings.TrimSpace(ReadConfig()["REASONING_EFFORT"]))
			if dropReasoning || reasoningRejected(ep, reasonLevel) {
				reasonIgnored = stripReasoning(payload)
			}
		}
		if len(tools) > 0 && !disableTools {
			payload["tools"] = tools
			payload["parallel_tool_calls"] = false
		}
		body, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, "POST", ep.URL, bytes.NewReader(body))
		if err != nil {
			return extra, err
		}
		req.Header.Set("Content-Type", "application/json")
		if ep.External {
			if ep.Key != "" {
				req.Header.Set("Authorization", "Bearer "+ep.Key)
			}
		} else {
			authHeader(req)
		}
		tReq := time.Now()
		resp, err := doLLM(req)
		if err != nil && ctx.Err() == nil && streamRetryable(ep) && transientNetErr(err) && streamRetries < maxStreamRetries {
			streamRetries++
			if waitStreamRetry(ctx, streamRetries) {
				continue
			}
		}
		if err != nil {
			err = friendlyLLMError(err)
			cb(StreamEvent{Err: err})
			return extra, err
		}
		if resp.StatusCode != http.StatusOK {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
			resp.Body.Close()
			msg := strings.TrimSpace(string(b))
			if msg == "" {
				msg = resp.Status
			}
			if gatewayStatus(resp.StatusCode) && ctx.Err() == nil && streamRetryable(ep) && streamRetries < maxStreamRetries {
				streamRetries++
				if waitStreamRetry(ctx, streamRetries) {
					continue
				}
			}
			if compactEnabled() && !compactedRetry && contextOverflow(msg, messages) {
				if c, changed := compactMessages(ctx, messages, caps); changed {
					compactedRetry = true
					logCompact("réactif", 0, messages, c, changed)
					messages = c
					ctxEpoch++
					extra = nil
					cb(StreamEvent{NewHistory: append([]Message(nil), messages...)})
					continue
				}
			}
			if compactEnabled() && shrinkRetries < 2 && contextOverflow(msg, messages) {
				if c, changed := shrinkToFit(messages, overflowTokens(msg)); changed {
					shrinkRetries++
					logCompact("réduction", overflowTokens(msg), messages, c, changed)
					messages = c
					ctxEpoch++
					extra = nil
					cb(StreamEvent{NewHistory: append([]Message(nil), messages...)})
					continue
				}
			}
			if ep.External && reasoningRefusal(resp.StatusCode) && !dropReasoning && !reasonIgnored && stripReasoning(payload) {
				dropReasoning = true
				continue
			}
			if resp.StatusCode == http.StatusInternalServerError && !disableTools && len(tools) > 0 {
				disableTools = true
				messages = append(messages, Message{Role: "user", Content: "Do not call any more tools. Answer now, directly, in the user's language, using only the information already gathered."})
				continue
			}
			err := fmt.Errorf("llama-server a renvoyé %d : %s", resp.StatusCode, msg)
			cb(StreamEvent{Err: err})
			return extra, err
		}
		toolCalls := map[int]*ToolCall{}
		var rejectedCalls []string
		assistantContent := strings.Builder{}
		finishReason := ""
		var stats StatsEvent
		stats.ReasoningIgnored = reasonIgnored
		if dropReasoning && reasonIgnored {
			markReasoningRejected(ep, reasonLevel)
		}
		sawTimings := false
		var tFirst, tLast time.Time
		usageGen, genChunks := 0, 0
		lastPreview := ""
		lastBodyLines := -1
		var bodyWatch streamBodyWatch
		argToks := 0
		argToksFlushed := false
		flushArgToks := func() int {
			if argToksFlushed {
				return 0
			}
			argToksFlushed = true
			return argToks
		}
		sentAnswer, sentReasoning := false, false
		var shown strings.Builder
		var typingTool *ToolUsedEvent
		scb := func(ev StreamEvent) bool {
			if ev.Content != "" {
				sentAnswer = true
				shown.WriteString(ev.Content)
			}
			if ev.ToolUsed != nil {
				sentAnswer = true
				t := *ev.ToolUsed
				typingTool = &t
			}
			if ev.Reasoning != "" {
				sentReasoning = true
			}
			return cb(ev)
		}
		sawReasoningField := false
		thinkOpen := reasoningOn
		var thinkTail strings.Builder
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 0, 64*1024), 8<<20)
		aborted := false
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			data := strings.TrimSpace(line[5:])
			if data == "" || data == "[DONE]" {
				continue
			}
			var chunk streamChunk
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				continue
			}
			if chunk.Timings != nil {
				sawTimings = true
				stats.PromptTokens = chunk.Timings.PromptN
				stats.PromptPerSecond = chunk.Timings.PromptPerSecond
				stats.PromptMs = chunk.Timings.PromptMs
				stats.GenTokens = chunk.Timings.PredictedN
				stats.GenPerSecond = chunk.Timings.PredictedPerSec
				stats.GenMs = chunk.Timings.PredictedMs
				s := stats
				scb(StreamEvent{Stats: &s})
			}
			if chunk.Usage != nil && chunk.Usage.CompletionTokens > 0 {
				usageGen = chunk.Usage.CompletionTokens
			}
			if chunk.Usage != nil && chunk.Usage.PromptTokens > 0 {
				stats.PromptTokensTotal = chunk.Usage.PromptTokens
				s := stats
				scb(StreamEvent{Stats: &s})
			}
			for _, rj := range chunk.Rejected {
				if rj.Name != "" {
					rejectedCalls = append(rejectedCalls, rj.Name)
				}
			}
			if len(chunk.Choices) == 0 {
				continue
			}
			ch := chunk.Choices[0]
			if ch.FinishReason != "" {
				finishReason = ch.FinishReason
			}
			if ch.Delta.Content != "" || ch.Delta.ReasoningContent != "" || len(ch.Delta.ToolCalls) > 0 {
				now := time.Now()
				if tFirst.IsZero() {
					tFirst = now
				}
				tLast = now
				genChunks++
			}
			if len(tools) > 0 && !disableTools && len(ch.Delta.ToolCalls) > 0 {
				if thinkOpen && thinkTail.Len() > 0 {
					tail := thinkTail.String()
					thinkTail.Reset()
					if !scb(StreamEvent{Content: tail}) {
						aborted = true
						break
					}
				}
				for i, tc := range ch.Delta.ToolCalls {
					idx := i
					if tc.Index != nil {
						idx = *tc.Index
					}
					cur, ok := toolCalls[idx]
					if !ok {
						cur = &ToolCall{Type: "function"}
						toolCalls[idx] = cur
					}
					if tc.ID != "" {
						cur.ID = tc.ID
					}
					if tc.Function.Name != "" {
						cur.Function.Name = tc.Function.Name
					}
					cur.Function.Arguments += tc.Function.Arguments
					if tc.Function.Arguments != "" {
						argToks++
					}
				}
				if cur := toolCalls[0]; cur != nil {
					cname := legacyToolName(cur.Function.Name, previewArg(cur.Function.Arguments, "action"))
					if cname == "" {
						cname = cur.Function.Name
					}
					key := "command"
					switch cname {
					case "mem_search", "mem_grep", "web_search", "web_images":
						key = "query"
					case "mem_read", "mem_add", "mem_edit", "mem_delete", "edit", "write", "see_image", "see_video":
						key = "file"
					case "web_open", "web_read", "web_grep":
						key = "url"
					case "task_create", "task_update", "tracker":
						key = "name"
					case "peer":
						key = "peer"
					case "task_delete", "recall":
						key = "id"
					case "app":
						key = "action"
					case "recall_search":
						key = "query"
					case "task_list":
						key = ""
					}
					p := previewArg(cur.Function.Arguments, key)
					if cname == "app" {
						p = appStreamLabel(cur.Function.Arguments)
					}
					body := ""
					bk := writeBodyKey(cname)
					if bk == "" && cname == "app" {
						bk = appBodyKey(cur.Function.Arguments)
					}
					if bk != "" && (lastBodyLines < 0 || bodyWatch.grew(cur.Function.Arguments)) {
						body = previewArg(cur.Function.Arguments, bk)
					}
					grew := body != "" && strings.Count(body, "\n") > lastBodyLines
					if (p != "" && p != lastPreview) || grew {
						if p != "" {
							lastPreview = p
						}
						if grew {
							lastBodyLines = strings.Count(body, "\n")
						}
						if !scb(StreamEvent{ToolUsed: &ToolUsedEvent{Name: cname, Label: lastPreview, Body: body, Typing: true, ArgToks: argToks}}) {
							aborted = true
							break
						}
					}
				}
				continue
			}
			if ch.Delta.ReasoningContent != "" {
				sawReasoningField = true
				thinkOpen = false
				if !scb(StreamEvent{Reasoning: ch.Delta.ReasoningContent}) {
					aborted = true
					break
				}
			}
			if ch.Delta.Content != "" {
				assistantContent.WriteString(ch.Delta.Content)
				if !thinkOpen || sawReasoningField {
					if !scb(StreamEvent{Content: ch.Delta.Content}) {
						aborted = true
						break
					}
				} else {
					thinkTail.WriteString(ch.Delta.Content)
					s := thinkTail.String()
					if i := strings.Index(s, thinkClose); i >= 0 {
						reason := s[:i]
						after := strings.TrimLeft(s[i+len(thinkClose):], "\r\n")
						thinkOpen = false
						thinkTail.Reset()
						if reason != "" && !scb(StreamEvent{Reasoning: reason}) {
							aborted = true
							break
						}
						if after != "" && !scb(StreamEvent{Content: after}) {
							aborted = true
							break
						}
					} else {
						cut := len(s) - (len(thinkClose) - 1)
						for cut > 0 && !utf8.RuneStart(s[cut]) {
							cut--
						}
						if cut > 0 {
							emit := s[:cut]
							thinkTail.Reset()
							thinkTail.WriteString(s[cut:])
							if !scb(StreamEvent{Content: emit}) {
								aborted = true
								break
							}
						}
					}
				}
			}
		}
		if !aborted && thinkOpen && thinkTail.Len() > 0 {
			scb(StreamEvent{Content: strings.TrimLeft(thinkTail.String(), "\r\n")})
		}
		scanErr := sc.Err()
		resp.Body.Close()
		if !sawTimings && !tFirst.IsZero() {
			gen := usageGen
			if gen == 0 {
				gen = genChunks
			}
			stats.PromptMs = float64(tFirst.Sub(tReq).Milliseconds())
			stats.GenTokens = gen
			stats.GenMs = float64(tLast.Sub(tFirst).Milliseconds())
			stats.GenPerSecond = measuredGenRate(ep.URL, gen, tReq, tFirst, tLast)
			s := stats
			cb(StreamEvent{Stats: &s})
		}
		if aborted {
			return extra, nil
		}
		if scanErr != nil && finishReason != "" {
			scanErr = nil
		}
		if scanErr != nil && ctx.Err() == nil && !errors.Is(scanErr, bufio.ErrTooLong) &&
			streamRetryable(ep) && streamRetries < maxStreamRetries {
			streamRetries++
			if sentReasoning && !sentAnswer {
				cb(StreamEvent{DropReasoning: true})
			}
			if typingTool != nil {
				cb(StreamEvent{ToolUsed: &ToolUsedEvent{Name: typingTool.Name, Label: typingTool.Label, Done: true, Result: "(appel interrompu par une coupure réseau, relancé)"}})
			}
			if waitStreamRetry(ctx, streamRetries) {
				if partial := shown.String(); strings.TrimSpace(partial) != "" {
					messages = append(messages,
						Message{Role: "assistant", Content: partial},
						Message{Role: "user", Content: "La connexion a été coupée pendant ta réponse. Reprends exactement là où tu t'es arrêté, sans répéter ce que tu as déjà écrit."})
				}
				continue
			}
		}
		if scanErr != nil && ctx.Err() == nil {
			err := streamCutError(scanErr)
			cb(StreamEvent{Err: err})
			return extra, err
		}
		streamRetries = 0

		if len(toolCalls) > 0 {
			idxs := make([]int, 0, len(toolCalls))
			for k := range toolCalls {
				idxs = append(idxs, k)
			}
			sort.Ints(idxs)
			tcs := make([]ToolCall, 0, len(idxs))
			badArgs := map[string]bool{}
			for i, k := range idxs {
				tc := *toolCalls[k]
				if tc.ID == "" {
					tc.ID = fmt.Sprintf("call_%d_%d", iter, i)
				}
				if !json.Valid([]byte(tc.Function.Arguments)) {
					if fixed, ok := repairToolArgs(tc.Function.Arguments); ok {
						tc.Function.Arguments = fixed
					}
				}
				if !json.Valid([]byte(tc.Function.Arguments)) {
					if strings.TrimSpace(tc.Function.Arguments) != "" {
						badArgs[tc.ID] = true
					}
					tc.Function.Arguments = "{}"
				}
				tcs = append(tcs, tc)
			}
			assistant := Message{Role: "assistant", ToolCalls: tcs}
			if s := assistantContent.String(); s != "" {
				assistant.Content = s
			}
			messages = append(messages, assistant)
			extra = append(extra, assistant)
			stepStart := len(messages)
			for _, tc := range tcs {
				if ctx.Err() != nil {
					return repairToolPairs(extra), nil
				}
				var args map[string]any
				_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
				desc := takeToolDesc(descSet, tc.Function.Name, args)
				if !badArgs[tc.ID] {
					legacy, eargs, emsg := expandToolCall(tc.Function.Name, args)
					if emsg != "" {
						cb(StreamEvent{ToolUsed: fillToolResult(&ToolUsedEvent{Name: tc.Function.Name, Desc: desc, Label: str(args["action"]), Done: true, ArgToks: flushArgToks()}, emsg)})
						toolMsg := Message{Role: "tool", ToolCallID: tc.ID, Content: emsg}
						messages = append(messages, toolMsg)
						extra = append(extra, toolMsg)
						continue
					}
					tc.Function.Name, args = legacy, eargs
				}
				label := ""
				switch tc.Function.Name {
				case "mem_search", "mem_grep", "web_search", "web_images", "recall_search":
					label, _ = args["query"].(string)
				case "mem_read", "mem_add", "mem_edit", "mem_delete", "edit", "write", "see_image", "see_video":
					label, _ = args["file"].(string)
				case "recall":
					label, _ = args["id"].(string)
				case "aidros_search", "aidros_remember", "aidros_forget", "aidros_note", "aidros_save", "aidros_read", "aidros_lesson", "aidros_patch", "aidros_merge", "aidros_rule", "aidros_projects", "aidros_project_mem", "aidros_project_file":
					label = aidrosToolLabel(tc.Function.Name, args)
				case "bash":
					label, _ = args["command"].(string)
				case "web_open", "web_read":
					label, _ = args["url"].(string)
				case "web_grep":
					u, _ := args["url"].(string)
					p, _ := args["pattern"].(string)
					label = p + " @ " + u
				case "task_create", "task_update":
					label, _ = args["name"].(string)
				case "task_delete":
					label, _ = args["id"].(string)
				case "app":
					label = appToolLabel(args)
				case "tracker":
					act, _ := args["action"].(string)
					nm, _ := args["name"].(string)
					wh, _ := args["when"].(string)
					label = strings.TrimSpace(strings.TrimSpace(act+" "+nm) + " " + wh)
					if label == "" {
						label = "vue d'ensemble"
					}
				case "peer":
					act, _ := args["action"].(string)
					who, _ := args["peer"].(string)
					label = strings.TrimSpace(act + " " + who)
					if label == "" {
						label = "voisins"
					}
				default:
					if isMCPTool(tc.Function.Name) {
						label = mcpArgLabel(args)
					}
				}
				cb(StreamEvent{ToolUsed: &ToolUsedEvent{Name: tc.Function.Name, Desc: desc, Label: label}})

				result := ""
				var diff []DiffLine
				var diffAdd, diffDel int
				var visionImg, visionVideo map[string]any
				if isAidrosReflecting(ctx) && !aidrosReflectAllowed(tc.Function.Name) && (isAidrosSleepCtx(ctx) || !aidrosReflectScriptWrite(ctx, tc.Function.Name, args)) && !aidrosReflectReadFile(ctx, tc.Function.Name, args) {
					result = "[erreur] pendant une révision de la mémoire, seuls les outils aidros_* (mémoire) sont permis"
					cb(StreamEvent{ToolUsed: fillToolResult(&ToolUsedEvent{Name: tc.Function.Name, Desc: desc, Label: label, Done: true, ArgToks: flushArgToks()}, result)})
					toolMsg := Message{Role: "tool", ToolCallID: tc.ID, Content: result}
					messages = append(messages, toolMsg)
					extra = append(extra, toolMsg)
					continue
				}
				if badArgs[tc.ID] {
					result = "[erreur] arguments de l'appel illisibles (JSON invalide ou tronqué) : l'outil n'a PAS été exécuté. Renvoie l'appel avec des arguments JSON complets et valides."
					cb(StreamEvent{ToolUsed: fillToolResult(&ToolUsedEvent{Name: tc.Function.Name, Desc: desc, Label: label, Done: true, ArgToks: flushArgToks()}, result)})
					toolMsg := Message{Role: "tool", ToolCallID: tc.ID, Content: result}
					messages = append(messages, toolMsg)
					extra = append(extra, toolMsg)
					continue
				}
				callKey := tc.Function.Name + "\x00" + tc.Function.Arguments
				revived := false
				if memo, seen := doneCalls[callKey]; seen && dedupableTool(tc.Function.Name) {
					if !dedupStillHolds(memo, ctxEpoch) && reviveCount[callKey] < maxRevives {
						reviveCount[callKey]++
						revived = true
					} else {
						repeatCount[callKey]++
						result = repeatedCallResult(memo.result, repeatCount[callKey])
						cb(StreamEvent{ToolUsed: fillToolResult(&ToolUsedEvent{Name: tc.Function.Name, Desc: desc, Label: label, Done: true, ArgToks: flushArgToks()}, result)})
						toolMsg := Message{Role: "tool", ToolCallID: tc.ID, Content: result}
						messages = append(messages, toolMsg)
						extra = append(extra, toolMsg)
						continue
					}
				}
				if caps.Aidros && args != nil && strings.HasPrefix(tc.Function.Name, "task_") {
					args[aidrosTaskSlug] = true
					args[jeanTaskSlugAvant] = true
				}
				switch tc.Function.Name {
				case "mem_search", "mem_grep":
					lim := 0
					if v, ok := args["limit"].(float64); ok {
						lim = int(v)
					}
					search := SearchMemory(ctx, label, lim)
					hits := search.Hits
					if len(hits) == 0 {
						result = "[aucun résultat]"
					} else {
						var b strings.Builder
						for _, h := range hits {
							if h.StartLine > 0 {
								fmt.Fprintf(&b, "- %s (lignes %d-%d) — %s\n  %s\n", h.File, h.StartLine, h.EndLine, h.Title, h.Snippet)
							} else {
								fmt.Fprintf(&b, "- %s — %s\n  %s\n", h.File, h.Title, h.Snippet)
							}
						}
						result = strings.TrimRight(b.String(), "\n")
					}
					if search.Note != "" {
						result += "\n[recherche lexicale : " + search.Note + "]"
					}
				case "mem_read":
					off, lim := 0, 0
					if v, ok := args["offset"].(float64); ok {
						off = int(v)
					}
					if v, ok := args["limit"].(float64); ok {
						lim = int(v)
					}
					if c, rerr := MemRead(label, off, lim); rerr != nil {
						result = "[erreur] " + rerr.Error()
					} else {
						result = c
					}
				case "mem_add":
					content, _ := args["content"].(string)
					if werr := MemAdd(label, content); werr != nil {
						result = "[erreur] " + werr.Error()
					} else {
						result = fmt.Sprintf("[ok] page '%s' créée", label)
						diff, diffAdd = addedDiff(content)
					}
				case "mem_edit":
					oldText, _ := args["old"].(string)
					newText, _ := args["new"].(string)
					if werr := MemEdit(label, oldText, newText); errors.Is(werr, errAlreadyApplied) {
						result = fmt.Sprintf("[ok] page '%s' %s", label, werr.Error())
					} else if werr != nil {
						result = "[erreur] " + werr.Error()
					} else {
						result = fmt.Sprintf("[ok] page '%s' modifiée", label)
						diff, diffAdd, diffDel = lineDiff(oldText, newText)
					}
				case "tracker":
					act, _ := args["action"].(string)
					nm, _ := args["name"].(string)
					wh, _ := args["when"].(string)
					txt, _ := args["text"].(string)
					evID, _ := args["id"].(string)
					switch strings.ToLower(strings.TrimSpace(act)) {
					case "add":
						if id, e := trackerAdd(nm, wh, txt); e != nil {
							result = "[erreur] " + e.Error()
						} else {
							result = fmt.Sprintf("[ok] point ajouté au tracker « %s » (id %s)", nm, id)
						}
					case "edit":
						if e := trackerEditEvent(slugify(nm), evID, wh, txt); e != nil {
							result = "[erreur] " + e.Error()
						} else {
							result = fmt.Sprintf("[ok] point %s modifié", evID)
						}
					case "delete":
						if strings.TrimSpace(evID) == "" {
							if e := trackerDelete(slugify(nm)); e != nil {
								result = "[erreur] " + e.Error()
							} else {
								result = fmt.Sprintf("[ok] tracker « %s » supprimé", nm)
							}
						} else if e := trackerDeleteEvent(slugify(nm), evID); e != nil {
							result = "[erreur] " + e.Error()
						} else {
							result = fmt.Sprintf("[ok] point %s supprimé", evID)
						}
					default:
						result = trackerView(nm, wh)
					}
				case "peer":
					result = runPeerTool(args)
				case "write":
					content, _ := args["content"].(string)
					result = fileWriteIn(ctx, label, content)
					if !strings.HasPrefix(result, "[erreur]") {
						diff, diffAdd = addedDiff(content)
					}
				case "edit":
					oldText, _ := args["old"].(string)
					newText, _ := args["new"].(string)
					result = fileEditIn(ctx, label, oldText, newText)
					if !strings.HasPrefix(result, "[erreur]") {
						diff, diffAdd, diffDel = lineDiff(oldText, newText)
					}
				case "bash":
					to := 0
					switch v := args["timeout"].(type) {
					case float64:
						to = int(v)
					case int:
						to = v
					}
					result = runShell(ctx, label, to)
				case "mem_delete":
					if werr := MemDelete(label); werr != nil {
						result = "[erreur] " + werr.Error()
					} else {
						result = fmt.Sprintf("[ok] page '%s' supprimée", label)
					}
				case "aidros_search", "aidros_remember", "aidros_forget", "aidros_note", "aidros_save", "aidros_read", "aidros_lesson", "aidros_patch", "aidros_merge", "aidros_rule", "aidros_projects", "aidros_project_mem", "aidros_project_file":
					if isAidrosReflecting(ctx) && args != nil {
						args["_silent"] = true
					}
					result, _ = aidrosToolCall(tc.Function.Name, args)
				case "recall":
					result = toolRecall(args)
				case "recall_search":
					result = toolRecallSearch(args)
				case "task_list":
					result = toolTaskList(args)
				case "see_image":
					result, visionImg = toolSeeImage(ctx, label)
				case "see_video":
					result, visionVideo = toolSeeVideo(ctx, label)
				case "task_create":
					result = toolTaskCreate(args)
				case "task_update":
					result = toolTaskUpdate(args)
				case "task_delete":
					result = toolTaskDelete(args)
				case "app":
					if strings.EqualFold(str(args["action"]), "check") {
						result, visionImg = toolAppCheck(ctx, args)
						break
					}
					result = toolApp(ctx, args)
					if !strings.HasPrefix(result, "[erreur]") {
						diff, diffAdd, diffDel = appDiff(args)
					}
				case "web_search":
					result = capWebOutput(toolWebSearch(args))
				case "web_images":
					result = capWebOutput(toolWebImages(args))
				case "web_open":
					result = capWebOutput(toolWebOpen(args))
				case "web_read":
					result = capWebOutput(toolWebRead(args))
				case "web_grep":
					result = capWebOutput(toolWebGrep(args))
				case "browser_open":
					result = capCUOutput(toolCUOpen(args))
				case "browser_snapshot":
					result = capCUOutput(toolCUSnapshot())
				case "browser_find":
					result = capCUOutput(toolCUFind(args))
				case "browser_click":
					result = capCUOutput(toolCUClick(args))
				case "browser_click_xy":
					result = capCUOutput(toolCUClickXY(args))
				case "browser_type":
					result = capCUOutput(toolCUType(args))
				case "browser_key":
					result = capCUOutput(toolCUKey(args))
				case "browser_scroll":
					result = capCUOutput(toolCUScroll(args))
				case "browser_screenshot":
					result, visionImg = toolCUScreenshot(ctx, args)
				default:
					if isMCPTool(tc.Function.Name) {
						result = mcpCall(tc.Function.Name, args)
					} else {
						result = outilInconnu(tc.Function.Name)
					}
				}
				result = capToolResultForTool(tc.Function.Name, result)
				if caps.Aidros && tc.Function.Name == "bash" && !isAidrosReflecting(ctx) {
					cmd, _ := args["command"].(string)
					result = aidrosNoteBashResult(aidrosFailed, cmd, result)
				}
				failed := strings.HasPrefix(result, "[erreur]")
				shot := ""
				if !failed {
					doneCalls[callKey] = callMemo{result: result, epoch: ctxEpoch}
					if cuAutoShotTool(tc.Function.Name) {
						shot = cuAutoShot()
					}
				}
				if revived && !failed {
					result = "[rappel] Cet appel exact avait déjà été exécuté plus tôt, mais le contexte a été compacté depuis : il a été rejoué pour te rendre le contenu. Ne le redemande pas.\n\n" + result
				}
				cb(StreamEvent{ToolUsed: fillToolResult(&ToolUsedEvent{Name: tc.Function.Name, Desc: desc, Label: label, Done: true, Diff: diff, Added: diffAdd, Removed: diffDel, ArgToks: flushArgToks(), Shot: shot}, result)})
				toolMsg := Message{Role: "tool", ToolCallID: tc.ID, Content: result}
				messages = append(messages, toolMsg)
				extra = append(extra, toolMsg)
				if visionImg != nil {
					imgText := "Image :"
					if label != "" {
						imgText = "Image demandée (" + label + ") :"
					}
					imgMsg := Message{Role: "user", Content: []map[string]any{
						{"type": "text", "text": imgText},
						visionImg,
					}}
					messages = append(messages, imgMsg)
					extra = append(extra, imgMsg)
				}
				if visionVideo != nil {
					vidText := "Vidéo :"
					if label != "" {
						vidText = "Vidéo demandée (" + label + ") :"
					}
					vidMsg := Message{Role: "user", Content: []map[string]any{
						{"type": "text", "text": vidText},
						visionVideo,
					}}
					messages = append(messages, vidMsg)
					extra = append(extra, vidMsg)
				}
			}
			stepMsgs := messages[stepStart:]
			if used := stats.PromptTokensTotal + stats.GenTokens + estimateTokens(stepMsgs); used >= compactRetryAt && compactWouldTrigger(messages, used) {
				yes, no := true, false
				cb(StreamEvent{Compacting: &yes})
				c, changed := compactMessages(ctx, messages, caps)
				cb(StreamEvent{Compacting: &no})
				logCompact("en-tour", used, messages, c, changed)
				if !changed {
					compactRetryAt = used + ctxWindow()/20
				}
				if changed {
					messages = c
					ctxEpoch++
					tools = withRecallTools(EnabledTools(caps), messages)
					if isAidrosSpace(ctx) {
						tools, descSet = withToolDesc(tools)
					}
					extra = nil
					cb(StreamEvent{NewHistory: append([]Message(nil), messages...)})
				}
			}
			if caps.Aidros && aidrosAnswerThenSave(assistant, stepMsgs) {
				return extra, nil
			}
			continue
		}
		if len(rejectedCalls) > 0 && len(tools) > 0 && !disableTools &&
			rejectedRetries < maxRejectedRetries && !memeNomsRefuses(rejectsPrecedents, rejectedCalls) {
			rejectedRetries++
			var rb strings.Builder
			rb.WriteString("[Aidros — message de l'application, pas de l'utilisateur] ")
			rb.WriteString("[appel d'outil refusé par le moteur] ")
			for i, nm := range rejectedCalls {
				if i > 0 {
					rb.WriteString(" ; ")
				}
				rb.WriteString(outilInconnu(nm))
			}
			rb.WriteString("\nCet appel n'a pas été exécuté et son contenu ne t'est pas parvenu. ")
			rb.WriteString("Relance avec l'un des noms ci-dessus, exactement tel qu'écrit, ou réponds en texte si tu as déjà l'information.")
			rej := rb.String()
			messages = append(messages, Message{Role: "user", Content: rej})
			cb(StreamEvent{DropReasoning: true})
			rejectsPrecedents = rejectedCalls
			continue
		}
		if strings.TrimSpace(assistantContent.String()) == "" {
			if len(tools) > 0 && !disableTools && nudgeCount < maxNudges {
				nudgeCount++
				cb(StreamEvent{DropReasoning: true})
				nudge := "You reasoned but did not call a tool or answer. Act NOW: call the appropriate tool directly (e.g. mem_search/mem_read/bash), or give your final answer if you already have the info. Don't explain, act."
				if nudgeCount > 1 {
					nudge = "You are stuck re-describing the same plan without executing it. Stop reasoning. In your NEXT message, either call ONE tool right now, or write your final answer in plain text using only what you already know — no more planning, no more thinking, act or answer this instant."
				}
				messages = append(messages, Message{Role: "user", Content: nudge})
				continue
			}
			cb(StreamEvent{Content: "_(le modèle n'a pas produit de réponse — finish: " + finishReason + ")_"})
		}
		return extra, nil
	}
}

var healthClient = &http.Client{Timeout: 3 * time.Second}

func healthCheck() bool {
	cfg := ReadConfig()
	if serviceCmdOf(cfg) != "" {
		return serviceCmdReady(cfg)
	} else if isExternalConfig(cfg) {
		return true
	}
	resp, err := healthClient.Get(fmt.Sprintf("http://localhost:%d/health", LLMPort()))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode == 200 {
		healthLastOK.Store(time.Now().UnixNano())
		return true
	}
	return false
}

var healthLastOK atomic.Int64
