package aidros

import (
	"fmt"
	"strings"
)

const (
	lightToolMax  = 2000
	lightToolHead = 600
	lightToolTail = 400
	lightMark     = "[… résultat allégé :"
)

func lightProtectFrom(msgs []Message) int {
	users := 0
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			if users++; users == 2 {
				return i
			}
		}
	}
	return -1
}

func lightenMessages(msgs []Message, caps Caps) ([]Message, bool) {
	stop := lightProtectFrom(msgs)
	if stop <= 0 {
		return msgs, false
	}
	canArchive := caps.Agent && !caps.Terminal && compactEnabled()
	names := torsoToolNames(msgs[:stop])
	out := append([]Message(nil), msgs...)
	changed := false
	type pending struct {
		i          int
		head, tail string
		n          int
	}
	var shrink []pending
	var inputs []recallArchiveInput
	for i := 0; i < stop; i++ {
		m := out[i]
		s, ok := m.Content.(string)
		if !ok {
			continue
		}
		switch {
		case m.Role == "user" && strings.Contains(s, aidrosRecallMark):
			out[i].Content = s[:strings.Index(s, aidrosRecallMark)]
			changed = true
		case m.Role == "tool" && canArchive && !strings.Contains(s, lightMark):
			r := []rune(s)
			if len(r) <= lightToolMax {
				continue
			}
			shrink = append(shrink, pending{i, string(r[:lightToolHead]), string(r[len(r)-lightToolTail:]), len(r) - lightToolHead - lightToolTail})
			inputs = append(inputs, recallArchiveInput{Label: recallLabel(m.Role, names[m.ToolCallID], s), Role: m.Role, Content: s})
		}
	}
	if len(inputs) > 0 {
		if entries, err := recallArchive(inputs); err == nil && len(entries) == len(shrink) {
			for k, p := range shrink {
				out[p.i].Content = p.head + fmt.Sprintf("\n%s %d caractères retirés du contexte ; texte entier : recall(%s)]\n", lightMark, p.n, entries[k].id) + p.tail
				changed = true
			}
		}
	}
	return out, changed
}

func lightenEnough(before, after []Message) bool {
	b, a := estimateTokens(before), estimateTokens(after)
	return a*10 <= compactThreshold()*7 && a*5 <= b*4
}
