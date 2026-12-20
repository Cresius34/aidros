package aidros

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	aidrosFixKind     = "correctif"
	aidrosFixSeen     = 300
	aidrosFixChars    = 500
	aidrosFixSigChars = 160
	aidrosFixHint     = 260
	aidrosFixFresh    = 30 * 24 * time.Hour
)

type aidrosFailure struct{ cmd, res string }

func bashFailed(res string) bool {
	if strings.HasPrefix(res, "[erreur") || strings.HasPrefix(res, "[timeout") {
		return true
	}
	if rest, ok := strings.CutPrefix(res, "exit: "); ok {
		return !strings.HasPrefix(rest, "0\n") && rest != "0"
	}
	return false
}

func aidrosNoteBashResult(failedAt map[string]aidrosFailure, cmd, res string) string {
	if bashFailed(res) {
		failedAt["bash"] = aidrosFailure{cmd, res}
		return res + aidrosKnownFix(res)
	}
	if f, ok := failedAt["bash"]; ok {
		delete(failedAt, "bash")
		if squashSpaces(f.cmd) != squashSpaces(cmd) && commandSimilarity(f.cmd, cmd) >= 0.3 {
			jeanLogFix(f.res, "`"+clipRunes(squashSpaces(f.cmd), 200)+"` a échoué ; puis `"+clipRunes(squashSpaces(cmd), 300)+"` a marché")
		}
	}
	return res
}

func commandSimilarity(a, b string) float64 {
	wa, wb := map[string]bool{}, map[string]bool{}
	for _, w := range strings.Fields(a) {
		wa[w] = true
	}
	for _, w := range strings.Fields(b) {
		wb[w] = true
	}
	common := 0
	for w := range wa {
		if wb[w] {
			common++
		}
	}
	if n := len(wa) + len(wb) - common; n > 0 {
		return float64(common) / float64(n)
	}
	return 0
}

func jeanLogFix(errText, fix string) {
	sig := errorSignature(errText)
	if sig == "" || strings.TrimSpace(fix) == "" {
		return
	}
	fix = clipRunes(fix, aidrosFixChars)
	since := time.Now().Add(-aidrosFixFresh)
	aidrosMu.Lock()
	defer aidrosMu.Unlock()
	all := aidrosJournalAll()
	for i := len(all) - 1; i >= 0 && all[i].When.After(since); i-- {
		if f, ok := parseAidrosFix(all[i].Text); ok && all[i].Kind == aidrosFixKind && f.sig == sig && foldSearch(squashSpaces(f.fix)) == foldSearch(squashSpaces(fix)) {
			return
		}
	}
	text := fmt.Sprintf("Erreur : %s\nVue : %s\nCorrectif : %s", sig, clipRunes(squashSpaces(errorLine(errText)), aidrosFixSeen), fix)
	if err := aidrosAppendLocked(aidrosFixKind, text); err != nil {
		fmt.Fprintf(os.Stderr, "[aidros] correctif non écrit : %v\n", err)
	}
}

func aidrosKnownFix(errText string) string {
	sig := errorSignature(errText)
	if sig == "" {
		return ""
	}
	aidrosMu.Lock()
	all := aidrosJournalAll()
	aidrosMu.Unlock()
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].Kind != aidrosFixKind {
			continue
		}
		if f, ok := parseAidrosFix(all[i].Text); ok && f.sig == sig {
			return fmt.Sprintf("\n[mémoire] Erreur déjà rencontrée (%s) : %s", all[i].When.In(loc(defaultTaskTZ())).Format("2006-01-02"), clipRunes(squashSpaces(f.fix), aidrosFixHint))
		}
	}
	return ""
}

type aidrosFixNote struct{ sig, fix string }

func parseAidrosFix(text string) (aidrosFixNote, bool) {
	var f aidrosFixNote
	head, fix, ok := strings.Cut(text, "\nCorrectif : ")
	if !ok {
		return f, false
	}
	f.fix = strings.TrimSpace(fix)
	for _, l := range strings.Split(head, "\n") {
		if v, ok := strings.CutPrefix(l, "Erreur : "); ok {
			f.sig = strings.TrimSpace(v)
		}
	}
	return f, f.sig != ""
}

var (
	errWordRe  = regexp.MustCompile(`error|err!|exception|fail|fatal|denied|refused|cannot|can't|could not|couldn't|unable|invalid|not found|no such|not recognized|undefined|unknown|unexpected|missing|timed out|timeout|forbidden|unauthorized|permission|panic|abort|erreur|echec|impossible|introuvable|refuse|interdit|n'existe pas|n'est pas reconnu|inconnu|manquant`)
	exitLineRe = regexp.MustCompile(`^(exit: -?\d+|stdout:|stderr:|\[timeout[^\]]*\])$`)

	sigKeepRe = regexp.MustCompile(`\b(?:http|status|code|errno|exit|error|erreur|winerror)[ :=#]+\d{1,4}\b|\b0x[0-9a-f]{8}\b` +
		`|\bhttp/\d(?:\.\d)? \d{3}\b|\b[1-5]\d\d (?:client|server) error\b|\berror: \([1-5]\d\d\)|\bcurl: \(\d+\)` +
		`|\b(?:cs|ts|lnk|c|e|ora-)\d{3,5}\b`)
	sigURLRe    = regexp.MustCompile(`https?://([^/\s"'<>]+)[^\s"'<>]*`)
	sigUUIDRe   = regexp.MustCompile(`\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	sigQuoteRe  = regexp.MustCompile("\"[^\"\\n]*\"|`[^`\\n]*`|«[^»\\n]*»|“[^”\\n]*”")
	sigSingleRe = regexp.MustCompile(`(^|[\s(\[{:=,])'[^'\n]*'`)
	sigWinRe    = regexp.MustCompile(`\b[a-z]:[\\/][^\s"'<>|\x01]*|\\\\[^\s"'<>|\x01]+`)
	sigPathRe   = regexp.MustCompile(`(^|[\s(=,])(?:~|\.{1,2})?/[^\s"'<>\x01]+`)
	sigRelRe    = regexp.MustCompile(`[\w.-]+(?:[\\/][\w.-]+)+`)
	sigFileRe   = regexp.MustCompile(`\b[\w-]+(?:\.[\w-]+)*\.(?:go|py|js|mjs|cjs|ts|tsx|jsx|json|ya?ml|toml|ini|cfg|conf|txt|md|csv|tsv|log|html?|css|xml|sh|ps1|bat|cmd|exe|dll|so|c|h|cpp|hpp|cs|java|rb|php|rs|sql|db|xlsx?|docx?|pptx?|pdf|png|jpe?g|gif|zip|tar|gz)\b`)
	sigTimeRe   = regexp.MustCompile(`\b\d+(?:[.,]\d+)?(?:h|m|s|ms|us|ns)(?:\d+(?:[.,]\d+)?(?:m|s|ms|us|ns))*\b|\b\d+(?:[.,]\d+)? ?(?:secondes?|seconds?|secs?|minutes?|mins?)\b`)
	sigHexRe    = regexp.MustCompile(`\b0x[0-9a-f]+\b|\b[0-9a-f]{7,}\b`)
	sigNumRe    = regexp.MustCompile(`\d+(?:[.,:]\d+)*`)
	sigMarkRe   = regexp.MustCompile(`<(?:q|path|file|time|hex|id|n)>`)
)

func errorLine(s string) string {
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "[erreur]")); l != "" && !exitLineRe.MatchString(l) {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	k := 0
	for i, l := range lines {
		if strings.HasPrefix(l, "Traceback (most recent call last)") {
			k = len(lines) - 1
			break
		}
		if errWordRe.MatchString(foldSearch(l)) {
			k = i
			break
		}
	}
	if line := lines[k]; len([]rune(line)) < 12 && k+1 < len(lines) {
		return line + " " + lines[k+1]
	}
	return lines[k]
}

func errorSignature(s string) string {
	line := foldSearch(errorLine(s))
	if line == "" {
		return ""
	}
	var kept []string
	line = sigKeepRe.ReplaceAllStringFunc(line, func(k string) string {
		kept = append(kept, k)
		return "\x01" + string(rune('a'+len(kept)-1)) + "\x02"
	})
	line = sigURLRe.ReplaceAllString(line, "$1")
	line = sigUUIDRe.ReplaceAllString(line, "<id>")
	line = sigQuoteRe.ReplaceAllString(line, "<q>")
	line = sigSingleRe.ReplaceAllString(line, "$1<q>")
	line = sigWinRe.ReplaceAllString(line, "<path>")
	line = sigPathRe.ReplaceAllString(line, "$1<path>")
	line = sigRelRe.ReplaceAllString(line, "<path>")
	line = sigFileRe.ReplaceAllString(line, "<file>")
	line = sigTimeRe.ReplaceAllString(line, "<time>")
	line = sigHexRe.ReplaceAllStringFunc(line, func(h string) string {
		if strings.HasPrefix(h, "0x") || strings.ContainsAny(h, "0123456789") && strings.ContainsAny(h, "abcdef") {
			return "<hex>"
		}
		return h
	})
	line = sigNumRe.ReplaceAllString(line, "<n>")
	for i, k := range kept {
		line = strings.Replace(line, "\x01"+string(rune('a'+i))+"\x02", k, 1)
	}
	r := []rune(squashSpaces(line))
	if len(aidrosSearchTerms(sigMarkRe.ReplaceAllString(string(r), " "))) == 0 {
		return ""
	}
	return string(r[:min(len(r), aidrosFixSigChars)])
}
