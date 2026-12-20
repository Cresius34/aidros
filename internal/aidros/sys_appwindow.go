package aidros

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func openAppWindow(url string) error {
	if parallelBuild() {
		return openBrowser(url)
	}
	if os.Getenv("AJEAN_BROWSER") == "1" {
		return openBrowser(url)
	}
	bin := findChromium()
	if bin == "" {
		return openBrowser(url)
	}
	args := []string{
		"--app=" + url,
		"--no-first-run",
		"--no-default-browser-check",
		"--window-size=1200,860",
	}
	if dir := appWindowProfileDir(); dir != "" {
		args = append(args, "--user-data-dir="+dir)
	}
	if err := exec.Command(bin, args...).Start(); err != nil {
		return openBrowser(url)
	}
	return nil
}

const envRestarted = "AJEAN_RESTARTED"

func appWindowAlive() bool {
	if runtime.GOOS != "windows" {
		return false
	}
	dir := appWindowProfileDir()
	if dir == "" {
		return false
	}
	lock := filepath.Join(dir, "lockfile")
	if _, err := os.Stat(lock); err != nil {
		return false
	}
	return os.Remove(lock) != nil
}

func appWindowProfileDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(base, "aidros", "appwindow")
	if os.MkdirAll(dir, 0o700) != nil {
		return ""
	}
	return dir
}

func appWindowBrowserOrder(goos string) []string {
	switch goos {
	case "windows":
		return []string{"edge", "chrome", "brave", "chromium"}
	case "darwin":
		return []string{"chrome", "edge", "brave", "chromium"}
	default:
		return []string{"chrome", "chromium", "edge", "brave"}
	}
}

func findChromium() string {
	home, _ := os.UserHomeDir()
	var cands []string
	for _, n := range appWindowBrowserOrder(runtime.GOOS) {
		cands = append(cands, browserCandidates(n, runtime.GOOS, home, os.Getenv)...)
	}
	return firstExisting(cands)
}
