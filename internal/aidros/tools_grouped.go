package aidros

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

type toolGroup struct {
	name, intro string
	members     [][2]string
	rename      map[string]map[string]string
}

var toolGroups = []toolGroup{
	{name: "file", intro: "Write files on disk (read them with bash).",
		members: [][2]string{{"write", "write"}, {"edit", "edit"}}},
	{name: "memory", intro: "Persistent memory pages of the current project.",
		members: [][2]string{{"search", "mem_search"}, {"grep", "mem_grep"}, {"read", "mem_read"}, {"add", "mem_add"}, {"edit", "mem_edit"}, {"delete", "mem_delete"}}},
	{name: "task", intro: "Your scheduled tasks: they run later on their own.",
		members: [][2]string{{"list", "task_list"}, {"create", "task_create"}, {"update", "task_update"}, {"delete", "task_delete"}}},
	{name: "recall", intro: "Blocks archived when this conversation was compacted.",
		members: [][2]string{{"read", "recall"}, {"search", "recall_search"}}},
	{name: "web", intro: "Internet access.",
		members: [][2]string{{"search", "web_search"}, {"images", "web_images"}, {"open", "web_open"}, {"read", "web_read"}, {"grep", "web_grep"}}},
	{name: "browser", intro: "Drive a real web browser on this machine.",
		members: [][2]string{{"open", "browser_open"}, {"snapshot", "browser_snapshot"}, {"find", "browser_find"}, {"click", "browser_click"}, {"click_xy", "browser_click_xy"},
			{"type", "browser_type"}, {"key", "browser_key"}, {"scroll", "browser_scroll"}, {"screenshot", "browser_screenshot"}}},
	{name: "see", intro: "Look at an image or a video file from disk.",
		members: [][2]string{{"image", "see_image"}, {"video", "see_video"}}},
	{name: "aidros", intro: "Your own memory as Aidros: profile, fiches, journal, lessons, rules, projects.",
		members: [][2]string{{"search", "aidros_search"}, {"remember", "aidros_remember"}, {"forget", "aidros_forget"}, {"note", "aidros_note"}, {"save", "aidros_save"},
			{"read", "aidros_read"}, {"lesson", "aidros_lesson"}, {"patch", "aidros_patch"}, {"rule", "aidros_rule"}, {"projects", "aidros_projects"},
			{"project_mem", "aidros_project_mem"}, {"project_file", "aidros_project_file"}},
		rename: map[string]map[string]string{"aidros_rule": {"action": "rule_action"}}},
}

var groupOf = func() map[string][2]string {
	m := map[string][2]string{}
	for _, g := range toolGroups {
		for _, mb := range g.members {
			m[mb[1]] = [2]string{g.name, mb[0]}
		}
	}
	return m
}()

var domainesAvant = map[string]string{
	"jean": "aidros",
}

var outilsModeAvant = map[string]string{
	"jean_search":       "aidros_search",
	"jean_remember":     "aidros_remember",
	"jean_forget":       "aidros_forget",
	"jean_note":         "aidros_note",
	"jean_save":         "aidros_save",
	"jean_read":         "aidros_read",
	"jean_lesson":       "aidros_lesson",
	"jean_rule":         "aidros_rule",
	"jean_merge":        "aidros_merge",
	"jean_patch":        "aidros_patch",
	"jean_projects":     "aidros_projects",
	"jean_project_mem":  "aidros_project_mem",
	"jean_project_file": "aidros_project_file",
}

func domaineLa(name string) string {
	if neuf, ok := domainesAvant[name]; ok {
		return neuf
	}
	return name
}

func expandToolCall(name string, args map[string]any) (string, map[string]any, string) {
	name = domaineLa(name)
	var g *toolGroup
	for i := range toolGroups {
		if toolGroups[i].name == name {
			g = &toolGroups[i]
		}
	}
	if g == nil {
		if neuf, ok := outilsModeAvant[name]; ok {
			return neuf, args, ""
		}
		return name, args, ""
	}
	act := strings.ToLower(strings.TrimSpace(str(args["action"])))
	if act == "" && g.name == "recall" {
		act = "read"
	}
	if act == "" && g.name == "see" {
		act = "image"
		if videoExt(str(args["file"])) {
			act = "video"
		}
	}
	legacy := ""
	names := []string{}
	for _, mb := range g.members {
		names = append(names, mb[0])
		if mb[0] == act {
			legacy = mb[1]
		}
	}
	if legacy == "" {
		return name, args, fmt.Sprintf("[erreur] %s : action %q inconnue. Actions : %s.", name, act, strings.Join(names, ", "))
	}
	out := map[string]any{}
	for k, v := range args {
		if k != "action" {
			out[k] = v
		}
	}
	for in, ext := range g.rename[legacy] {
		if v, ok := out[ext]; ok {
			delete(out, ext)
			out[in] = v
		}
	}
	return legacy, out, ""
}

func legacyToolName(name, action string) string {
	name = domaineLa(name)
	if neuf, ok := outilsModeAvant[name]; ok {
		return neuf
	}
	if _, ok := groupOf[name]; ok {
		return name
	}
	for _, g := range toolGroups {
		if g.name != name {
			continue
		}
		for _, mb := range g.members {
			if mb[0] == strings.ToLower(strings.TrimSpace(action)) {
				return mb[1]
			}
		}
		return ""
	}
	return name
}

func outilInconnu(name string) string {
	s := "[erreur] outil inconnu: " + name
	lower := strings.ToLower(strings.TrimSpace(name))
	vus := map[string]bool{}
	var membres []string
	for _, g := range toolGroups {
		for _, mb := range g.members {
			i := strings.Index(mb[1], "_")
			if i <= 0 {
				continue
			}
			if !strings.HasPrefix(lower, mb[1][:i+1]) {
				continue
			}
			for _, other := range g.members {
				if !vus[other[1]] {
					vus[other[1]] = true
					membres = append(membres, other[1])
				}
			}
			break
		}
	}
	if len(membres) == 0 {
		var domaines []string
		for _, g := range toolGroups {
			domaines = append(domaines, g.name)
		}
		return s + " — domaines d'outils annoncés : " + strings.Join(domaines, ", ")
	}
	return s + " — outils de ce domaine : " + strings.Join(membres, ", ")
}

func memeNomsRefuses(precedent, courant []string) bool {
	if len(precedent) == 0 || len(courant) == 0 {
		return false
	}
	a := normaliseNoms(precedent)
	b := normaliseNoms(courant)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func normaliseNoms(noms []string) []string {
	vus := map[string]bool{}
	out := make([]string, 0, len(noms))
	for _, n := range noms {
		k := strings.ToLower(strings.TrimSpace(n))
		if k == "" || vus[k] {
			continue
		}
		vus[k] = true
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func videoExt(f string) bool {
	switch strings.ToLower(filepath.Ext(f)) {
	case ".mp4", ".mov", ".webm", ".mkv", ".avi", ".m4v":
		return true
	}
	return false
}

func toolCallLegacy(tc ToolCall) (string, map[string]any) {
	var args map[string]any
	_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
	n, a, _ := expandToolCall(tc.Function.Name, args)
	return n, a
}
