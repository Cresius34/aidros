package aidros

import (
	"strings"
)

const memIndexFile = "MEMORY.md"

const memIndexPrefix = "Project memory index"

func memIndexMessage() (Message, bool) {
	if memMode() != MemAlways {
		return Message{}, false
	}
	idx := strings.TrimSpace(MemContent(memIndexFile))
	if idx == "" {
		return Message{}, false
	}
	content := memIndexPrefix + " for project \"" + projectName(activeProjectSlug()) +
		"\" — the pages you can open with mem_read (only titles/hooks here, not their content). Auto-maintained.\n\n" + idx
	return Message{Role: "system", Content: content}, true
}

const projectContextPrefix = "Project context"

func projectContextMessage() (Message, bool) {
	slug := activeProjectSlug()
	desc := strings.TrimSpace(projectDesc(slug))
	if desc == "" {
		return Message{}, false
	}
	content := projectContextPrefix + " — you are working within the project \"" +
		projectName(slug) + "\". What this project is about (set by the user):\n\n" + desc
	return Message{Role: "system", Content: content}, true
}

func hasProjectContext(msgs []Message) bool {
	for _, m := range msgs {
		if s, ok := m.Content.(string); ok && strings.HasPrefix(s, projectContextPrefix) {
			return true
		}
	}
	return false
}

func ensureProjectContextFront(msgs []Message) []Message {
	if hasProjectContext(msgs) {
		return msgs
	}
	if m, ok := projectContextMessage(); ok {
		return append([]Message{m}, msgs...)
	}
	return msgs
}

func hasMemIndex(msgs []Message) bool {
	for _, m := range msgs {
		if s, ok := m.Content.(string); ok && strings.HasPrefix(s, memIndexPrefix) {
			return true
		}
	}
	return false
}

func ensureMemIndexFront(msgs []Message) []Message {
	if hasMemIndex(msgs) {
		return msgs
	}
	if m, ok := memIndexMessage(); ok {
		return append([]Message{m}, msgs...)
	}
	return msgs
}

func isIndexFile(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), memIndexFile)
}

func indexLineFor(name string) string {
	title := name
	if b, err := memReadPage(name); err == nil {
		if t := titleOf(string(b)); t != "" {
			title = t
		}
	}
	return "- [" + title + "](" + name + ")"
}

func indexRefFor(name string) string { return "](" + name + ")" }

func memIndexAdd(name string) {
	fn, err := memFileName(name)
	if err != nil || isIndexFile(fn) {
		return
	}
	ensureIndexSeed()
	cur, err := memReadPage(memIndexFile)
	if err != nil {
		return
	}
	content := string(cur)
	ref := indexRefFor(fn)
	for _, line := range strings.Split(content, "\n") {
		if strings.Contains(line, ref) {
			return
		}
	}
	body := strings.TrimRight(content, "\n") + "\n" + indexLineFor(fn) + "\n"
	_ = writeMemFile(memIndexFile, []byte(body))
}

func memIndexRemove(name string) {
	fn, err := memFileName(name)
	if err != nil || isIndexFile(fn) {
		return
	}
	cur, err := memReadPage(memIndexFile)
	if err != nil {
		return
	}
	ref := indexRefFor(fn)
	lines := strings.Split(string(cur), "\n")
	out := make([]string, 0, len(lines))
	changed := false
	for _, line := range lines {
		if strings.Contains(line, ref) {
			changed = true
			continue
		}
		out = append(out, line)
	}
	if !changed {
		return
	}
	body := strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n"
	_ = writeMemFile(memIndexFile, []byte(body))
}

func memIndexRename(oldName, newName string) {
	if oldName != "" {
		memIndexRemove(oldName)
	}
	memIndexAdd(newName)
}

func reconcileMemIndex() {
	pages := mdPages()
	if len(pages) == 0 {
		return
	}
	ensureIndexSeed()
	cur, err := memReadPage(memIndexFile)
	if err != nil {
		return
	}
	content := string(cur)
	var add []string
	for _, name := range pages {
		if isIndexFile(name) {
			continue
		}
		if strings.Contains(content, indexRefFor(name)) {
			continue
		}
		add = append(add, indexLineFor(name))
	}
	if len(add) == 0 {
		return
	}
	body := strings.TrimRight(content, "\n") + "\n" + strings.Join(add, "\n") + "\n"
	_ = writeMemFile(memIndexFile, []byte(body))
}

func ensureIndexSeed() {
	if _, err := memReadPage(memIndexFile); err == nil {
		return
	}
	_ = writeMemFile(memIndexFile, []byte(memorySeed(projectName(activeProjectSlug()))))
}
