package aidros

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	cmdOutputHead      = 3000
	keptCmdOutput      = 10
	cmdOutputGlob      = "aidros-sortie-*.txt"
	cmdOutputGlobAvant = "ajean-sortie-*.txt"
)

func toolOutputLimit() int {
	return max(toolMaxOutput, int(float64(ctxWindow())*caracteresParJetonContexte*toolOutputPartContexte))
}

func capToolResultForTool(name, result string) string {
	if name == "bash" {
		return result
	}
	return capToolResult(result)
}

func cmdOutput(s string) string {
	s = cleanTermOutput(s)
	limit := toolOutputLimit()
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	how := "filtre la sortie (grep, head, tail) pour voir le milieu"
	if p := saveCmdOutput(s); p != "" {
		how = "la sortie entière est dans " + filepath.ToSlash(p) + " : cherche dedans (grep) au lieu de relancer la commande"
	}
	r := []rune(s)
	head, tail := string(r[:cmdOutputHead]), string(r[len(r)-(limit-cmdOutputHead):])
	return head + fmt.Sprintf("\n… [%d caractères coupés : %s] …\n", len(r)-limit, how) + tail
}

func cleanTermOutput(s string) string {
	dirty := false
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 && c != '\n' && c != '\t' || c == 0x7f {
			dirty = true
			break
		}
	}
	if !dirty {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == 0x1b:
			i = termEscapeEnd(s, i)
		case c == '\b':
			if n := len(b); n > 0 && b[n-1] != '\n' && b[n-1] != '\r' {
				_, w := utf8.DecodeLastRune(b)
				b = b[:n-w]
			}
			i++
		case c == '\n' || c == '\t' || c == '\r':
			b = append(b, c)
			i++
		case c < 0x20 || c == 0x7f:
			i++
		default:
			b = append(b, c)
			i++
		}
	}
	s = string(b)
	if !strings.Contains(s, "\r") {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if !strings.Contains(l, "\r") {
			continue
		}
		last := ""
		for _, seg := range strings.Split(l, "\r") {
			if seg != "" {
				last = seg
			}
		}
		lines[i] = last
	}
	return strings.Join(lines, "\n")
}

func termEscapeEnd(s string, i int) int {
	if i+1 >= len(s) {
		return len(s)
	}
	switch c := s[i+1]; {
	case c == '[':
		j := i + 2
		for j < len(s) && s[j] >= 0x20 && s[j] <= 0x3f {
			j++
		}
		if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
			return j + 1
		}
		return j
	case c == ']' || c == 'P' || c == 'X' || c == '^' || c == '_':
		for j := i + 2; j < len(s); j++ {
			switch {
			case s[j] == 0x07:
				return j + 1
			case s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\':
				return j + 2
			case s[j] == '\n':
				return j
			}
		}
		return len(s)
	case c >= 0x20 && c <= 0x2f:
		j := i + 1
		for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
			j++
		}
		return min(j+1, len(s))
	case c < 0x20 || c >= 0x80:
		return i + 1
	}
	return i + 2
}

func saveCmdOutput(s string) string {
	f, err := os.CreateTemp("", cmdOutputGlob)
	if err != nil {
		return ""
	}
	_, err = f.WriteString(s)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return ""
	}
	pruneCmdOutputs()
	return f.Name()
}

func pruneCmdOutputs() {
	files, _ := filepath.Glob(filepath.Join(os.TempDir(), cmdOutputGlob))
	avant, _ := filepath.Glob(filepath.Join(os.TempDir(), cmdOutputGlobAvant))
	files = append(files, avant...)
	if len(files) <= keptCmdOutput {
		return
	}
	type saved struct {
		path string
		at   int64
	}
	var all []saved
	for _, p := range files {
		if st, err := os.Stat(p); err == nil {
			all = append(all, saved{p, st.ModTime().UnixNano()})
		}
	}
	sort.Slice(all, func(a, b int) bool { return all[a].at > all[b].at })
	for _, f := range all[min(len(all), keptCmdOutput):] {
		os.Remove(f.path)
	}
}
