package aidros

import (
	"bufio"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:generate go run ../../tools/assemble-ui ui
//go:embed ui/index.html ui/semantic-memory.html ui/orchestrateur.html ui/marked.min.js ui/sw.js ui/manifest.webmanifest ui/katex
var uiFS embed.FS

func cmdWeb(args []string) error {
	port := portDeLInterfaceEnEntier()
	if len(args) > 0 && args[0] != "" {
		n, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("port invalide: %s", args[0])
		}
		port = n
	}
	migrateFrom019()
	mux := newWebMux()
	addr := fmt.Sprintf("0.0.0.0:%d", port)

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if !resolvePortConflict(port) {
			return err
		}
		if ln, err = net.Listen("tcp", addr); err != nil {
			return err
		}
	}
	noteLePortEcoule(ln.Addr())
	fmt.Printf("[aidros web] http://%s  (Ctrl-C pour arrêter)\n", addr)
	if !webKeyConfigured() {
		fmt.Printf("%s API de pilotage NON protégée (aucune clé). Avant de l'exposer sur internet :\n", yellow("[!]"))
		fmt.Printf("       %s\n", bold("aidros set-web-key"))
	} else {
		fmt.Printf("%s API protégée par clé (Authorization: Bearer …)\n", green("[ok]"))
	}

	if s := externalServiceOf(ReadConfig()); s != "" {
		go func() {
			if err := syncExternalService(ReadConfig()); err != nil {
				fmt.Printf("%s service externe: %v\n", red("[ERREUR]"), err)
			} else {
				fmt.Printf("%s %s démarré (preset actif)\n", green("[ok]"), s)
			}
		}()
	}
	srv := &http.Server{Handler: gzipHandler(mux), ReadHeaderTimeout: 10 * time.Second}
	armerLesVeillesDuCluster()
	return srv.Serve(ln)
}

var convLoadOnce sync.Once

func newWebMux() *http.ServeMux {
	convLoadOnce.Do(func() {
		ensureDefaultProject()
		LoadConversation()
		aidrosConsolidateArmAtStart()
		aidrosEmbedKick()
	})
	assemblerLesTrames()
	MCPPrewarm()
	cleanStalePartFiles()
	cleanStaleUploadParts()
	lcRestoreOnce.Do(lcRestore)
	engineAutoInstall()
	resumeMemMigration()
	if n := scrubEncryptedResidue(); n > 0 {
		fmt.Printf("[mémoire] %d copie(s) .bak chiffrée(s) devenue(s) illisible(s) retirée(s)\n", n)
	}
	migrateWebKeyToHash()
	startSlimArchives()
	startHistSearchBackfill()
	go pruneToolResults()
	mux := http.NewServeMux()
	mux.HandleFunc("/", handleIndex)
	mux.Handle("/v1/messages", anthropicHandler())
	mux.Handle("/v1/messages/count_tokens", anthropicHandler())

	mux.HandleFunc("/semantic-memory", handleEmbeddingPage)
	mux.HandleFunc("/orchestrateur", handleOrchestrateurPage)
	mux.HandleFunc("/marked.min.js", func(w http.ResponseWriter, r *http.Request) {
		b, _ := uiFS.ReadFile("ui/marked.min.js")
		w.Header().Set("Content-Type", "application/javascript")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(b)
	})
	if sub, err := fs.Sub(uiFS, "ui"); err == nil {
		files := http.FileServer(http.FS(sub))
		mux.Handle("/katex/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=86400")
			files.ServeHTTP(w, r)
		}))
	}
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		b, _ := uiFS.ReadFile("ui/sw.js")
		w.Header().Set("Content-Type", "application/javascript")
		w.Header().Set("Cache-Control", "no-store, max-age=0")
		w.Header().Set("Service-Worker-Allowed", "/")
		w.Write(b)
	})
	for size := range brandIconSizes {
		png := BrandIconPNG(size)
		mux.HandleFunc("/icon-"+strconv.Itoa(size)+".png", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "public, max-age=86400")
			_, _ = w.Write(png)
		})
	}
	mux.HandleFunc("/manifest.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		b, _ := uiFS.ReadFile("ui/manifest.webmanifest")
		w.Header().Set("Content-Type", "application/manifest+json")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Write(b)
	})
	api := func(path string, h http.HandlerFunc) { mux.HandleFunc(path, requireWebAuth(h)) }
	api("/api/ping", handlePing)
	registerAppRoutes(api)
	api("/api/status", handleStatus)
	api("/api/service/log", handleServiceLog)
	api("/api/vram", handleVram)
	api("/api/ram", handleRam)
	api("/api/telemetry", handleTelemetry)
	api("/api/cluster/node", handleClusterNode)
	api("/api/cluster/storage", handleClusterStorage)
	api("/api/cluster/operations", handleClusterOperations)
	api("/api/cluster/registry", handleClusterRegistre)
	api("/api/cluster/agent", handleClusterAgent)
	api("/api/cluster/allocation", handleClusterAllocation)
	api("/api/cluster/leases", handleClusterBaux)
	api("/api/cluster/jobs", handleClusterJobs)
	api("/api/cluster/rapport", handleClusterRapport)
	api("/api/trames", handleTrames)
	api("/api/trame/types", handleTrameTypes)
	api("/api/trame/tisser", handleTrameTisse)
	api("/api/trame/passes", handleTramePasses)
	api("/api/trame/reglages", handleTrameReglages)
	api("/api/config", handleConfigEnv)
	api("/api/engine/cmdline", handleEngineCmdline)
	api("/api/model/layers", handleModelLayers)
	api("/api/reasoning", handleReasoning)
	api("/api/catalog", handleCatalog)
	api("/api/paths", handlePaths)
	api("/api/update", handleUpdateCheck)
	api("/api/update/apply", handleUpdateApply)
	api("/api/models", handleModels)
	api("/api/models/delete", handleModelDelete)
	api("/api/models/dirs", handleModelDirs)
	api("/api/models/download", handleModelDownload)
	api("/api/models/download/probe", handleModelDownloadProbe)
	api("/api/models/download/status", handleModelDownloadStatus)
	api("/api/models/download/cancel", handleModelDownloadCancel)
	api("/api/models/download/pause", handleModelDownloadPause)
	api("/api/backends", handleBackends)
	api("/api/backends/devices", handleBackendDevices)
	api("/api/moe", handleMoe)
	api("/api/moe/install", handleMoeInstall)
	api("/api/moe/settings", handleMoeSettings)
	api("/api/moe/verify", handleMoeProbe)
	api("/api/hf/search", handleHFSearch)
	api("/api/hf/files", handleHFFiles)
	api("/api/engine", handleEngine)
	api("/api/engine/repair", handleEngineRepair)
	api("/api/engine/job", handleEngineJob)
	api("/api/engine/job/dismiss", handleEngineJobDismiss)
	api("/api/engine/job/cancel", handleEngineJobCancel)
	api("/api/engine/devices", handleBackendDevices)
	api("/api/presets", handlePresets)
	api("/api/presets/order", handlePresetsOrder)
	api("/api/preset", handlePreset)
	api("/api/preset/save", handlePresetSave)
	api("/api/preset/delete", handlePresetDelete)
	api("/api/preset/external", handlePresetExternal)
	api("/api/preset/external/save", handlePresetExternalSave)
	api("/api/preset/external/models", handlePresetExternalModels)
	api("/api/preset/external/test", handlePresetExternalTest)

	api("/api/agent", handleAgent)
	api("/api/agent/toggle", handleAgentToggle)
	api("/api/agent/compact", handleCompactToggle)
	api("/api/agent/prewarm", handlePrewarmToggle)
	api("/api/apikey", handleAPIKey)
	api("/api/internet", handleInternet)
	api("/api/computer", handleComputer)
	api("/api/mcp", handleMCP)
	api("/api/mcp/save", handleMCPSave)
	api("/api/mcp/delete", handleMCPDelete)
	api("/api/mcp/toggle", handleMCPToggle)
	api("/api/mcp/tool", handleMCPTool)
	api("/api/mcp/test", handleMCPTest)
	api("/api/mcp/timeouts", handleMCPTimeouts)
	api("/api/mcp/timeouts/save", handleMCPTimeoutsSave)
	api("/api/memory", handleMemoryMode)
	api("/api/embeddings", handleEmbeddingSettings)
	api("/api/embeddings/mode", handleEmbeddingMode)
	api("/api/embeddings/action", handleEmbeddingAction)
	api("/api/embeddings/search", handleEmbeddingSearch)
	api("/api/embeddings/connect", handleEmbeddingConnect)
	api("/api/embeddings/demo", handleEmbeddingDemo)
	api("/api/bridge", handleParallelBridge)
	api("/api/peers", handleParallelPeers)
	api("/api/peers/pilot", handlePeerPilot)
	api("/api/network", handleNetwork)
	api("/api/open", handleOpenURL)
	api("/api/prefs", handleWebPrefs)
	api("/api/sysprompt", handleSysPrompt)
	api("/api/tools", handleAgent)
	api("/api/tools/toggle", handleAgentToggle)
	api("/api/skills", handleAgent)
	api("/api/skills/toggle", handleAgentToggle)
	api("/api/projects", handleProjects)
	api("/api/projects/create", handleProjectCreate)
	api("/api/projects/rename", handleProjectRename)
	api("/api/projects/delete", handleProjectDelete)
	api("/api/projects/switch", handleProjectSwitch)
	api("/api/projects/describe", handleProjectDescribe)
	api("/api/projects/move-session", handleProjectMoveSession)
	api("/api/projects/move-mem", handleProjectMoveMem)
	api("/api/tracker", handleTracker)
	api("/api/tracker/events", handleTrackerEvents)
	api("/api/tracker/add", handleTrackerAdd)
	api("/api/tracker/edit", handleTrackerEdit)
	api("/api/tracker/delete", handleTrackerDelete)
	api("/api/tracker/rename", handleTrackerRename)
	api("/api/tracker/move", handleTrackerMove)
	api("/api/mem", handleMem)
	api("/api/mem/save", handleMemSave)
	api("/api/mem/delete", handleMemDelete)
	api("/api/mem/health", handleMemHealth)
	api("/api/mem/encrypt", handleMemEncrypt)
	api("/api/mem/decrypt", handleMemDecrypt)
	api("/api/mem/unlock", handleMemUnlock)
	api("/api/mem/addkey", handleMemAddKey)
	api("/api/mem/lock", handleMemLock)
	api("/api/mem/snapshots", handleMemSnapshots)
	api("/api/switch", handleSwitch)
	api("/api/loadflags/migrate", handleLoadFlagsMigrate)
	api("/api/start", svcHandler("start"))
	api("/api/stop", svcHandler("stop"))
	api("/api/restart", svcHandler("restart"))
	api("/api/bench", handleBench)
	api("/api/bench/last", handleBenchLast)
	api("/api/bench/progress", handleBenchProgress)
	api("/api/chat", handleChat)
	api("/api/chat/send", handleChatSend)
	api("/api/stt", handleSTT)
	api("/api/stt/settings", handleSTTSettings)
	api("/api/stt/models", handleSTTModels)
	api("/api/chat/upload", handleChatUpload)
	api("/api/chat/file", handleChatFile)
	api("/api/chat/stop", handleChatStop)
	api("/api/aidros/memory", handleAidrosMemory)
	api("/api/aidros/embed", handleAidrosEmbed)
	api("/api/aidros/profile", handleAidrosProfile)
	api("/api/aidros/fiche", handleAidrosFiche)
	api("/api/aidros/fiche/delete", handleAidrosFicheDelete)
	api("/api/aidros/lesson/delete", handleAidrosLessonDelete)
	api("/api/aidros/sleeps", handleAidrosSleeps)
	api("/api/aidros/sleep", handleAidrosSleep)
	api("/api/aidros/journal/delete", handleAidrosJournalDelete)
	api("/api/aidros/files", handleAidrosFiles)
	api("/api/aidros/files/mkdir", handleAidrosFilesMkdir)
	api("/api/aidros/files/delete", handleAidrosFilesDelete)
	api("/api/aidros/files/move", handleAidrosFilesMove)
	api("/api/aidros/files/rename", handleAidrosFilesRename)
	api("/api/aidros/files/search", handleAidrosFilesSearch)
	api("/api/chat/cushot", handleCUShot)
	api("/api/chat/aidros/clear", handleChatAidrosClear)
	api("/api/chat/aidros", handleChatAidros)
	api("/api/chat/reset", handleChatReset)
	api("/api/chat/older", handleChatOlder)
	api("/api/chat/history", handleChatHistory)
	api("/api/chat/peek", handleChatPeek)
	api("/api/chat/history/restore", handleChatHistoryRestore)
	api("/api/chat/history/delete", handleChatHistoryDelete)
	api("/api/chat/history/rename", handleChatHistoryRename)
	api("/api/chat/history/fav", handleChatHistoryFav)
	api("/api/chat/history/clear", handleChatHistoryClear)
	api("/api/chat/compact", handleChatCompact)
	api("/api/chat/state", handleChatState)
	api("/api/chat/tool-result", handleToolResult)
	api("/api/chat/export", handleChatExport)
	api("/api/push/key", handlePushKey)
	api("/api/push/subscribe", handlePushSubscribe)
	api("/api/push/unsubscribe", handlePushUnsubscribe)
	api("/api/tasks", handleTasks)
	api("/api/tasks/save", handleTaskSave)
	api("/api/tasks/delete", handleTaskDelete)
	api("/api/tasks/toggle", handleTaskToggle)
	api("/api/tasks/pause", handleTasksPause)
	api("/api/tasks/run", handleTaskRun)
	api("/api/tasks/stop", handleTaskStop)
	go func() {
		if healthCheck() {
			LLMPrewarm(true)
			return
		}
		deadline := time.Now().Add(10 * time.Minute)
		for time.Now().Before(deadline) {
			time.Sleep(3 * time.Second)
			if healthCheck() {
				LLMPrewarm(true)
				return
			}
		}
	}()
	StartTaskScheduler()
	demarrerVeilleIndexation()
	return mux
}

func resolvePortConflict(port int) bool {
	pid, name := pidOnPort(port)
	if pid == 0 {
		fmt.Printf("%s port %d déjà utilisé, mais le process n'a pas pu être identifié (essaie en root ?)\n", red("[err]"), port)
		return false
	}
	fmt.Printf("%s le port %d est déjà utilisé par %s (PID %d).\n", yellow("[!]"), port, bold(name), pid)
	fmt.Print(dim("    terminer ce process et relancer ? [Y/n] "))
	sc := bufio.NewScanner(os.Stdin)
	if sc.Scan() && strings.HasPrefix(strings.ToLower(strings.TrimSpace(sc.Text())), "n") {
		fmt.Println(dim("    annulé."))
		return false
	}
	killPid(pid, false)
	for i := 0; i < 15; i++ {
		time.Sleep(200 * time.Millisecond)
		if p, _ := pidOnPort(port); p == 0 {
			fmt.Printf("%s process %d terminé, redémarrage…\n", green("[ok]"), pid)
			return true
		}
	}
	killPid(pid, true)
	time.Sleep(500 * time.Millisecond)
	if p, _ := pidOnPort(port); p != 0 {
		fmt.Printf("%s impossible de libérer le port %d (PID %d toujours présent)\n", red("[err]"), port, p)
		return false
	}
	fmt.Printf("%s process %d terminé (forcé), redémarrage…\n", green("[ok]"), pid)
	return true
}

func killPid(pid int, force bool) {
	if runtime.GOOS == "windows" {
		args := []string{"/PID", strconv.Itoa(pid)}
		if force {
			args = append(args, "/F")
		}
		_ = hideCmd(exec.Command("taskkill", args...)).Run()
		return
	}
	sig := "-TERM"
	if force {
		sig = "-KILL"
	}
	_ = exec.Command("kill", sig, strconv.Itoa(pid)).Run()
}

func pidFromNetstat(out string, port int) int {
	suffix := ":" + strconv.Itoa(port)
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || f[0] != "TCP" {
			continue
		}
		if !strings.HasSuffix(f[1], suffix) || !strings.HasSuffix(f[2], ":0") {
			continue
		}
		if pid, err := strconv.Atoi(f[4]); err == nil && pid > 0 {
			return pid
		}
	}
	return 0
}

func pidOnPort(port int) (int, string) {
	if runtime.GOOS == "windows" {
		out, err := hideCmd(exec.Command("netstat", "-ano", "-p", "tcp")).Output()
		if err != nil {
			return 0, ""
		}
		if pid := pidFromNetstat(string(out), port); pid > 0 {
			return pid, processName(pid)
		}
		return 0, ""
	}
	redir := regexp.MustCompile(`pid=(\d+)`)
	if out, err := exec.Command("ss", "-ltnHp", fmt.Sprintf("sport = :%d", port)).Output(); err == nil {
		if m := redir.FindStringSubmatch(string(out)); m != nil {
			pid, _ := strconv.Atoi(m[1])
			return pid, processName(pid)
		}
	}
	if out, err := exec.Command("lsof", "-ti", fmt.Sprintf("tcp:%d", port), "-sTCP:LISTEN").Output(); err == nil {
		for _, line := range strings.Fields(string(out)) {
			if pid, err := strconv.Atoi(strings.TrimSpace(line)); err == nil {
				return pid, processName(pid)
			}
		}
	}
	return 0, ""
}

func processName(pid int) string {
	if runtime.GOOS == "windows" {
		out, err := hideCmd(exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/FO", "CSV", "/NH")).Output()
		if err == nil {
			if f := strings.SplitN(strings.TrimSpace(string(out)), "\",\"", 2); len(f) == 2 {
				return strings.TrimPrefix(f[0], "\"")
			}
		}
		return "?"
	}
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid)); err == nil {
		if n := strings.TrimSpace(string(b)); n != "" {
			return n
		}
	}
	if out, err := exec.Command("ps", "-o", "comm=", "-p", strconv.Itoa(pid)).Output(); err == nil {
		if n := strings.TrimSpace(string(out)); n != "" {
			return n
		}
	}
	return "?"
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	b, err := uiFS.ReadFile("ui/index.html")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	html := string(b)
	if parallelBuild() {
		html = strings.Replace(html, "<title>Aidros</title>", fmt.Sprintf("<title>Aidros %s · %d</title>", displayVersion(), portAfficheDeLInterface()), 1)
	}
	b = []byte(strings.Replace(html, `<div id="memory-test-build" hidden></div>`, badgeDuDepot(), 1))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Write(b)
}

func badgeDuDepot() string {
	return `<div id="memory-test-build" style="font-size:11px;line-height:1.4;padding:4px 0"><a href="https://github.com/` + updateRepo +
		`" target="_blank" rel="noopener" data-i18n="sidebar.repo_link">GitHub repo here</a></div>`
}

func sendJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
