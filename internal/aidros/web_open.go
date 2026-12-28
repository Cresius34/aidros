package aidros

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

const maxOpenURLLen = 4096

var openURLExternally = launchExternalBrowser

func linkBrowserPref() string {
	v := strings.ToLower(strings.TrimSpace(loadWebPrefs()["link_browser"]))
	for _, n := range linkBrowserNames {
		if v == n {
			return n
		}
	}
	return "auto"
}

func validExternalURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("lien vide")
	}
	if len(raw) > maxOpenURLLen {
		return "", fmt.Errorf("lien trop long (%d caractères)", len(raw))
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("lien illisible")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("seuls les liens http et https sont ouverts")
	}
	if u.Host == "" {
		return "", fmt.Errorf("lien sans adresse")
	}
	return raw, nil
}

func launchExternalBrowser(raw string) (string, error) {
	if runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return "", fmt.Errorf("pas d'écran sur cette machine")
	}
	if pref := linkBrowserPref(); pref != "auto" {
		bin := resolveNamedBrowser(pref)
		if bin == "" {
			return "", fmt.Errorf("navigateur %s introuvable sur cette machine", pref)
		}
		if err := startDetached(exec.Command(bin, raw)); err != nil {
			return "", err
		}
		return pref, nil
	}
	if err := openBrowser(raw); err == nil {
		return "system", nil
	}
	for _, n := range []string{"chrome", "edge"} {
		if bin := resolveNamedBrowser(n); bin != "" {
			if err := startDetached(exec.Command(bin, raw)); err == nil {
				return n, nil
			}
		}
	}
	return "", fmt.Errorf("aucun navigateur n'a pu être lancé")
}

func startDetached(c *exec.Cmd) error {
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

func handleOpenURL(w http.ResponseWriter, r *http.Request) {
	if !allowReadOrPost(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		avail := map[string]bool{}
		for _, n := range linkBrowserNames {
			avail[n] = resolveNamedBrowser(n) != ""
		}
		sendJSON(w, 200, map[string]any{"ok": true, "pref": linkBrowserPref(), "available": avail})
	case http.MethodPost:
		var req struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": "requête illisible"})
			return
		}
		clean, err := validExternalURL(req.URL)
		if err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		browser, err := openURLExternally(clean)
		if err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true, "browser": browser})
	default:
		sendJSON(w, 405, map[string]any{"ok": false, "error": "méthode inconnue"})
	}
}
