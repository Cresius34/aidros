package aidros

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var procBoot = time.Now().UnixMilli()

func assembleAvis(avis ...string) string {
	var gardes []string
	for _, a := range avis {
		if a = strings.TrimSpace(a); a != "" {
			gardes = append(gardes, a)
		}
	}
	return strings.Join(gardes, " · ")
}

func handlePing(w http.ResponseWriter, r *http.Request) {
	sendJSON(w, 200, map[string]any{"ok": true, "service": "aidros", "version": displayVersion()})
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	active := serviceIsActive()
	localActive := active
	state := "inactive"
	if active {
		state = "active"
	}
	health := false
	if active {
		health = healthCheck()
		go LLMPrewarm(health)
	}
	external := externalActive()
	cloudErr := ""
	if external {
		active = true
		state = "active"
		health = true

		if cfg := ReadConfig(); externalServiceOf(cfg) != "" {
			health, cloudErr = externalServiceReady(cfg)
		}
	}
	ctx := ctxWindow()
	loadErr := cloudErr
	if !health && !external {
		loadErr = modelLoadError()
	}
	engineWarn := ""
	moteurServi := ""
	moteurEnFonction := ""
	cheminMoteurEnFonction := ""
	if id := activePresetID(); id != "" {
		if content, err := ReadPreset(id); err == nil {
			if cfg := parseEnv(content); isStrataMoe(cfg) {
				mv, ok, avis := strataMillésimePreset(cfg)
				moteurServi = mv
				if !ok && avis != "" {
					engineWarn = fmt.Sprintf("preset MoE « %s » : %s", activePresetName(), avis)
				}
				if localActive {
					version, chemin, avisActuel := versionMoteurEnFonction(portDuPresetMoteur(cfg))
					if avisActuel != "" {
						engineWarn = assembleAvis(engineWarn, fmt.Sprintf("preset MoE « %s » : %s", activePresetName(), avisActuel))
					} else if version != "" {
						moteurEnFonction = version
						cheminMoteurEnFonction = chemin
						if mv != "" && mv != version {
							engineWarn = assembleAvis(engineWarn, fmt.Sprintf("preset MoE « %s » : le moteur en fonctionnement est %s (%s), le moteur posé est %s", activePresetName(), version, chemin, mv))
						} else if mv == "" {
							engineWarn = assembleAvis(engineWarn, fmt.Sprintf("preset MoE « %s » : le moteur en fonctionnement est %s (%s), mais le millésime posé est illisible", activePresetName(), version, chemin))
						}
					}
				}
			}
		}
	}
	warn := assembleAvis(appWarning(), engineWarn, avisControlStrata(moteurServi), rocmWindowsAProposer())
	sendJSON(w, 200, map[string]any{
		"state":                     state,
		"active":                    active,
		"health":                    health,
		"port":                      LLMPort(),
		"ctx":                       ctx,
		"version":                   displayVersion(),
		"warn":                      warn,
		"load_error":                loadErr,
		"boot":                      procBoot,
		"preset":                    activePresetID(),
		"external":                  external,
		"service":                   serviceCmdOf(ReadConfig()) != "",
		"ui":                        uiBuildID(),
		"migrate_load_flags":        loadFlagsNeedMigration(),
		"moteur_en_fonction":        moteurEnFonction,
		"moteur_en_fonction_chemin": cheminMoteurEnFonction,
	})
}

func modelLoadError() string {
	log := serviceLogTail(200)
	if log == "" {
		return ""
	}
	lines := strings.Split(log, "\n")
	start := 0
	for i, l := range lines {
		if strings.Contains(l, "loading model") || strings.Contains(l, "load_model") {
			start = i
		}
	}
	loaded, reason := false, ""
	for _, l := range lines[start:] {
		low := strings.ToLower(l)
		switch {
		case strings.Contains(low, "model loaded"), strings.Contains(low, "server is listening"):
			loaded = true
		case strings.Contains(l, "invalid argument: --mlock"),
			strings.Contains(l, "invalid argument: --no-mmap"),
			strings.Contains(l, "invalid argument: --mmap"):
			reason = "loadmode-flags"
		case strings.Contains(l, "has offset") && strings.Contains(l, "expected"):
			reason = "format de quantification non reconnu par ce moteur"
		case strings.Contains(low, "unknown model architecture"),
			strings.Contains(low, "unknown ftype"),
			strings.Contains(low, "unknown type"),
			strings.Contains(low, "unsupported"):
			if reason == "" {
				reason = "type/architecture de modèle inconnu de ce moteur"
			}
		case strings.Contains(low, "error loading model"),
			strings.Contains(low, "failed to load model"),
			strings.Contains(low, "failed to read tensor data"):
			if reason == "" {
				reason = "échec du chargement du modèle"
			}
		}
	}
	if loaded {
		return ""
	}
	detail := engineErrorFromLog(strings.Join(lines[start:], "\n"))
	if reason == "" {
		if detail == "" {
			return ""
		}
		return "Le moteur s'est arrêté : " + detail
	}
	switch reason {
	case "loadmode-flags":
		return "La nouvelle version de llama.cpp a remplacé --mlock / --no-mmap par --load-mode. " +
			"D'anciens flags ont été détectés dans ta configuration — c'est pourquoi le moteur ne démarre pas. " +
			"Clique sur « Mettre à jour les flags » pour corriger."
	case "format de quantification non reconnu par ce moteur",
		"type/architecture de modèle inconnu de ce moteur":
		return "Modèle incompatible avec le moteur llama.cpp " + enginePin() + " livré avec Aidros : " + reason +
			". Un modèle qui exige un fork de llama.cpp n'est pas pris en charge."
	default:
		if detail != "" {
			return "Le modèle n'a pas pu être chargé : " + detail
		}
		return "Le modèle n'a pas pu être chargé (" + reason +
			"). Ouvre le journal du moteur pour le détail."
	}
}

func handleServiceLog(w http.ResponseWriter, r *http.Request) {
	n := 80
	if v := r.URL.Query().Get("n"); v != "" {
		if k, err := strconv.Atoi(v); err == nil && k > 0 && k <= 500 {
			n = k
		}
	}
	log := serviceLogTail(n)
	sendJSON(w, 200, map[string]any{"log": log, "error": engineErrorFromLog(log)})
}

func vramGPUs() []map[string]any {
	vramMu.Lock()
	defer vramMu.Unlock()
	if vramCache != nil && time.Since(vramAt) < 2500*time.Millisecond {
		return vramCache
	}
	vramCache = sampleVramGPUs()
	vramAt = time.Now()
	return vramCache
}

var (
	vramMu    sync.Mutex
	vramCache []map[string]any
	vramAt    time.Time
)

func sampleVramGPUs() []map[string]any {
	if gpuTelemetryOff() {
		return []map[string]any{}
	}
	if apple := appleGPUs(); len(apple) > 0 {
		return apple
	}
	out, err := hideCmd(exec.Command("nvidia-smi",
		"--query-gpu=name,memory.used,memory.total,utilization.gpu,temperature.gpu,driver_version",
		"--format=csv,noheader,nounits")).Output()
	gpus := []map[string]any{}
	if err == nil {
		gpus = append(gpus, cartesDeNvidiaSmi(out)...)
	}
	if len(gpus) == 0 {
		if amd := amdVramGPUs(); len(amd) > 0 {
			gpus = amd
		}
	}
	if len(gpus) == 0 {
		if amd := rocmVramGPUs(); len(amd) > 0 {
			gpus = amd
		}
	}
	if len(gpus) == 0 {
		if vk := vulkanVramGPUs(); len(vk) > 0 {
			gpus = vk
		}
	}
	return gpus
}

func cartesDeNvidiaSmi(out []byte) []map[string]any {
	gpus := []map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.Split(line, ",")
		if len(parts) < 5 {
			continue
		}
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		used, _ := strconv.Atoi(parts[1])
		total, _ := strconv.Atoi(parts[2])
		util, _ := strconv.Atoi(parts[3])
		temp, _ := strconv.Atoi(parts[4])
		carte := map[string]any{
			"name": parts[0], "used": used, "total": total, "util": util, "temp": temp,
			"provider": fournisseurCarteNvidia,
		}
		if len(parts) > 5 {
			if pilote := texteDuReleve(parts[5]); pilote != "" {
				carte["driver"] = pilote
			}
		}
		gpus = append(gpus, carte)
	}
	return gpus
}

func handleVram(w http.ResponseWriter, r *http.Request) {
	sendJSON(w, 200, vramGPUs())
}

func handleTelemetry(w http.ResponseWriter, r *http.Request) {
	used, total := ramUsageMB()
	gpus := vramGPUs()
	sendJSON(w, 200, map[string]any{
		"vram": gpus,
		"ram":  map[string]any{"used": used, "total": total},
	})
}

func handleRam(w http.ResponseWriter, r *http.Request) {
	used, total := ramUsageMB()
	sendJSON(w, 200, map[string]any{"used": used, "total": total})
}

func handleConfigEnv(w http.ResponseWriter, r *http.Request) {
	sendJSON(w, 200, ReadConfig())
}

func handleReasoning(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Effort string `json:"effort"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	eff := strings.TrimSpace(req.Effort)
	switch eff {
	case "", "off", "low", "medium", "high", "xhigh":
	default:
		sendJSON(w, 400, map[string]any{"ok": false, "error": "effort inconnu"})
		return
	}
	if err := SetConfigKey("REASONING_EFFORT", eff); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	moePersistEffort(eff)
	sendJSON(w, 200, map[string]any{"ok": true, "effort": eff})
}

func handleModels(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	seen := map[string]bool{}
	home := AidrosHome()
	for _, dir := range modelDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		isHome := normDir(dir) == normDir(home)
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".gguf") {
				continue
			}
			if isFollowerShard(e.Name()) {
				continue
			}
			full := filepath.Join(dir, e.Name())
			if seen[normDir(full)] {
				continue
			}
			seen[normDir(full)] = true
			info, _ := e.Info()
			size := int64(0)
			if info != nil {
				size = info.Size()
			}
			value := full
			if isHome {
				value = e.Name()
			}
			m := map[string]any{
				"name": e.Name(), "size": size, "value": value,
				"path": full, "dir": dir, "home": isHome,
			}
			if _, total, ok := shardInfo(e.Name()); ok {
				m["shards"] = total
				m["size"] = shardFamilySize(dir, e.Name())
				if missing := shardFamilyMissing(dir, e.Name()); len(missing) > 0 {
					m["missing"] = missing
				}
			}
			out = append(out, m)
		}
	}
	sendJSON(w, 200, out)
}

func handlePresets(w http.ResponseWriter, r *http.Request) {
	list, err := ListPresets()
	if err != nil {
		sendJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	store := loadBenchStore()
	out := []map[string]any{}
	for _, p := range list {
		item := map[string]any{"id": p.ID, "name": p.Name, "active": p.Active}
		if content, err := ReadPreset(p.ID); err == nil {
			if cfg := parseEnv(content); isExternalConfig(cfg) {
				item["external"] = true
				if m := strings.TrimSpace(cfg[extKeyModel]); m != "" {
					item["model"] = m
				}
				if strings.TrimSpace(cfg[extKeyVision]) == "1" {
					item["vision"] = true
				}
				if serviceCmdOf(cfg) != "" {
					item["service"] = true
				}
			} else if cfg := parseEnv(content); isMoeConfig(cfg) {
				item["moe"] = true
				if cfg["MOE_VISION"] != "0" {
					item["vision"] = true
				}
				if isStrataMoe(cfg) {
					if mv, ok, avis := strataMillésimePreset(cfg); mv != "" || avis != "" {
						if mv != "" {
							item["moteur"] = mv
						}
						item["moteur_ok"] = ok
						if avis != "" {
							item["moteur_avis"] = avis
						}
					}
				}
			} else if name := removedEngine(parseEnv(content)); name != "" {
				item["removed_engine"] = name
			}
			ext := isExternalConfig(parseEnv(content))
			if q := detectQuant(content); q != "" && !ext && item["engine"] == nil {
				item["quant"] = q
			}
			if c := presetCtx(content); c != "" && !ext {
				item["ctx"] = c
			}
			if r := presetReasoning(content); reasoningActive(r) && !ext {
				item["reasoning"] = strings.ToLower(r)
			}
			if strings.TrimSpace(parseEnv(content)["MMPROJ"]) != "" && !ext {
				item["vision"] = true
			}
		}
		if sb, ok := store[p.ID]; ok && benchMatchesPreset(sb, parseEnv(presetContentOrEmpty(p.ID))) {
			item["bench"] = map[string]any{
				"prefill": sb.Result.PromptPerSecond,
				"decode":  sb.Result.PredictedPerSec,
				"at":      sb.At,
			}
		}
		out = append(out, item)
	}
	sendJSON(w, 200, out)
}

func handlePresetsOrder(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := savePresetOrder(req.IDs); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handlePreset(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		sendJSON(w, 200, map[string]any{"id": "", "name": "", "content": formatEnv(newPresetSeed())})
		return
	}
	content, err := ReadPreset(id)
	if err != nil {
		sendJSON(w, 404, map[string]any{"error": "not found"})
		return
	}
	if parallelBuild() {
		content = withDisplayName(formatEnv(resolveParallelConfig(parseEnv(content))), presetDisplayName(content, id))
	}
	sendJSON(w, 200, map[string]any{"id": id, "name": presetDisplayName(content, id), "content": content, "sysprompt": presetSysPrompt(id)})
}

type presetSaveReq struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Content     string `json:"content"`
	DeleteModel bool   `json:"deleteModel"`
}

type saveReq struct {
	Name    string `json:"name"`
	Old     string `json:"old"`
	Content string `json:"content"`
	Project string `json:"project"`
}

func handlePresetSave(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req presetSaveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	wasActive := false
	if req.ID != "" {
		if list, err := ListPresets(); err == nil {
			for _, p := range list {
				if p.ID == req.ID && p.Active {
					wasActive = true
				}
			}
		}
	}
	newID, err := SavePreset(req.ID, req.Name, req.Content)
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	reload := false
	if wasActive {
		if list, err := ListPresets(); err == nil {
			for _, p := range list {
				if p.ID == newID && !p.Active {
					reload = true
				}
			}
		}
	}
	sendJSON(w, 200, map[string]any{"ok": true, "id": newID, "name": req.Name, "reload": reload})
}

func handlePresetDelete(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req presetSaveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	model := ""
	if req.DeleteModel {
		if content, err := ReadPreset(req.ID); err == nil {
			model = modelFromPresetContent(content)
		}
	}
	if err := DeletePreset(req.ID); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	deletePresetSysPrompt(req.ID)
	modelDeleted, modelErr := "", ""
	if req.DeleteModel && model != "" {
		var err error
		for i := 0; i < 8; i++ {
			if err = deleteModelFile(model); err == nil {
				break
			}
			time.Sleep(400 * time.Millisecond)
		}
		if err != nil {
			modelErr = err.Error()
		} else {
			modelDeleted = model
		}
	}
	sendJSON(w, 200, map[string]any{"ok": true, "modelDeleted": modelDeleted, "modelError": modelErr})
}

func handleAgent(w http.ResponseWriter, r *http.Request) {
	var out []map[string]any
	var mode string
	if err := memScope(r.URL.Query().Get("project"), func() {
		for _, p := range MemList() {
			out = append(out, map[string]any{"name": p.Name, "desc": p.Title})
		}
		mode = string(memMode())
	}); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if out == nil {
		out = []map[string]any{}
	}
	sendJSON(w, 200, map[string]any{"enabled": agentEnabled(), "compact": compactEnabled(), "compact_max": compactMaxTokens(),
		"compact_frac": compactFracPercent(), "ctx_window": ctxWindow(), "compact_threshold": compactThreshold(),
		"prewarm": prewarmEnabled(), "mem_mode": mode, "computer": computerUseEnabled(), "pages": out, "skills": out})
}

func memScope(slug string, fn func()) error {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		fn()
		return nil
	}
	if !projectExists(slug) {
		return fmt.Errorf("projet introuvable : %s", slug)
	}
	withProject(slug, fn)
	return nil
}

func handleMemoryMode(w http.ResponseWriter, r *http.Request) {
	if !allowReadOrPost(w, r) {
		return
	}
	proj := strings.TrimSpace(r.URL.Query().Get("project"))
	if r.Method == http.MethodPost {
		var req struct {
			Mode    string `json:"mode"`
			Project string `json:"project"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Project != "" {
			proj = strings.TrimSpace(req.Project)
		}
		m := normalizeMemMode(req.Mode)
		var err error
		if scopeErr := memScope(proj, func() { err = setMemMode(m) }); scopeErr != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": scopeErr.Error()})
			return
		}
		if err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}
	mode := ""
	if err := memScope(proj, func() { mode = string(memMode()) }); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "mode": mode})
}

func handleCompactToggle(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		On   bool `json:"on"`
		Max  *int `json:"max"`
		Frac *int `json:"frac"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Max != nil {
		if *req.Max < 0 || *req.Max > 1<<20 {
			sendJSON(w, 400, map[string]any{"ok": false, "error": "plafond hors limites"})
			return
		}
		v := ""
		if *req.Max > 0 {
			v = strconv.Itoa(*req.Max)
		}
		if err := SetConfigKey("COMPACT_MAX", v); err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}
	if req.Frac != nil {
		if *req.Frac != 0 && (*req.Frac < compactFracMin || *req.Frac > compactFracMax) {
			sendJSON(w, 400, map[string]any{"ok": false, "error": "pourcentage hors limites (50 à 100)"})
			return
		}
		v := ""
		if *req.Frac > 0 {
			v = strconv.Itoa(*req.Frac)
		}
		if err := SetConfigKey("COMPACT_FRAC", v); err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}
	val := ""
	if !req.On {
		val = "off"
	}
	if err := SetConfigKey("COMPACT", val); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "compact": compactEnabled(), "compact_max": compactMaxTokens(),
		"compact_frac": compactFracPercent(), "ctx_window": ctxWindow(), "compact_threshold": compactThreshold()})
}

func handlePrewarmToggle(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		On bool `json:"on"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := setPrewarmEnabled(req.On); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "prewarm": prewarmEnabled()})
}

func handleAgentToggle(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		On bool `json:"on"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := setAgentEnabled(req.On); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "enabled": agentEnabled()})
}

func handleComputer(w http.ResponseWriter, r *http.Request) {
	if !allowReadOrPost(w, r) {
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			On bool `json:"on"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if err := setComputerUseEnabled(req.On); err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if !req.On {
			cdpShutdown()
		}
	}
	bin := chromePath()
	sendJSON(w, 200, map[string]any{
		"ok":         true,
		"enabled":    computerUseEnabled(),
		"browser":    bin,
		"browser_ok": bin != "",
		"vision":     visionEnabled(),
	})
}

func handleAPIKey(w http.ResponseWriter, r *http.Request) {
	if !allowReadOrPost(w, r) {
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			Action string `json:"action"`
			Key    string `json:"key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		var key string
		switch req.Action {
		case "generate":
			generated, err := genAPIKey()
			if err != nil {
				sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			key = generated
		case "set":
			key = strings.TrimSpace(req.Key)
		case "clear":
			key = ""
		default:
			sendJSON(w, 400, map[string]any{"ok": false, "error": "action inconnue"})
			return
		}
		if err := writeAPIKey(key); err != nil {
			sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if serviceIsActive() {
			_ = serviceAction("restart")
		}
	}
	k := readAPIKey()
	sendJSON(w, 200, map[string]any{
		"ok":     true,
		"set":    k != "",
		"key":    k,
		"masked": maskAPIKey(k),
		"port":   LLMPort(),
		"host":   hôteAnnoncéDeLEndpoint(),
	})
}

func localIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return "localhost"
	}
	defer conn.Close()
	if a, ok := conn.LocalAddr().(*net.UDPAddr); ok && a.IP != nil {
		return a.IP.String()
	}
	return "localhost"
}

func handleInternet(w http.ResponseWriter, r *http.Request) {
	sendJSON(w, 200, map[string]any{"ok": true, "enabled": internetEnabled()})
}

type mcpSaveReq struct {
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Enabled *bool             `json:"enabled"`
}

func handleMCP(w http.ResponseWriter, r *http.Request) {
	list, err := MCPStatus()
	if err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "servers": list})
}

func handleMCPSave(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req mcpSaveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	cfg := MCPServerConfig{
		Command: strings.TrimSpace(req.Command),
		Args:    req.Args,
		Env:     req.Env,
		URL:     strings.TrimSpace(req.URL),
		Headers: req.Headers,
		Enabled: enabled,
	}
	if err := SetMCPServer(req.Name, cfg); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	list, _ := MCPStatus()
	sendJSON(w, 200, map[string]any{"ok": true, "servers": list})
}

func handleMCPDelete(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := DeleteMCPServer(req.Name); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleMCPToggle(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		Name string `json:"name"`
		On   bool   `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := SetMCPServerEnabled(req.Name, req.On); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	list, _ := MCPStatus()
	sendJSON(w, 200, map[string]any{"ok": true, "servers": list})
}

func handleMCPTool(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		Name string `json:"name"`
		Tool string `json:"tool"`
		On   bool   `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := SetMCPToolEnabled(req.Name, req.Tool, req.On); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	list, _ := MCPStatus()
	sendJSON(w, 200, map[string]any{"ok": true, "servers": list})
}

func handleMCPTest(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	mcpInvalidate(req.Name)
	list, err := MCPStatus()
	if err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "servers": list})
}

func handleMCPTimeouts(w http.ResponseWriter, r *http.Request) {
	t := LoadMCPTimeouts()
	sendJSON(w, 200, map[string]any{
		"ok":      true,
		"connect": t.Connect,
		"call":    t.Call,
	})
}

func handleMCPTimeoutsSave(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req MCPTimeouts
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if req.Connect < 1 || req.Connect > 3600 {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "connect : 1 à 3600 s"})
		return
	}
	if req.Call < 1 || req.Call > 3600 {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "call : 1 à 3600 s"})
		return
	}
	if err := SaveMCPTimeouts(req); err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	servers, _ := LoadMCPConfig()
	for name := range servers {
		mcpInvalidate(name)
	}
	sendJSON(w, 200, map[string]any{
		"ok":      true,
		"connect": req.Connect,
		"call":    req.Call,
	})
}

func handleMem(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		sendJSON(w, 200, map[string]any{"name": "", "content": "# nouvelle page\n\nNote ici ce que aidros doit retenir entre les sessions.\n"})
		return
	}
	var c string
	if err := memScope(r.URL.Query().Get("project"), func() { c = MemContent(name) }); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if c == "" {
		sendJSON(w, 404, map[string]any{"error": "not found"})
		return
	}
	sendJSON(w, 200, map[string]any{"name": name, "content": c})
}

func handleMemSave(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req saveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var err error
	if scopeErr := memScope(req.Project, func() { err = MemSave(req.Name, req.Old, req.Content) }); scopeErr != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": scopeErr.Error()})
		return
	}
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "name": req.Name})
}

func handleMemDelete(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req saveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var err error
	if scopeErr := memScope(req.Project, func() { err = MemDelete(req.Name) }); scopeErr != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": scopeErr.Error()})
		return
	}
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleMemHealth(w http.ResponseWriter, r *http.Request) {
	sendJSON(w, 200, memHealth())
}

func handleMemEncrypt(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req *struct {
		Password string `json:"password"`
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
	rec, err := EnableMemEncryption(req.Password)
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "recovery": rec, "health": memHealth()})
}

func handleMemDecrypt(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var body *struct{}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	if err := dec.Decode(&body); err != nil || body == nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "corps JSON invalide"})
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "corps JSON invalide"})
		return
	}
	if err := DisableMemEncryption(); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "health": memHealth()})
}

func handleMemUnlock(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req *struct {
		Secret string `json:"secret"`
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
	if strings.TrimSpace(req.Secret) == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "secret vide"})
		return
	}
	v, dek, kind, err := unlockVault(req.Secret)
	if err != nil {
		if errors.Is(err, errVaultUnreadable) || errors.Is(err, errVaultDivergent) {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		} else {
			sendJSON(w, 401, map[string]any{"ok": false, "error": "secret incorrect"})
		}
		return
	}
	if v == nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "aucun keyvault (mémoire non chiffrée ?)"})
		return
	}
	setMemDEK(dek)
	copies, _ := readVaultCopies()
	if len(groupVaultCopies(copies)) == 1 {
		if changed, migErr := v.migrateFormat(dek, req.Secret); migErr == nil && changed {
			_ = saveVault(v)
		}
	}
	resumeMemMigration()
	reloadEncryptedStores()
	startSlimArchives()
	startHistSearchBackfill()
	go aidrosConsolidateArmAtStart()
	if memEncActive() && memUnlocked() {
		_ = reencryptPlaintextPages()
		_ = reencryptChatStores()
	}
	sendJSON(w, 200, map[string]any{"ok": true, "kind": kind, "health": memHealth()})
}

func handleMemAddKey(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req *struct {
		Secret string `json:"secret"`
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
	if strings.TrimSpace(req.Secret) == "" {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "secret vide"})
		return
	}
	dek, err := currentDEK()
	if err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "mémoire verrouillée"})
		return
	}
	v, _ := loadVault()
	if v == nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": "aucun coffre"})
		return
	}
	copies, _ := readVaultCopies()
	if len(groupVaultCopies(copies)) > 1 {
		sendJSON(w, 400, map[string]any{"ok": false, "error": errVaultDivergent.Error()})
		return
	}
	if _, _, e := v.unlockWith(req.Secret); e == nil {
		sendJSON(w, 200, map[string]any{"ok": true})
		return
	}
	if err := v.addSecretWrap(dek, wrapPassword, "clé d'api", req.Secret); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := saveVault(v); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true})
}

func handleMemLock(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	clearMemDEK()
	sendJSON(w, 200, map[string]any{"ok": true, "health": memHealth()})
}

func handleMemSnapshots(w http.ResponseWriter, r *http.Request) {
	if !allowReadOrPost(w, r) {
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if err := restoreSnapshot(req.ID); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]any{"ok": true})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "snapshots": listSnapshots()})
}

func handleLoadFlagsMigrate(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	extra, err := migrateLoadFlags()
	if err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	fmt.Printf("%s flags de chargement migrés vers --load-mode : %s\n", green("[ok]"), extra)
	go func() {
		if err := serviceAction("restart"); err != nil {
			fmt.Printf("%s redémarrage après migration des flags: %v\n", red("[ERREUR]"), err)
		}
	}()
	sendJSON(w, 200, map[string]any{"ok": true, "extra_args": extra})
}

func handleSwitch(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}
	var req struct {
		N  int    `json:"n"`
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	list, err := ListPresets()
	if err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var target Preset
	if id := strings.TrimSpace(req.ID); id != "" {
		found := false
		for _, p := range list {
			if p.ID == id {
				target, found = p, true
				break
			}
		}
		if !found {
			sendJSON(w, 404, map[string]any{"ok": false, "error": "preset introuvable (supprimé ou renommé ?)"})
			return
		}
	} else {
		if req.N < 1 || req.N > len(list) {
			sendJSON(w, 400, map[string]any{"ok": false, "error": "index hors limites"})
			return
		}
		target = list[req.N-1]
	}
	nom, err := switchToPresetByPath(target.Path)
	if err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "preset": nom})
}

func switchToPresetByID(id string) (string, error) {
	list, err := ListPresets()
	if err != nil {
		return "", err
	}
	for _, p := range list {
		if p.ID == id {
			return switchToPresetByPath(p.Path)
		}
	}
	return "", fmt.Errorf("preset introuvable (supprimé ou renommé ?)")
}

func switchToPresetByPath(targetPath string) (string, error) {
	if err := applyPresetFile(targetPath); err != nil {
		return "", err
	}
	fmt.Printf("%s config.env <- %s\n", green("[ok]"), filepath.Base(targetPath))
	if usesRemoteEndpoint(ReadConfig()) {
		go func() {
			if serviceIsActive() {
				if err := serviceAction("stop"); err != nil {
					fmt.Printf("%s arrêt du moteur après bascule externe: %v\n", red("[ERREUR]"), err)
				}
			}
			if err := syncExternalService(ReadConfig()); err != nil {
				fmt.Printf("%s service externe: %v\n", red("[ERREUR]"), err)
			}
		}()
		return presetDisplayNameOf(targetPath), nil
	}
	fmt.Println(dim("[info] redémarrage du service..."))
	go func() {
		if err := syncExternalService(ReadConfig()); err != nil {
			fmt.Printf("%s service externe: %v\n", red("[ERREUR]"), err)
		}
		if err := serviceAction("restart"); err != nil {
			fmt.Printf("%s redémarrage après bascule: %v\n", red("[ERREUR]"), err)
		}
	}()
	return presetDisplayNameOf(targetPath), nil
}

func presetDisplayNameOf(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return presetDisplayName(string(b), strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
}

func svcHandler(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requirePost(w, r) {
			return
		}
		err := serviceAction(action)
		msg := "ok"
		if err != nil {
			msg = err.Error()
		}
		sendJSON(w, 200, map[string]any{"ok": err == nil, "out": msg})
	}
}

func handleBench(w http.ResponseWriter, r *http.Request) {
	nPrompt, nPredict := 2000, 300
	if v := r.URL.Query().Get("prompt"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			nPrompt = parsed
		}
	}
	if v := r.URL.Query().Get("n"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			nPredict = parsed
		}
	}
	res, err := runBench(nPrompt, nPredict)
	if err != nil {
		sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "result": res})
}

func handleBenchProgress(w http.ResponseWriter, r *http.Request) {
	sendJSON(w, 200, benchProgressGet())
}

func handleBenchLast(w http.ResponseWriter, r *http.Request) {
	sb := loadLastBench()
	if sb == nil {
		sendJSON(w, 200, map[string]any{"ok": false})
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "result": sb.Result, "model": sb.Model, "at": sb.At})
}

type chatReq struct {
	Temperature float64  `json:"temperature"`
	Agent       *bool    `json:"agent"`
	Tools       *bool    `json:"tools"`
	Skills      *bool    `json:"skills"`
	Internet    *bool    `json:"internet"`
	Computer    *bool    `json:"computer"`
	Fast        bool     `json:"fast"`
	Raw         bool     `json:"raw"`
	Mode        string   `json:"mode"`
	TZ          string   `json:"tz"`
	Message     string   `json:"message"`
	Tail        *int     `json:"tail"`
	From        int      `json:"from"`
	ConvID      string   `json:"conv_id"`
	Files       []string `json:"files"`
}

func presetContentOrEmpty(id string) string {
	c, _ := ReadPreset(id)
	return c
}
