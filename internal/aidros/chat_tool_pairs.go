package aidros

import "fmt"

const toolInterruptedMarker = "[interrompu] l'appel d'outil n'a pas été exécuté (arrêt demandé)."

func repairToolPairs(msgs []Message) []Message {
	if len(msgs) == 0 {
		return msgs
	}
	out := make([]Message, 0, len(msgs))
	for i := 0; i < len(msgs); i++ {
		m := msgs[i]
		if m.Role == "tool" {
			continue
		}
		if m.Role != "assistant" || len(m.ToolCalls) == 0 {
			out = append(out, m)
			continue
		}
		calls := append([]ToolCall(nil), m.ToolCalls...)
		want := make([]string, len(calls))
		known := make(map[string]bool, len(calls))
		for k := range calls {
			id := calls[k].ID
			if id == "" {
				id = fmt.Sprintf("call_repair_%d_%d", i, k)
				calls[k].ID = id
			}
			want[k] = id
			known[id] = true
		}
		m.ToolCalls = calls
		out = append(out, m)

		got := make(map[string]Message, len(calls))
		var deferred []Message
		for i+1 < len(msgs) {
			n := msgs[i+1]
			if n.Role == "tool" {
				if !known[n.ToolCallID] {
					break
				}
				if _, dup := got[n.ToolCallID]; !dup {
					got[n.ToolCallID] = n
				}
				i++
				continue
			}
			if hasMediaParts(n) {
				deferred = append(deferred, n)
				i++
				continue
			}
			break
		}
		for _, id := range want {
			if r, ok := got[id]; ok {
				out = append(out, r)
				continue
			}
			out = append(out, Message{Role: "tool", ToolCallID: id, Content: toolInterruptedMarker})
		}
		out = append(out, deferred...)
	}
	return out
}

func hasMediaParts(m Message) bool {
	if m.Role != "user" {
		return false
	}
	estMedia := func(p any) bool {
		part, ok := p.(map[string]any)
		if !ok {
			return false
		}
		switch part["type"] {
		case "image_url", "input_video":
			return true
		}
		return false
	}
	switch c := m.Content.(type) {
	case []map[string]any:
		for _, p := range c {
			if estMedia(p) {
				return true
			}
		}
	case []any:
		for _, p := range c {
			if estMedia(p) {
				return true
			}
		}
	}
	return false
}
