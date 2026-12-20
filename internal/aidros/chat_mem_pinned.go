package aidros

import (
	"fmt"
	"strings"
)

const memReminderPrefix = "[MEMORY PAGES REMINDER]"

const memReminderMaxNames = 24

func collectReadPageNames(msgs []Message) []string {
	seen := map[string]bool{}
	var order []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		order = append(order, name)
	}
	readCall := map[string]string{}
	for _, m := range msgs {
		for _, tc := range m.ToolCalls {
			n, a := toolCallLegacy(tc)
			if n != "mem_read" || tc.ID == "" {
				continue
			}
			if f, _ := a["file"].(string); f != "" {
				readCall[tc.ID] = f
			}
		}
	}
	for _, m := range msgs {
		switch m.Role {
		case "system":
			for _, n := range parseReminderNames(msgText(m)) {
				add(n)
			}
		case "tool":
			name, ok := readCall[m.ToolCallID]
			if !ok {
				continue
			}
			if strings.HasPrefix(strings.TrimSpace(msgText(m)), "[erreur]") {
				continue
			}
			add(name)
		}
	}
	return order
}

func parseReminderNames(text string) []string {
	if !strings.HasPrefix(text, memReminderPrefix) {
		return nil
	}
	line := text
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	i := strings.LastIndex(line, ": ")
	if i < 0 {
		return nil
	}
	list := line[i+2:]
	var out []string
	for _, part := range strings.Split(list, ",") {
		if n := strings.TrimSpace(part); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func buildReminderMessage(names []string) (Message, bool) {
	if len(names) == 0 {
		return Message{}, false
	}
	if len(names) > memReminderMaxNames {
		names = names[len(names)-memReminderMaxNames:]
	}
	content := fmt.Sprintf("%s Memory pages you read earlier: %s\nTheir full content is no longer inline after context compaction — if any of them is relevant to what you're doing, mem_read it again so you have all the rules and info you need before answering.",
		memReminderPrefix, strings.Join(names, ", "))
	return Message{Role: "system", Content: content}, true
}

func stripReminder(msgs []Message) []Message {
	out := make([]Message, 0, len(msgs))
	for _, m := range msgs {
		if m.Role == "system" {
			if s, ok := m.Content.(string); ok && strings.HasPrefix(s, memReminderPrefix) {
				continue
			}
		}
		out = append(out, m)
	}
	return out
}

func remindReadMemPages(compacted, source []Message) []Message {
	if memMode() == MemOff {
		return compacted
	}
	names := collectReadPageNames(source)
	compacted = stripReminder(compacted)
	if m, ok := buildReminderMessage(names); ok {
		return append([]Message{m}, compacted...)
	}
	return compacted
}
