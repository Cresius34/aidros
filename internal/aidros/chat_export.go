package aidros

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type exportOpts struct {
	Format    string
	Reasoning bool
	Tools     bool
	Results   bool
	Turns     int
	SessionID string
}

func defaultExportOpts() exportOpts {
	return exportOpts{Format: "md", Reasoning: true, Tools: true, Results: true}
}

func exportOptsFromQuery(q map[string][]string) exportOpts {
	o := defaultExportOpts()
	get := func(k string) (string, bool) {
		v, ok := q[k]
		if !ok || len(v) == 0 {
			return "", false
		}
		return v[0], true
	}
	flag := func(k string, cur bool) bool {
		v, ok := get(k)
		if !ok {
			return cur
		}
		return v == "1" || v == "true" || v == "on"
	}
	if v, ok := get("format"); ok && v == "json" {
		o.Format = "json"
	}
	o.Reasoning = flag("reasoning", o.Reasoning)
	o.Tools = flag("tools", o.Tools)
	o.Results = flag("results", o.Results)
	if v, ok := get("turns"); ok {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			o.Turns = n
		}
	}
	if v, ok := get("id"); ok {
		o.SessionID = convIDDuJour(v)
	}
	if !o.Tools {
		o.Results = false
	}
	return o
}

type exportPayload struct {
	Version    string     `json:"ajean_version"`
	ExportedAt string     `json:"exported_at"`
	CtxUsed    int        `json:"ctx_used"`
	Messages   []Message  `json:"messages"`
	Log        []LogEvent `json:"log,omitempty"`
}

func (c *Conversation) ExportJSON(o exportOpts) ([]byte, error) {
	c.mu.Lock()
	msgs := append([]Message(nil), c.Messages...)
	ctxUsed := c.CtxUsed
	c.mu.Unlock()
	log := c.fullLog()

	if o.Turns > 0 {
		msgs = lastTurnsMessages(msgs, o.Turns)
		log = lastTurnsLog(log, o.Turns)
	}
	p := exportPayload{
		Version:    Version,
		ExportedAt: time.Now().Format(time.RFC3339),
		CtxUsed:    ctxUsed,
		Messages:   stripInlineImages(msgs),
		Log:        filterLog(log, o),
	}
	return json.MarshalIndent(p, "", "  ")
}

func stripInlineImages(msgs []Message) []Message {
	out := make([]Message, len(msgs))
	for i, m := range msgs {
		out[i] = m
		out[i].Content = stripInlineImagesValue(m.Content)
	}
	return out
}

func stripInlineImagesValue(v any) any {
	elide := func(part map[string]any) map[string]any {
		cp := make(map[string]any, len(part))
		for k, val := range part {
			cp[k] = val
		}
		if iu, ok := cp["image_url"].(map[string]any); ok {
			c2 := make(map[string]any, len(iu))
			for k, val := range iu {
				c2[k] = val
			}
			if url, ok := c2["url"].(string); ok && strings.HasPrefix(url, "data:") {
				c2["url"] = elideDataURI(url)
			}
			cp["image_url"] = c2
		}
		if iv, ok := cp["input_video"].(map[string]any); ok {
			c2 := make(map[string]any, len(iv))
			for k, val := range iv {
				c2[k] = val
			}
			for _, key := range []string{"url", "data"} {
				if s, ok := c2[key].(string); ok && strings.HasPrefix(s, "data:") {
					c2[key] = elideDataURI(s)
				}
			}
			cp["input_video"] = c2
		}
		return cp
	}
	switch parts := v.(type) {
	case []map[string]any:
		out := make([]map[string]any, len(parts))
		for i, p := range parts {
			out[i] = elide(p)
		}
		return out
	case []any:
		out := make([]any, len(parts))
		for i, p := range parts {
			if mp, ok := p.(map[string]any); ok {
				out[i] = elide(mp)
			} else {
				out[i] = p
			}
		}
		return out
	}
	return v
}

func elideDataURI(url string) string {
	if i := strings.Index(url, ","); i >= 0 {
		return url[:i+1] + fmt.Sprintf("<élidé — %s>", humanBytes(int64(len(url)-i-1)))
	}
	return "<image élidée>"
}

func filterLog(log []LogEvent, o exportOpts) []LogEvent {
	if o.Reasoning && o.Tools && o.Results {
		return log
	}
	out := make([]LogEvent, 0, len(log))
	for _, ev := range log {
		if _, ok := ev.Delta["reasoning_content"]; ok && !o.Reasoning {
			continue
		}
		if tu, ok := ev.Delta["tool_used"].(map[string]any); ok {
			if !o.Tools {
				continue
			}
			if !o.Results {
				cp := make(map[string]any, len(tu))
				for k, v := range tu {
					if k != "result" {
						cp[k] = v
					}
				}
				d := make(map[string]any, len(ev.Delta))
				for k, v := range ev.Delta {
					d[k] = v
				}
				d["tool_used"] = cp
				ev.Delta = d
			}
		}
		out = append(out, ev)
	}
	return out
}

func lastTurnsMessages(msgs []Message, n int) []Message {
	seen := 0
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != "user" {
			continue
		}
		seen++
		if seen == n {
			return msgs[i:]
		}
	}
	return msgs
}

func lastTurnsLog(log []LogEvent, n int) []LogEvent {
	seen := 0
	for i := len(log) - 1; i >= 0; i-- {
		if _, ok := log[i].Delta["user"]; !ok {
			continue
		}
		seen++
		if seen == n {
			return log[i:]
		}
	}
	return log
}

func (c *Conversation) ExportMarkdown(o exportOpts) string {
	snapshot := c.fullLog()
	if o.Turns > 0 {
		snapshot = lastTurnsLog(snapshot, o.Turns)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Conversation Aidros\n\nExportée le %s par Aidros %s.\n",
		time.Now().Format("02/01/2006 à 15:04"), Version)
	if note := exportNote(o); note != "" {
		fmt.Fprintf(&b, "\n%s\n", note)
	}

	openBubble := false
	head := func() {
		if !openBubble {
			b.WriteString("\n## Aidros\n")
			openBubble = true
		}
	}
	for _, ev := range coalesceReplay(snapshot, 0) {
		switch {
		case ev["user"] != nil:
			openBubble = false
			fmt.Fprintf(&b, "\n---\n\n## Vous\n\n%s\n", mdText(ev["user"]))
			if names := exportFileNames(ev["files"]); len(names) > 0 {
				fmt.Fprintf(&b, "\nFichiers joints : %s\n", strings.Join(names, ", "))
			}
		case ev["reasoning_content"] != nil:
			if !o.Reasoning {
				break
			}
			head()
			fmt.Fprintf(&b, "\n<details>\n<summary>Raisonnement</summary>\n\n%s\n\n</details>\n",
				mdText(ev["reasoning_content"]))
		case ev["content"] != nil:
			head()
			fmt.Fprintf(&b, "\n%s\n", mdText(ev["content"]))
		case ev["tool_used"] != nil:
			if !o.Tools {
				break
			}
			tu, _ := ev["tool_used"].(map[string]any)
			if tu == nil {
				break
			}
			head()
			label, _ := tu["label"].(string)
			name, _ := tu["name"].(string)
			if label == "" {
				label = name
			}
			fmt.Fprintf(&b, "\n> 🔧 **%s** — %s\n", mdInline(name), mdInline(label))
			if res, _ := tu["result"].(string); o.Results && strings.TrimSpace(res) != "" {
				fmt.Fprintf(&b, "\n```\n%s\n```\n", strings.TrimRight(res, "\n"))
			}
		case ev["compacted"] != nil:
			fmt.Fprintf(&b, "\n_(contexte compacté à cet endroit : les tours précédents ont été résumés pour le modèle, le fil ci-dessus reste complet)_\n")
		}
	}
	if !openBubble && len(snapshot) == 0 {
		b.WriteString("\n_Conversation vide._\n")
	}
	return b.String()
}

func exportNote(o exportOpts) string {
	var parts []string
	if o.Turns > 0 {
		parts = append(parts, fmt.Sprintf("%d derniers échanges seulement", o.Turns))
	}
	if !o.Reasoning {
		parts = append(parts, "raisonnements retirés")
	}
	if !o.Tools {
		parts = append(parts, "appels d'outils retirés")
	} else if !o.Results {
		parts = append(parts, "sorties d'outils retirées")
	}
	if len(parts) == 0 {
		return ""
	}
	return "_Export partiel : " + strings.Join(parts, ", ") + "._"
}

func mdText(v any) string {
	s, _ := v.(string)
	return strings.TrimRight(s, "\n")
}

func mdInline(v any) string {
	s, _ := v.(string)
	s = strings.ReplaceAll(s, "\n", " ")
	r := strings.NewReplacer("*", "\\*", "_", "\\_", "`", "\\`", "[", "\\[", "]", "\\]")
	return strings.TrimSpace(r.Replace(s))
}

func exportFilename(ext string) string {
	return "aidros-conversation-" + time.Now().Format("2006-01-02-1504") + "." + ext
}

func exportBody(o exportOpts) ([]byte, string, string, error) {
	target := conv
	if o.SessionID != "" && o.SessionID != conv.currentID() {
		a, ok := loadArchive(o.SessionID)
		if !ok {
			return nil, "", "", fmt.Errorf("session introuvable")
		}
		target = &Conversation{ID: a.ID, Messages: a.Messages, Log: a.Log, Seq: a.Seq, CtxUsed: a.CtxUsed}
	}
	if o.Format == "json" {
		b, err := target.ExportJSON(o)
		return b, "application/json; charset=utf-8", "json", err
	}
	return []byte(target.ExportMarkdown(o)), "text/markdown; charset=utf-8", "md", nil
}

func cmdExport(args []string) error {
	o := defaultExportOpts()
	out := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--json", "-j":
			o.Format = "json"
		case "--md", "--markdown", "-m":
			o.Format = "md"
		case "--no-reasoning":
			o.Reasoning = false
		case "--no-tools":
			o.Tools, o.Results = false, false
		case "--no-results":
			o.Results = false
		case "--last":
			if i+1 >= len(args) {
				return fmt.Errorf("--last attend un nombre d'échanges")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n <= 0 {
				return fmt.Errorf("--last : nombre d'échanges invalide (%s)", args[i])
			}
			o.Turns = n
		default:
			if strings.HasPrefix(a, "-") && a != "-" {
				return fmt.Errorf("option inconnue : %s (voir « aidros help »)", a)
			}
			out = a
		}
	}
	if strings.HasSuffix(strings.ToLower(out), ".json") {
		o.Format = "json"
	} else if strings.HasSuffix(strings.ToLower(out), ".md") {
		o.Format = "md"
	}

	LoadConversation()
	body, _, ext, err := exportBody(o)
	if err != nil {
		return err
	}

	if out == "-" {
		_, err := os.Stdout.Write(body)
		return err
	}
	if out == "" {
		out = exportFilename(ext)
	}
	if err := os.WriteFile(out, body, 0o644); err != nil {
		return err
	}
	conv.mu.Lock()
	n := len(conv.Messages)
	conv.mu.Unlock()
	fmt.Printf("%s %s (%d messages, %s)\n", green("[ok]"), out, n, humanBytes(int64(len(body))))
	return nil
}

func handleChatExport(w http.ResponseWriter, r *http.Request) {
	o := exportOptsFromQuery(r.URL.Query())
	body, ctype, ext, err := exportBody(o)
	if err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", `attachment; filename="`+exportFilename(ext)+`"`)
	w.Header().Set("Content-Length", fmt.Sprint(len(body)))
	_, _ = w.Write(body)
}

func exportFileNames(v any) []string {
	var out []string
	switch files := v.(type) {
	case []attachInfo:
		for _, f := range files {
			out = append(out, f.Name)
		}
	case []any:
		for _, it := range files {
			if m, ok := it.(map[string]any); ok {
				if n, ok := m["name"].(string); ok && n != "" {
					out = append(out, n)
				}
			}
		}
	}
	return out
}
