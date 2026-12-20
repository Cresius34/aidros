package aidros

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var linkBrowserNames = []string{"chrome", "edge", "brave", "chromium"}

var (
	browserWinRel = map[string][]string{
		"chrome":   {`Google\Chrome\Application\chrome.exe`},
		"edge":     {`Microsoft\Edge\Application\msedge.exe`},
		"brave":    {`BraveSoftware\Brave-Browser\Application\brave.exe`},
		"chromium": {`Chromium\Application\chrome.exe`},
	}
	browserMacApp = map[string][]string{
		"chrome":   {"Google Chrome.app/Contents/MacOS/Google Chrome"},
		"edge":     {"Microsoft Edge.app/Contents/MacOS/Microsoft Edge"},
		"brave":    {"Brave Browser.app/Contents/MacOS/Brave Browser"},
		"chromium": {"Chromium.app/Contents/MacOS/Chromium"},
	}
	browserUnixNames = map[string][]string{
		"chrome":   {"google-chrome", "google-chrome-stable"},
		"edge":     {"microsoft-edge", "microsoft-edge-stable"},
		"brave":    {"brave-browser"},
		"chromium": {"chromium", "chromium-browser"},
	}
)

func browserCandidates(name, goos, home string, getenv func(string) string) []string {
	switch goos {
	case "windows":
		rels, ok := browserWinRel[name]
		if !ok {
			return nil
		}
		var roots []string
		for _, e := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			if v := getenv(e); v != "" {
				roots = append(roots, v)
			}
		}
		out := make([]string, 0, len(rels)*len(roots))
		for _, rel := range rels {
			for _, r := range roots {
				out = append(out, filepath.Join(r, rel))
			}
		}
		return out
	case "darwin":
		apps, ok := browserMacApp[name]
		if !ok {
			return nil
		}
		var out []string
		for _, app := range apps {
			out = append(out, "/Applications/"+app)
			if home != "" {
				out = append(out, filepath.Join(home, "Applications", app))
			}
		}
		return out
	default:
		return browserUnixNames[name]
	}
}

func firstExisting(cands []string) string {
	for _, c := range cands {
		if strings.ContainsAny(c, `/\`) {
			if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
				return c
			}
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

func resolveNamedBrowser(name string) string {
	home, _ := os.UserHomeDir()
	return firstExisting(browserCandidates(name, runtime.GOOS, home, os.Getenv))
}
