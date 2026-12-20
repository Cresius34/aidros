package aidros

import (
	"encoding/json"
	"strings"
)

func repairToolArgs(raw string) (string, bool) {
	obj, ok := repairArgsObject(raw)
	if !ok {
		return "", false
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return "", false
	}
	return string(b), true
}

func repairArgsObject(s string) (map[string]any, bool) {
	try := func(s string) (map[string]any, bool) {
		a := map[string]any{}
		return a, json.Unmarshal([]byte(s), &a) == nil
	}
	s = stripArgsFence(strings.TrimSpace(s))
	if a, ok := try(s); ok {
		return a, true
	}
	var inner string
	if strings.HasPrefix(s, `"`) && json.Unmarshal([]byte(s), &inner) == nil {
		s = strings.TrimSpace(inner)
		if a, ok := try(s); ok {
			return a, true
		}
	}
	if i := strings.Index(s, "{"); i > 0 {
		s = s[i:]
	}
	if j := strings.LastIndex(s, "}"); j >= 0 && j < len(s)-1 && strings.Count(s[j:], `"`) == 0 {
		s = s[:j+1]
	}
	if a, ok := try(s); ok {
		return a, true
	}
	if !strings.HasPrefix(s, "{") {
		return nil, false
	}
	fixed, cut := sanitizeArgs(s)
	if cut {
		return nil, false
	}
	return try(fixed)
}

func stripArgsFence(s string) string {
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	if nl := strings.IndexByte(s, '\n'); nl >= 0 && !strings.ContainsAny(s[:nl], "{[\"") {
		s = s[nl+1:]
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
}

func sanitizeArgs(s string) (out string, cut bool) {
	var b strings.Builder
	var stack []byte
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			switch {
			case c == '\\' && i+1 < len(s):
				if quote == '\'' && s[i+1] == '\'' {
					b.WriteByte('\'')
				} else {
					b.WriteByte(c)
					b.WriteByte(s[i+1])
				}
				i++
			case c == quote:
				b.WriteByte('"')
				quote = 0
			case c == '"':
				b.WriteString(`\"`)
			case c == '\n':
				b.WriteString(`\n`)
			case c == '\r':
				b.WriteString(`\r`)
			case c == '\t':
				b.WriteString(`\t`)
			default:
				b.WriteByte(c)
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
			b.WriteByte('"')
		case '{':
			stack = append(stack, '}')
			b.WriteByte(c)
		case '[':
			stack = append(stack, ']')
			b.WriteByte(c)
		case '}', ']':
			if n := len(stack); n > 0 {
				stack = stack[:n-1]
			}
			b.WriteByte(c)
		case ',':
			j := i + 1
			for j < len(s) && strings.IndexByte(" \t\r\n", s[j]) >= 0 {
				j++
			}
			if j < len(s) && (s[j] == '}' || s[j] == ']') {
				continue
			}
			b.WriteByte(c)
		default:
			if py, js, ok := pyArgsLiteral(s, i); ok {
				b.WriteString(js)
				i += len(py) - 1
				continue
			}
			b.WriteByte(c)
		}
	}
	out = strings.TrimRight(b.String(), " \t\r\n,")
	for i := len(stack) - 1; i >= 0; i-- {
		out += string(stack[i])
	}
	return out, quote != 0
}

func pyArgsLiteral(s string, i int) (py, js string, ok bool) {
	if i > 0 && isArgsWordByte(s[i-1]) {
		return "", "", false
	}
	for _, l := range [][2]string{{"True", "true"}, {"False", "false"}, {"None", "null"}} {
		if strings.HasPrefix(s[i:], l[0]) && (i+len(l[0]) == len(s) || !isArgsWordByte(s[i+len(l[0])])) {
			return l[0], l[1], true
		}
	}
	return "", "", false
}

func isArgsWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
