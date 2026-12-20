package aidros

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type engineDetected struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Variant string `json:"variant,omitempty"`
	Tag     string `json:"tag,omitempty"`
	Label   string `json:"label,omitempty"`
	Current bool   `json:"current"`
}

func engineDetectedList() []engineDetected {
	root := backendsDir()
	entries, err := os.ReadDir(root)
	if err != nil {
		return []engineDetected{}
	}
	cur := engineBin()
	engineDirName := filepath.Base(engineRoot())
	var out []engineDetected
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if e.Name() == engineDirName {
			sub, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, s := range sub {
				if !s.IsDir() || strings.HasPrefix(s.Name(), ".") {
					continue
				}
				if d := engineDetectedAt(filepath.Join(dir, s.Name()), s.Name(), cur); d != nil {
					out = append(out, *d)
				}
			}
			continue
		}
		if d := engineDetectedAt(dir, e.Name(), cur); d != nil {
			out = append(out, *d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Current != out[j].Current {
			return out[i].Current
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func engineDetectedAt(dir, name, cur string) *engineDetected {
	for _, rel := range engineBinaryRels() {
		p := filepath.Join(dir, rel)
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			continue
		}
		d := &engineDetected{Path: p, Name: name, Current: sameBinPathCI(p, cur)}
		if info := readEngineInfo(dir); info != nil {
			d.Tag = info.Tag
			d.Variant = info.Variant
			d.Label = info.Label
		}
		return d
	}
	return nil
}

func engineBinaryRels() []string {
	exe := "llama-server"
	if os.PathSeparator == '\\' {
		exe = "llama-server.exe"
	}
	return []string{exe, filepath.Join("bin", exe)}
}

func sameBinPathCI(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
