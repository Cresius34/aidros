//go:build darwin

package aidros

import (
	"os"
	"path/filepath"
	"strings"
)

func setupConsole() bool {
	exe, err := os.Executable()
	if err != nil {
		return true
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	if strings.HasSuffix(filepath.Dir(exe), "/Contents/MacOS") {
		fixFinderPath()
		return false
	}
	return true
}

func appWarning() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if !strings.Contains(exe, "/AppTranslocation/") {
		return ""
	}
	return "Aidros tourne depuis une copie temporaire en lecture seule (App Translocation de macOS). " +
		"Fermez l'app, déplacez Aidros.app dans le dossier Applications, puis rouvrez-la — " +
		"sinon chaque lancement crée une instance séparée et les mises à jour du moteur échouent."
}

func fixFinderPath() {
	extra := []string{
		"/opt/homebrew/bin", "/opt/homebrew/sbin",
		"/usr/local/bin", "/usr/local/sbin",
		"/opt/local/bin",
	}
	path := os.Getenv("PATH")
	have := map[string]bool{}
	for _, p := range strings.Split(path, ":") {
		have[p] = true
	}
	var add []string
	for _, p := range extra {
		if !have[p] {
			if fi, err := os.Stat(p); err == nil && fi.IsDir() {
				add = append(add, p)
			}
		}
	}
	if len(add) > 0 {
		_ = os.Setenv("PATH", strings.Join(add, ":")+":"+path)
	}
}
