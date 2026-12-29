package aidros

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type lcJob struct {
	Action    string
	Phase     string
	Running   bool
	Err       string
	StartedAt int64
	EndedAt   int64
	lines     []string
	base      int
}

var (
	lcMu  sync.Mutex
	lcCur *lcJob
)

const lcMaxLines = 4000

func lcAppend(line string) {
	lcMu.Lock()
	defer lcMu.Unlock()
	if lcCur == nil {
		return
	}
	lcCur.lines = append(lcCur.lines, line)
	if len(lcCur.lines) > lcMaxLines {
		drop := len(lcCur.lines) - lcMaxLines
		lcCur.lines = append([]string(nil), lcCur.lines[drop:]...)
		lcCur.base += drop
	}
	lcSaveLine(line)
	lcSave(false)
}

func lcPhase(phase string) {
	lcMu.Lock()
	if lcCur != nil {
		lcCur.Phase = phase
		lcCur.lines = append(lcCur.lines, "▶ "+phase)
		lcSaveLine("▶ " + phase)
		lcSave(true)
	}
	lcMu.Unlock()
}

func startLcJob(action string, run func()) error {
	lcMu.Lock()
	defer lcMu.Unlock()
	if lcCur != nil && lcCur.Running {
		return fmt.Errorf("une installation du moteur est déjà en cours")
	}
	job := &lcJob{Action: action, Running: true, Phase: "démarrage…", StartedAt: time.Now().Unix()}
	lcCur = job
	lcResetLog()
	lcSave(true)
	go func() {
		defer func() {
			lcMu.Lock()
			job.Running = false
			job.EndedAt = time.Now().Unix()
			lcSave(true)
			lcMu.Unlock()
		}()
		run()
	}()
	return nil
}

func lcFail(err error) {
	lcMu.Lock()
	if lcCur != nil {
		lcCur.Err = err.Error()
		lcCur.Phase = "échec"
		lcCur.lines = append(lcCur.lines, "✗ "+err.Error())
		lcSaveLine("✗ " + err.Error())
		lcSave(true)
	}
	lcMu.Unlock()
}

func lcDone(msg string) {
	lcMu.Lock()
	if lcCur != nil {
		lcCur.Phase = msg
		lcCur.lines = append(lcCur.lines, "✓ "+msg)
		lcSaveLine("✓ " + msg)
		lcSave(true)
	}
	lcMu.Unlock()
}

func lcJobSnapshot(from int, withLines bool) map[string]any {
	lcMu.Lock()
	defer lcMu.Unlock()
	if lcCur == nil {
		return map[string]any{"exists": false}
	}
	j := lcCur
	out := map[string]any{
		"exists":     true,
		"action":     j.Action,
		"running":    j.Running,
		"phase":      j.Phase,
		"error":      j.Err,
		"started_at": j.StartedAt,
		"ended_at":   j.EndedAt,
	}
	if withLines {
		start := from - j.base
		if start < 0 {
			start = 0
		}
		if start > len(j.lines) {
			start = len(j.lines)
		}
		out["lines"] = append([]string(nil), j.lines[start:]...)
		out["next"] = j.base + len(j.lines)
	}
	return out
}

var engineAutoInstallOff = false

func engineAutoInstall() {
	if engineAutoInstallOff || engineDevBin() != "" || engineInstalled() != nil {
		return
	}
	_ = startLcJob("engine", func() { lcRunEngine(false) })
}

func lcRunEngine(force bool) {
	wasUp := force && engineInstalled() != nil && serviceIsActive()
	if wasUp {
		lcPhase("arrêt du moteur le temps de la réinstallation…")
		_ = serviceAction("stop")
	}
	info, err := engineInstall(force, lcAppend, lcPhase)
	if wasUp {
		lcPhase("redémarrage du moteur…")
		if serr := serviceAction("start"); serr != nil && err == nil {
			err = fmt.Errorf("moteur réinstallé, mais le service n'a pas redémarré : %w", serr)
		}
	}
	if err != nil {
		lcFail(err)
		return
	}
	devCacheReset()
	if !force && engineRunningIsStale(info) {
		lcPhase("relance du modèle sur le nouveau moteur…")
		if err := serviceAction("restart"); err != nil {
			lcAppend("le modèle n'a pas pu être relancé (" + err.Error() + ") : redémarre le moteur à la main")
		}
	}
	lcDone("llama.cpp " + info.Tag + " prêt (" + info.Label + ")")
}

func engineRunningIsStale(info *engineInfo) bool {
	cfg := ReadConfig()
	if isExternalConfig(cfg) || removedEngine(cfg) != "" || !serviceIsActive() {
		return false
	}
	return engineCmdlineIsStale(string(getBytes(bkState, engineCmdlineKey)), info.dir)
}

func engineCmdlineIsStale(cmdline, engineDir string) bool {
	if strings.TrimSpace(cmdline) == "" {
		return false
	}
	norm := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, `\`, "/")) }
	return !strings.Contains(norm(cmdline), norm(engineDir))
}

func handleEngine(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{
		"version":      enginePin(),
		"installed":    false,
		"forced":       engineForcedVariant(),
		"legacy":       engineLegacyDirs(),
		"job":          lcJobSnapshot(0, false),
		"bin":          engineBin(),
		"backends_dir": backendsDir(),
		"prebuilt":     enginePrebuiltChoices(),
		"compiled":     engineCompiledChoice(),
	}
	if e := engineInstalled(); e != nil {
		out["installed"] = true
		out["variant"] = e.Variant
		out["label"] = e.Label
		out["installed_at"] = e.InstalledAt
	}
	if p := engineDevBin(); p != "" {
		out["dev_bin"] = p
	}
	out["variants"] = engineVariantChoices()
	out["variants_detail"] = engineVariantsDetailed()
	poses := moteursStrataPoses()
	if poses == nil {
		poses = []moteurStrataPose{}
	}
	out["moteurs"] = poses
	if f := lireFeedStrataEnCache(); f != nil {
		plateforme := plateformeStrata(runtime.GOOS, runtime.GOARCH)
		_, control, _ := controlDuFeedStrata(f, plateforme)
		out["catalogue"] = map[string]any{
			"moteurs": derniersDuCatalogue(f, plateforme, "hip", archDuMoteurHIP()),
			"control": control,
		}
	}
	sendJSON(w, 200, out)
}

func handleBackends(w http.ResponseWriter, r *http.Request) {
	list := engineDetectedList()
	if list == nil {
		list = []engineDetected{}
	}
	sendJSON(w, 200, list)
}

func enginePrebuiltChoices() map[string]any {
	return map[string]any{
		"bin": engineBin(),
		"dir": engineRoot(),
		"tag": enginePin(),
	}
}

func engineCompiledChoice() map[string]any {
	return map[string]any{
		"bin": llamaServerBin(defaultRepoDir()),
		"dir": defaultRepoDir(),
	}
}

func engineVariantsDetailed() []map[string]any {
	out := []map[string]any{}
	for _, v := range engineVariantsCached() {
		out = append(out, map[string]any{"id": v.ID, "label": v.Label})
	}
	return out
}

func engineVariantChoices() []string {
	out := []string{}
	for _, v := range engineVariantsCached() {
		out = append(out, v.ID)
	}
	return out
}

var (
	engineVariantsMu    sync.Mutex
	engineVariants      []engineVariant
	engineVariantsAt    time.Time
	engineVariantsKnown bool
)

func engineVariantsCached() []engineVariant {
	engineVariantsMu.Lock()
	defer engineVariantsMu.Unlock()
	if engineVariantsKnown && time.Since(engineVariantsAt) < 10*time.Minute {
		return engineVariants
	}
	out := []engineVariant{}
	if m, err := engineAssets(); err == nil {
		if cands, err := engineCandidates(m.Assets, engineMachine(), ""); err == nil {
			seen := map[string]bool{}
			for _, c := range cands {
				if !seen[c.ID] {
					seen[c.ID] = true
					out = append(out, c)
				}
			}
		}
	}
	engineVariants, engineVariantsAt, engineVariantsKnown = out, time.Now(), true
	return out
}

func handleEngineRepair(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req *struct {
		Variant *string `json:"variant"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	if err := dec.Decode(&req); err != nil || req == nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "corps JSON invalide"})
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "corps JSON invalide"})
		return
	}
	if req.Variant != nil {
		if err := setEngineForcedVariant(*req.Variant); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}
	if err := startLcJob("repair", func() { lcRunEngine(true) }); err != nil {
		sendJSON(w, 409, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleEngineJob(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	sendJSON(w, 200, lcJobSnapshot(from, true))
}

func handleEngineJobDismiss(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	if lcDismiss() {
		sendJSON(w, 200, map[string]any{"ok": true})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": false, "error": "opération en cours — impossible de masquer"})
}

func handleEngineJobCancel(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	lcMu.Lock()
	running := lcCur != nil && lcCur.Running
	lcMu.Unlock()
	if !running {
		sendJSON(w, 200, map[string]any{"ok": false, "error": "aucune installation en cours"})
		return
	}
	if engineCancelInstall() {
		lcPhase("arrêt demandé…")
		sendJSON(w, 200, map[string]any{"ok": true})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": false, "error": "étape non interruptible pour l'instant — réessaie dans un instant"})
}

var (
	uiBuildOnce sync.Once
	uiBuildVal  string
)

func uiBuildID() string {
	uiBuildOnce.Do(func() {
		b, _ := uiFS.ReadFile("ui/index.html")
		sum := sha256.Sum256(b)
		uiBuildVal = hex.EncodeToString(sum[:6])
	})
	return uiBuildVal
}
