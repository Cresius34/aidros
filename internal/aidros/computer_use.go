package aidros

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

func computerUseEnabled() bool { return getBool(bkState, "computer") }

func setComputerUseEnabled(on bool) error { return putBool(bkState, "computer", on) }

const cuMaxOutput = 8000

func capCUOutput(s string) string {
	if r := []rune(s); len(r) > cuMaxOutput {
		s = string(r[:cuMaxOutput]) + "\n…[tronqué]"
	}
	return cuGuard(s)
}

func cuOpenTool() Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name:        "browser_open",
		Description: "Open a URL in the controlled browser and return the page's interactive elements, each numbered [n]. Start here. Pass 'back' or 'forward' instead of a URL to move through history.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{"url": map[string]any{"type": "string", "description": "URL to open, or 'back' / 'forward'"}},
			"required":   []string{"url"},
		},
	}}
}

func cuSnapshotTool() Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name:        "browser_snapshot",
		Description: "Re-read the current page's interactive elements (numbered). Use it after the page changes to get fresh [n] refs.",
		Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
	}}
}

func cuClickTool() Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name:        "browser_click",
		Description: "Click the element with the given number from the latest snapshot. Returns the page state afterwards.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{"ref": map[string]any{"type": "integer", "description": "Element number [n]"}},
			"required":   []string{"ref"},
		},
	}}
}

func cuTypeTool() Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name:        "browser_type",
		Description: "Type text into a field, replacing its content. Always give ref (the field's number), no click needed first. For a dropdown (combobox), give the option's text: it is picked directly.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"text": map[string]any{"type": "string", "description": "Text to type"},
				"ref":  map[string]any{"type": "integer", "description": "Optional: field number [n] to focus first"},
			},
			"required": []string{"text"},
		},
	}}
}

func cuKeyTool() Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name:        "browser_key",
		Description: "Press a special key: enter, tab, backspace, escape, delete, up, down, left, right, home, end, pageup, pagedown.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{"key": map[string]any{"type": "string", "description": "Key name"}},
			"required":   []string{"key"},
		},
	}}
}

func cuFindTool() Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name:        "browser_find",
		Description: "Find, anywhere on the page, the elements whose label contains the text AND the plain text passages that contain it (a delivery date, a price, an error message), then scroll the first into view: the way to reach an off-screen button or to read a piece of information.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{"text": map[string]any{"type": "string", "description": "Text to look for"}},
			"required":   []string{"text"},
		},
	}}
}

func cuScrollTool() Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name:        "browser_scroll",
		Description: "Scroll the page (up, down, left, right), then return the now-visible interactive elements.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{"direction": map[string]any{"type": "string", "description": "up, down, left or right"}},
			"required":   []string{"direction"},
		},
	}}
}

func cuClickXYTool() Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name:        "browser_click_xy",
		Description: fmt.Sprintf("Click at pixel coordinates (x from the left, y from the top) read off the latest browser_screenshot — %dx%d pixels, 1:1 with the page, with a coordinate grid drawn every 100px to read x/y precisely. Use it ONLY for something the numbered elements can't reach: a cookie/consent banner inside a cross-origin iframe, a canvas, a map. Otherwise always prefer browser_click(ref).", cuViewW, cuViewH),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"x": map[string]any{"type": "number", "description": "pixels from the left edge"},
				"y": map[string]any{"type": "number", "description": "pixels from the top edge"},
			},
			"required": []string{"x", "y"},
		},
	}}
}

func cuScreenshotTool() Tool {
	return Tool{Type: "function", Function: ToolFunction{
		Name:        "browser_screenshot",
		Description: "Capture the current page as an image. It is shown to the user immediately AND saved to your working folder; the result gives the filename to link with Markdown if they want the file. Use it to see a visual layout the numbered elements don't convey, or when the user asks for a screenshot — never hunt the disk for it.",
		Parameters: map[string]any{"type": "object", "properties": map[string]any{
			"x": map[string]any{"type": "number", "description": "Zoom: left of the region, in page pixels read on the grid"},
			"y": map[string]any{"type": "number", "description": "Zoom: top of the region"},
			"w": map[string]any{"type": "number", "description": "Zoom: width of the region (re-rendered larger, real detail)"},
			"h": map[string]any{"type": "number", "description": "Zoom: height of the region"},
		}},
	}}
}

func computerUseTools() []Tool {
	tools := []Tool{cuOpenTool(), cuSnapshotTool(), cuFindTool(), cuClickTool(), cuTypeTool(), cuKeyTool(), cuScrollTool()}
	if visionEnabled() {
		tools = append(tools, cuScreenshotTool(), cuClickXYTool())
	}
	return tools
}

func cuPromptLine() string {
	line := "\nBrowser (on this machine): browser_open a URL, then act on its numbered elements; after each change, use the fresh numbers. For an element out of view use browser_find, never guessed URLs; on an error page, go 'back' or try another link."
	if visionEnabled() {
		line += " When the numbers aren't enough (canvas, a button missing from the list), browser_screenshot then browser_click_xy at its position."
	}
	line += "\n"
	return line
}

func toolCUOpen(args map[string]any) string {
	url, _ := args["url"].(string)
	if strings.TrimSpace(url) == "" {
		return "[erreur] url manquante"
	}
	s, err := cdpGet()
	if err != nil {
		return "[erreur] " + err.Error()
	}
	if err := s.navigate(url); err != nil {
		return "[erreur] navigation : " + err.Error()
	}
	snap, err := s.snapshotDedup()
	if err != nil {
		return "[erreur] " + err.Error()
	}
	return snap
}

func toolCUSnapshot() string {
	s, err := cdpGet()
	if err != nil {
		return "[erreur] " + err.Error()
	}
	snap, err := s.snapshotDedup()
	if err != nil {
		return "[erreur] " + err.Error()
	}
	return snap
}

func toolCUFind(args map[string]any) string {
	text, _ := args["text"].(string)
	if strings.TrimSpace(text) == "" {
		return "[erreur] texte de recherche manquant"
	}
	s, err := cdpGet()
	if err != nil {
		return "[erreur] " + err.Error()
	}
	res, err := s.find(text)
	if err != nil {
		return "[erreur] " + err.Error()
	}
	return res
}

func toolCUClick(args map[string]any) string {
	ref, ok := intArg(args, "ref")
	if !ok {
		return "[erreur] ref manquant (numéro de l'élément)"
	}
	s, err := cdpGet()
	if err != nil {
		return "[erreur] " + err.Error()
	}
	note, err := s.clickRef(ref)
	if err == errCUDisabled {
		return cuRepeat(s, fmt.Sprintf("click %d", ref), "[refusé] ["+strconv.Itoa(ref)+"] "+err.Error())
	}
	if err != nil {
		return "[erreur] " + err.Error() + s.refMissingHint()
	}
	snap, _ := s.snapshotDedup()
	return cuRepeat(s, fmt.Sprintf("click %d", ref), fmt.Sprintf("[ok] cliqué [%d]%s\n\n%s", ref, note, snap))
}

func toolCUType(args map[string]any) string {
	text, _ := args["text"].(string)
	s, err := cdpGet()
	if err != nil {
		return "[erreur] " + err.Error()
	}
	if ref, ok := intArg(args, "ref"); ok {
		if err := s.typeInto(ref, text); err != nil {
			return "[erreur] " + err.Error() + s.refMissingHint()
		}
	} else if err := s.typeText(text); err != nil {
		return "[erreur] " + err.Error()
	}
	snap, _ := s.snapshotDedup()
	return fmt.Sprintf("[ok] saisi « %s »\n\n%s", text, snap)
}

func toolCUKey(args map[string]any) string {
	key, _ := args["key"].(string)
	s, err := cdpGet()
	if err != nil {
		return "[erreur] " + err.Error()
	}
	if err := s.pressKey(key); err != nil {
		return "[erreur] " + err.Error()
	}
	snap, _ := s.snapshotDedup()
	return fmt.Sprintf("[ok] touche %s\n\n%s", key, snap)
}

func toolCUClickXY(args map[string]any) string {
	x, okx := floatArg(args, "x")
	y, oky := floatArg(args, "y")
	if !okx || !oky {
		return "[erreur] coordonnées x et y requises (en pixels du screenshot)"
	}
	s, err := cdpGet()
	if err != nil {
		return "[erreur] " + err.Error()
	}
	if err := s.clickXY(x, y); err != nil {
		return "[erreur] " + err.Error()
	}
	snap, _ := s.snapshotDedup()
	return cuRepeat(s, fmt.Sprintf("xy %.0f %.0f", x, y), fmt.Sprintf("[ok] clic en (%.0f, %.0f)\n\n%s", x, y, snap))
}

func toolCUScroll(args map[string]any) string {
	dir, _ := args["direction"].(string)
	s, err := cdpGet()
	if err != nil {
		return "[erreur] " + err.Error()
	}
	if err := s.scroll(dir); err != nil {
		return "[erreur] " + err.Error()
	}
	snap, _ := s.snapshotDedup()
	return snap
}

func toolCUScreenshot(ctx context.Context, args map[string]any) (string, map[string]any) {
	if !visionEnabled() {
		return "[erreur] la vision n'est pas active sur ce modèle — impossible de capturer l'écran", nil
	}
	s, err := cdpGet()
	if err != nil {
		return "[erreur] " + err.Error(), nil
	}
	zx, _ := floatArg(args, "x")
	zy, _ := floatArg(args, "y")
	zw, _ := floatArg(args, "w")
	zh, _ := floatArg(args, "h")
	zoom := zw > 0 && zh > 0
	png, err := s.screenshotClip(zx, zy, zw, zh)
	if err != nil {
		return "[erreur] " + err.Error(), nil
	}
	if zoom {
		saved := ""
		name := "zoom-" + time.Now().Format("20060102-150405") + ".png"
		if ws := spaceWorkspace(ctx); ws != "" {
			_ = os.MkdirAll(ws, 0o755)
			if os.WriteFile(filepath.Join(ws, name), png, 0o644) == nil {
				saved = name
			}
		}
		b, mime := prepareImageForModel(png, "image/png")
		msg := fmt.Sprintf("[ok] zoom sur la zone x=%.0f y=%.0f %.0fx%.0f (tu la vois ci-dessous, en plus grand). Les coordonnées pour cliquer restent celles de la capture entière.", zx, zy, zw, zh)
		if saved != "" {
			msg += " Enregistré sous « " + saved + " » : ![zoom](" + saved + ") pour le montrer."
		}
		return msg, imageURLPart(b, mime)
	}
	saved := ""
	name := "capture-" + time.Now().Format("20060102-150405") + ".png"
	if ws := spaceWorkspace(ctx); ws != "" {
		_ = os.MkdirAll(ws, 0o755)
		if err := os.WriteFile(filepath.Join(ws, name), png, 0o644); err == nil {
			saved = name
		}
	}
	b, mime := prepareImageForModel(overlayGrid(png), "image/png")
	msg := fmt.Sprintf("[ok] capture prise (tu la vois ci-dessous, %dx%d px, 1:1 avec la page). Une GRILLE de repères y est surimprimée (lignes + chiffres tous les 100 px) POUR TOI seulement, afin de viser précisément — le fichier enregistré, lui, est PROPRE (sans grille), donc l'aperçu ![capture] montré à l'utilisateur est net. Si un élément visible n'est PAS dans la liste numérotée (bandeau cookies en iframe, canvas), clique-le du premier coup avec browser_click_xy(x,y), coordonnées lues sur la grille.", cuViewW, cuViewH)
	if saved != "" {
		msg += " Enregistrée sous « " + saved + " ». Pour l'AFFICHER à l'utilisateur dans le chat, insère-la en IMAGE Markdown : ![capture](" + saved + "). Un simple lien [capture](" + saved + ") ne donne qu'un bouton de téléchargement, sans aperçu. Ne cherche pas de fichier sur le disque, c'est celui-ci."
	}
	return msg, imageURLPart(b, mime)
}

func intArg(args map[string]any, key string) (int, bool) {
	switch v := args[key].(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	}
	return 0, false
}

func floatArg(args map[string]any, key string) (float64, bool) {
	switch v := args[key].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	}
	return 0, false
}

func cmdComputer(args []string) error {
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "on":
		if err := setComputerUseEnabled(true); err != nil {
			return err
		}
		msg := " contrôle du navigateur activé — l'IA pilote un navigateur (browser_open/browser_click/browser_type/…) si le mode agent est actif"
		if chromePath() == "" {
			msg += "\n" + red("[!]") + " aucun Chrome/Chromium/Edge détecté — installe-le ou définis AJEAN_CHROME=<chemin>"
		}
		fmt.Println(green("[ok]") + msg)
	case "off":
		if err := setComputerUseEnabled(false); err != nil {
			return err
		}
		cdpShutdown()
		fmt.Println(green("[ok]") + " contrôle du navigateur désactivé")
	case "", "status":
		state := dim("off")
		if computerUseEnabled() {
			state = green("on")
		}
		fmt.Printf("%s  état: %s\n", cyan("Contrôle du navigateur"), state)
		bin := chromePath()
		if bin == "" {
			fmt.Printf("  navigateur : %s — installe Chrome/Chromium/Edge ou AJEAN_CHROME=<chemin>\n", red("introuvable"))
		} else {
			fmt.Printf("  navigateur : %s\n", bold(bin))
		}
		fmt.Printf("  outils     : browser_open, browser_snapshot, browser_find, browser_click, browser_type, browser_key, browser_scroll")
		if visionEnabled() {
			fmt.Printf(", browser_screenshot, browser_click_xy")
		}
		fmt.Println()
	default:
		return fmt.Errorf("usage: aidros computer [on|off|status]")
	}
	return nil
}

func cuRepeat(s *cdpSession, key, out string) string {
	noEffect := strings.Contains(out, "page inchangée") || strings.HasPrefix(out, "[refusé]")
	if !noEffect {
		s.repeatKey, s.repeatN = "", 0
		return out
	}
	if key == s.repeatKey {
		s.repeatN++
	} else {
		s.repeatKey, s.repeatN = key, 1
	}
	if s.repeatN >= 2 {
		out += fmt.Sprintf("\n\n⚠ Même action sans effet %d fois de suite : tu tournes en rond. Change d'approche (une option obligatoire non cochée ? browser_find sur les choix ; un autre bouton ; ou dis à l'utilisateur ce qui bloque).", s.repeatN)
	}
	return out
}

var cuErrorTitle = regexp.MustCompile(`(?i)^# .*(not found|page introuvable|introuvable|404|403|access denied|accès refusé|forbidden|robot|captcha|are you human|unusual traffic|blocked|bloqué)`)

const cuActionBudget = 25

var cuBudget struct {
	sync.Mutex
	n    int
	last time.Time
}

func cuGuard(out string) string {
	cuBudget.Lock()
	if time.Since(cuBudget.last) > 3*time.Minute {
		cuBudget.n = 0
	}
	cuBudget.n++
	cuBudget.last = time.Now()
	n := cuBudget.n
	cuBudget.Unlock()
	for _, l := range strings.SplitN(out, "\n", 6) {
		if cuErrorTitle.MatchString(strings.TrimSpace(l)) {
			out += "\n\n⚠ Le site a répondu par une page d'erreur ou de blocage. Après une action normale, cela veut souvent dire qu'il refuse les navigateurs automatiques. Ne refais pas le même parcours : une seule autre piste simple au plus, sinon réponds à l'utilisateur avec ce que tu as vu et ce qui bloque."
			break
		}
	}
	if n >= cuActionBudget {
		out += fmt.Sprintf("\n\n⏱ %d actions dans le navigateur pour cette tâche. Si tu n'approches pas clairement du but, arrête et réponds avec ce que tu sais (ce que tu as vérifié, ce qui bloque).", n)
	}
	return out
}
