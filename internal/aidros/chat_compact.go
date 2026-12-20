package aidros

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const (
	compactTriggerFrac    = 0.75
	compactFracMin        = 50
	compactFracMax        = 100
	compactTailFrac       = 0.20
	compactToolPruneLen   = 200
	compactToolSummaryLen = 1200
)

const compactPrunedMarker = "[Old tool result removed to save context. The important content is in the summary above — do NOT call this tool again to fetch it back.]"

const compactSummaryPrefix = "[CONTEXT COMPACTED]"

func compactEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(ReadConfig()["COMPACT"])) {
	case "off", "false", "0", "no", "non":
		return false
	}
	return true
}

func ctxWindow() int {
	cfg := ReadConfig()
	n := 32768
	if v := cfg["CTX"]; v != "" {
		if c, err := strconv.Atoi(v); err == nil && c > 0 {
			n = c
		}
	}
	return n
}

func compactMaxTokens() int {
	n, err := strconv.Atoi(strings.TrimSpace(ReadConfig()["COMPACT_MAX"]))
	if err != nil || n <= 0 {
		return 0
	}
	return max(n, 8192)
}

func compactFrac() float64 {
	v := strings.TrimSpace(ReadConfig()["COMPACT_FRAC"])
	if v == "" {
		return compactTriggerFrac
	}
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSuffix(v, "%"), " "))
	if err != nil {
		if f, ferr := strconv.ParseFloat(v, 64); ferr == nil {
			n, err = int(f), nil
		}
	}
	if err != nil || n < compactFracMin || n > compactFracMax {
		return compactTriggerFrac
	}
	return float64(n) / 100
}

func compactFracPercent() int { return int(compactFrac() * 100) }

func compactSafetyMargin(window int) int {
	m := window / 20
	if m < 8192 {
		m = 8192
	}
	if m > window/4 {
		m = window / 4
	}
	return m
}

func compactThreshold() int {
	th := int(float64(ctxWindow()) * compactFrac())
	if m := compactMaxTokens(); m > 0 && m < th {
		th = m
	}
	if ceiling := ctxWindow() - compactSafetyMargin(ctxWindow()); th > ceiling {
		th = ceiling
	}
	return th
}

func compactSummaryBudget() int {
	n := ctxWindow() * 4 / 100
	if n < 700 {
		n = 700
	}
	if n > 1600 {
		n = 1600
	}
	return n
}

const imageLostMarker = " [image — not kept past this point in the conversation once summarized; call see_image on the same file again if you still need to see it]"

const videoLostMarker = " [video — not kept past this point in the conversation once summarized; call see_video on the same file again if you still need to see it]"

func msgText(m Message) string {
	switch v := m.Content.(type) {
	case string:
		return v
	case []map[string]any:
		var b strings.Builder
		for _, part := range v {
			switch part["type"] {
			case "text":
				if s, ok := part["text"].(string); ok {
					b.WriteString(s)
				}
			case "image_url":
				b.WriteString(imageLostMarker)
			case "input_video":
				b.WriteString(videoLostMarker)
			}
		}
		return b.String()
	case []any:
		var b strings.Builder
		for _, p := range v {
			part, ok := p.(map[string]any)
			if !ok {
				continue
			}
			switch part["type"] {
			case "text":
				if s, ok := part["text"].(string); ok {
					b.WriteString(s)
				}
			case "image_url":
				b.WriteString(imageLostMarker)
			case "input_video":
				b.WriteString(videoLostMarker)
			}
		}
		return b.String()
	}
	return ""
}

func msgTokens(m Message) int {
	n := 4
	n += len(msgText(m)) / 4
	for _, tc := range m.ToolCalls {
		n += (len(tc.Function.Name) + len(tc.Function.Arguments)) / 4
	}
	return n
}

func estimateTokens(msgs []Message) int {
	total := 0
	for _, m := range msgs {
		total += msgTokens(m)
	}
	return total
}

func compactWouldTrigger(msgs []Message, knownTokens int) bool {
	if !compactEnabled() {
		return false
	}
	used := knownTokens
	if used <= 0 {
		used = estimateTokens(msgs)
	}
	return used >= compactThreshold()
}

var compactLogOut io.Writer = os.Stderr

func logCompact(phase string, used int, before, after []Message, changed bool) {
	fmt.Fprintf(compactLogOut, "[compact] %s ctx=%d seuil=%d/%d est_avant=%d est_apres=%d msgs=%d→%d changé=%v\n",
		phase, used, compactThreshold(), ctxWindow(),
		estimateTokens(before), estimateTokens(after), len(before), len(after), changed)
}

func contextOverflow(msg string, msgs []Message) bool {
	m := strings.ToLower(msg)
	for _, k := range []string{"context size", "context_size", "context length", "context_length",
		"context window", "n_ctx", "too many tokens", "prompt is too long", "exceeds the context"} {
		if strings.Contains(m, k) {
			return true
		}
	}
	return estimateTokens(msgs) >= int(float64(ctxWindow())*0.9)
}

func MaybeCompact(ctx context.Context, msgs []Message, caps Caps, knownTokens int) ([]Message, bool) {
	if !compactWouldTrigger(msgs, knownTokens) {
		return msgs, false
	}
	return compactMessages(ctx, msgs, caps)
}

func compactBounds(msgs []Message, tailBudget int) (head, tailStart int) {
	for head < len(msgs) && msgs[head].Role == "system" {
		head++
	}
	tailStart = len(msgs)
	acc := 0
	for i := len(msgs) - 1; i >= head; i-- {
		acc += msgTokens(msgs[i])
		tailStart = i
		if acc >= tailBudget {
			break
		}
	}
	for tailStart > head && msgs[tailStart].Role != "user" && msgs[tailStart].Role != "assistant" {
		tailStart--
	}
	return head, tailStart
}

func compactMessages(ctx context.Context, msgs []Message, caps Caps) ([]Message, bool) {
	if light, ok := lightenMessages(msgs, caps); ok {
		if lightenEnough(msgs, light) {
			logCompact("allègement", estimateTokens(msgs), msgs, light, true)
			return light, true
		}
		msgs = light
	}
	tailBudget := int(float64(estimateTokens(msgs)) * compactTailFrac)
	head, tailStart := compactBounds(msgs, tailBudget)

	if tailStart <= head {
		return msgs, false
	}

	torso := msgs[head:tailStart]

	archiveCandidates := make([]*recallArchiveInput, len(torso))
	if caps.Agent && !caps.Terminal && compactEnabled() {
		names := torsoToolNames(torso)
		for i, m := range torso {
			if !recallEligible(m) {
				continue
			}
			content := msgText(m)
			label := recallLabel(m.Role, names[m.ToolCallID], content)
			archiveCandidates[i] = &recallArchiveInput{Label: label, Role: m.Role, Content: content}
		}
	}

	forSummary := make([]Message, len(torso))
	for i, m := range torso {
		forSummary[i] = m
		if archiveCandidates[i] != nil {
			r := []rune(msgText(m))
			headTxt := string(r)
			if len(r) > recallSummaryHeadLen {
				headTxt = string(r[:recallSummaryHeadLen]) + "…"
			}
			forSummary[i].Content = headTxt + "\n[…reste de ce bloc omis ici]"
			continue
		}
		if m.Role == "tool" {
			if r := []rune(msgText(m)); len(r) > compactToolSummaryLen {
				forSummary[i].Content = string(r[:compactToolSummaryLen]) + "\n[…suite coupée]"
			}
		}
	}
	summary, err := summarizeTranscript(ctx, renderTranscript(forSummary))
	if err != nil {
		fmt.Fprintf(compactLogOut, "[compact] résumé raté : %v\n", err)
	} else if summaryLooksEmpty(summary) {
		fmt.Fprintf(compactLogOut, "[compact] résumé vide ou dégénéré (%d car.)\n", len([]rune(strings.TrimSpace(summary))))
	}
	tailHasUser := false
	for _, m := range msgs[tailStart:] {
		if m.Role == "user" {
			tailHasUser = true
			break
		}
	}
	summarized := err == nil && !summaryLooksEmpty(summary)
	var pending []Message
	for i := len(torso) - 1; i >= 0 && summarized && !tailHasUser; i-- {
		if torso[i].Role != "user" {
			continue
		}
		if strings.HasPrefix(msgText(torso[i]), compactSummaryPrefix) {
			continue
		}
		pending = []Message{torso[i]}
		break
	}
	assemble := func(ids []string) []Message {
		var index []recallEntry
		pruned := make([]Message, len(torso))
		for i, m := range torso {
			pruned[i] = m
			if ids != nil && ids[i] != "" {
				label := archiveCandidates[i].Label
				pruned[i].Content = recallMarker(ids[i], label)
				index = append(index, recallEntry{id: ids[i], label: label})
				continue
			}
			if m.Role == "tool" {
				if t := msgText(m); len(t) > compactToolPruneLen {
					pruned[i].Content = compactPrunedMarker
				}
			}
		}
		mid := pruned
		if summarized {
			mid = []Message{
				{Role: "user", Content: compactSummaryUserMsg(summary, index)},
				{Role: "assistant", Content: "Understood. I'll resume from exactly where I left off, using the findings above, and call recall(id) if I need the full content of an archived block, without redoing work that is already done."},
			}
		}
		out := make([]Message, 0, head+len(mid)+len(pending)+len(msgs)-tailStart)
		out = append(out, msgs[:head]...)
		out = append(out, mid...)
		out = append(out, pending...)
		out = append(out, msgs[tailStart:]...)
		return out
	}

	before := estimateTokens(msgs)
	reduces := func(out []Message) bool { return estimateTokens(out) <= before*4/5 }

	var blocks []recallArchiveInput
	for _, c := range archiveCandidates {
		if c != nil {
			blocks = append(blocks, *c)
		}
	}
	if len(blocks) > 0 {
		worst := make([]string, len(torso))
		for i, c := range archiveCandidates {
			if c != nil {
				worst[i] = "r" + strings.Repeat("9", 20)
			}
		}
		if !reduces(assemble(worst)) {
			return msgs, false
		}
		entries, aerr := recallArchive(blocks)
		if aerr == nil && len(entries) == len(blocks) {
			ids := make([]string, len(torso))
			n := 0
			for i, c := range archiveCandidates {
				if c != nil {
					ids[i] = entries[n].id
					n++
				}
			}
			return assemble(ids), true
		}
		fmt.Fprintf(compactLogOut, "[compact] archivage recall raté, compaction sans rappel : %v\n", aerr)
	}
	out := assemble(nil)
	if !reduces(out) {
		return msgs, false
	}
	return out, true
}

func summaryLooksEmpty(s string) bool {
	s = strings.TrimSpace(s)
	if len([]rune(s)) < 40 {
		return true
	}
	var real strings.Builder
	for _, f := range strings.Fields(s) {
		low := strings.ToLower(strings.Trim(f, ".,;:()[]-•*"))
		if strings.HasPrefix(low, "recall:r") || strings.HasPrefix(low, "recall(") {
			continue
		}
		real.WriteString(f)
		real.WriteString(" ")
	}
	return len([]rune(strings.TrimSpace(real.String()))) < 40
}

type recallEntry struct{ id, label string }

func recallEligible(m Message) bool {
	switch m.Role {
	case "tool", "user", "assistant":
	default:
		return false
	}
	t := msgText(m)
	if len([]rune(t)) <= recallArchiveMinLen {
		return false
	}
	return !strings.HasPrefix(t, compactSummaryPrefix)
}

func torsoToolNames(torso []Message) map[string]string {
	names := map[string]string{}
	for _, m := range torso {
		for _, tc := range m.ToolCalls {
			if tc.ID != "" {
				names[tc.ID], _ = toolCallLegacy(tc)
			}
		}
	}
	return names
}

func recallMarker(id, label string) string {
	return fmt.Sprintf("[Block archived to save context — full content retrievable with recall(\"%s\") (%s). Do NOT re-run a tool to fetch it back.]", id, label)
}

func compactSummaryUserMsg(summary string, index []recallEntry) string {
	var b strings.Builder
	b.WriteString(compactSummaryPrefix)
	if len(index) > 0 {
		b.WriteString(" The earlier turns of this conversation were summarized to save context, but nothing is lost: any block referenced below (or in the summary) as recall:rN can be brought back verbatim with the recall(id) tool, and recall_search(\"keywords\") finds older archived blocks not listed here. Here is the summary:\n\n")
	} else {
		b.WriteString(" The earlier turns of this conversation were summarized to save context. Here is the summary:\n\n")
	}
	b.WriteString(summary)
	if len(index) > 0 {
		b.WriteString("\n\nArchived blocks you can bring back with recall(id):\n")
		for _, e := range index {
			fmt.Fprintf(&b, "- %s — %s\n", e.id, e.label)
		}
		b.WriteString("Only recall a block when you actually need its full content.")
	}
	return b.String()
}

func renderTranscript(msgs []Message) string {
	var b strings.Builder
	for _, m := range msgs {
		switch m.Role {
		case "user":
			fmt.Fprintf(&b, "User: %s\n", msgText(m))
		case "assistant":
			if t := msgText(m); t != "" {
				fmt.Fprintf(&b, "Assistant: %s\n", t)
			}
			for _, tc := range m.ToolCalls {
				fmt.Fprintf(&b, "Assistant → tool %s(%s)\n", tc.Function.Name, tc.Function.Arguments)
			}
		case "tool":
			fmt.Fprintf(&b, "Tool result: %s\n", msgText(m))
		case "system":
			fmt.Fprintf(&b, "System: %s\n", msgText(m))
		}
	}
	s := b.String()
	maxChars := int(float64(ctxWindow()) * 2.8)
	if maxChars > 0 && len(s) > maxChars {
		s = "[…start truncated…]\n" + s[len(s)-maxChars:]
	}
	return s
}

type summarizeResp struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

const compactSummaryPrompt = `You are a context compactor. You are given the transcript of the older turns of a conversation between a user and an AI assistant (with its tools). The PURPOSE of your summary is to let the conversation continue in a fresh, smaller context WITHOUT losing any information that is useful or important to understand what came before and keep working — preserve everything that matters, drop only what is redundant.

The assistant is MID-TASK: it will read your summary and must resume exactly where it left off, WITHOUT redoing work it has already done. Its own internal reasoning is NOT part of the transcript and is lost — your summary is the only memory it keeps.

Summarize densely and faithfully, keeping ONLY the essentials:
- The user's CURRENT request, goal(s) and constraints
- FINDINGS: the concrete information already gathered — facts, figures, dates, names, URLs, file paths, values, config. This is the most important part: whatever is not here is lost and will have to be looked up again.
- Sources already consulted (URLs opened, files read, commands run) — so they are not consulted a second time
- Decisions made and established facts
- STATE OF PROGRESS: what is already answered, what is still missing, and the next concrete step

A pilot instruction — how the turn itself was to be run (stop, resume, continue, redo, be shorter, change source, switch model) — was answered the moment it was acted on: list it as DONE work, never as an open constraint. Only a request the assistant has not yet answered stays open. The user's standing rules (what to remember, how to work, what not to touch) are not pilot instructions: keep them.

Strict rules: no preamble or conclusion, no verbatim or long quotes, no throwaway detail. Use short bullet points. Be as concise as you can WHILE keeping every fact, decision and still-open task: a detail you drop here is lost for good, so when in doubt keep it. This is a dense compression summary, not a report. Always write ACTUAL prose sentences/bullets — never answer with just an id or a reference.
Write the summary in the SAME language as the conversation.`

func summarizeTranscript(ctx context.Context, transcript string) (string, error) {
	sys := compactSummaryPrompt

	budget := compactSummaryBudget()

	ep := resolveChatEndpoint()
	payload := map[string]any{
		"model": ep.Model,
		"messages": []Message{
			{Role: "system", Content: sys},
			{Role: "user", Content: transcript},
		},
		"stream":      false,
		"temperature": 0.2,
		"max_tokens":  budget,
	}
	if !ep.External {
		payload["chat_template_kwargs"] = map[string]any{"enable_thinking": false}
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", ep.URL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if ep.External {
		if ep.Key != "" {
			req.Header.Set("Authorization", "Bearer "+ep.Key)
		}
	} else {
		authHeader(req)
	}
	resp, err := doLLM(req)
	if err != nil {
		return "", friendlyLLMError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return "", fmt.Errorf("résumé: llama-server %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out summarizeResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("résumé: réponse vide")
	}
	c := out.Choices[0].Message.Content
	if i := strings.LastIndex(c, thinkClose); i >= 0 {
		c = c[i+len(thinkClose):]
	}
	c = strings.TrimSpace(c)
	maxChars := budget * 4
	if r := []rune(c); len(r) > maxChars {
		c = strings.TrimSpace(string(r[:maxChars])) + " […]"
	}
	return c, nil
}

var reqTokensRe = regexp.MustCompile(`request \((\d+) tokens\)`)

func overflowTokens(msg string) int {
	if m := reqTokensRe.FindStringSubmatch(msg); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

const shrinkTruncMarker = "\n[…tronqué : contexte plein. Relance l'outil de façon plus ciblée si tu as besoin de la suite]"

func shrinkToFit(msgs []Message, actual int) ([]Message, bool) {
	est := estimateTokens(msgs)
	if est <= 0 {
		return msgs, false
	}
	ratio := 1.0
	if actual > est {
		ratio = float64(actual) / float64(est)
	}
	target := int(float64(ctxWindow()) * 0.6 / ratio)
	out := append([]Message(nil), msgs...)
	for i := range out {
		if estimateTokens(out) <= target {
			break
		}
		if out[i].Role != "tool" {
			continue
		}
		if r := []rune(msgText(out[i])); len(r) > 2000 {
			out[i].Content = string(r[:1500]) + shrinkTruncMarker
		}
	}
	head := 0
	for head < len(out) && out[head].Role == "system" {
		head++
	}
	for estimateTokens(out) > target {
		next := -1
		for k := head + 1; k < len(out); k++ {
			if out[k].Role == "user" {
				next = k
				break
			}
		}
		if next < 0 {
			break
		}
		out = append(out[:head:head], out[next:]...)
	}
	return out, estimateTokens(out) < est
}

const toolResultMax = 30000

func capToolResult(s string) string {
	if r := []rune(s); len(r) > toolResultMax {
		return string(r[:toolResultMax]) + "\n[…tronqué : résultat trop long. Cible une partie plus précise si tu as besoin de la suite]"
	}
	return s
}
