package aidros

import (
	"bytes"
	"context"
	"fmt"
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

func binSupportsReasoningFlag(bin string) bool {
	h, ok := binHelp(bin)
	if !ok {
		return false
	}
	return strings.Contains(h, "--reasoning ")
}

func binHelp(bin string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := hideCmd(exec.CommandContext(ctx, bin, "--help"))
	cmd.Env = libraryPathEnv(filepath.Dir(bin))
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil && out.Len() == 0 {
		return "", false
	}
	return out.String(), true
}

var loadModeCapCache sync.Map

func backendUsesLoadMode() bool {
	bin := engineBin()
	if bin == "" {
		return false
	}
	key := bin
	if fi, err := os.Stat(bin); err == nil {
		key = fmt.Sprintf("%s\x00%d", bin, fi.ModTime().UnixNano())
	}
	if v, ok := loadModeCapCache.Load(key); ok {
		return v.(bool)
	}
	ok := binSupportsLoadMode(bin)
	loadModeCapCache.Store(key, ok)
	return ok
}

func binSupportsLoadMode(bin string) bool {
	h, ok := binHelp(bin)
	return ok && strings.Contains(h, "--load-mode")
}

func reconcileLoadMode(args []string, bin string) []string {
	if !containsAny(args, "--mlock", "--no-mmap", "--load-mode", "-lm") {
		return args
	}
	return translateLoadMode(args, binSupportsLoadMode(bin))
}

func translateLoadMode(args []string, supported bool) []string {
	if !supported {
		return downgradeLoadMode(args)
	}
	hasMlock, hasNoMmap, hasLoadMode := false, false, false
	kept := make([]string, 0, len(args))
	for _, a := range args {
		switch a {
		case "--mlock":
			hasMlock = true
		case "--no-mmap":
			hasNoMmap = true
		default:
			if a == "--load-mode" || a == "-lm" {
				hasLoadMode = true
			}
			kept = append(kept, a)
		}
	}
	if !hasMlock && !hasNoMmap {
		return args
	}
	if hasLoadMode {
		return kept
	}
	mode := "mmap+mlock"
	switch {
	case hasMlock && hasNoMmap:
		mode = "mlock"
	case hasNoMmap:
		mode = "none"
	}
	return append(kept, "--load-mode", mode)
}

func downgradeLoadMode(args []string) []string {
	mode, found := "", false
	kept := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--load-mode" || args[i] == "-lm" {
			found = true
			if i+1 < len(args) {
				mode = strings.ToLower(args[i+1])
				i++
			}
			continue
		}
		kept = append(kept, args[i])
	}
	if !found {
		return args
	}
	add := func(flag string) {
		for _, a := range kept {
			if a == flag {
				return
			}
		}
		kept = append(kept, flag)
	}
	switch mode {
	case "none":
		add("--no-mmap")
	case "mlock":
		add("--mlock")
		add("--no-mmap")
	case "mmap+mlock":
		add("--mlock")
	case "dio":
		fmt.Fprintf(os.Stderr, "[aidros serve] ce moteur ne connaît pas --load-mode dio (DirectIO) : chargement par défaut\n")
	}
	return kept
}

func containsAny(args []string, needles ...string) bool {
	for _, a := range args {
		for _, n := range needles {
			if a == n {
				return true
			}
		}
	}
	return false
}

func cmdServe(args []string) error {
	migrateFrom019()
	cfg := ReadConfig()
	if parallelBuild() {
		var err error
		cfg, err = normalizeParallelConfig(cfg)
		if err != nil {
			return err
		}
	}
	if cmd := serviceCmdOf(cfg); cmd != "" {
		return serveServiceCmd(cfg, cmd)
	}
	if isExternalConfig(cfg) {
		fmt.Println("[info] preset externe actif : pas de moteur local à lancer")
		return nil
	}
	if isMoeConfig(cfg) {
		return serveMoe(cfg)
	}
	if name := removedEngine(cfg); name != "" {
		return removedEngineError(name)
	}
	model := cfg["MODEL"]
	if model == "" {
		return fmt.Errorf("MODEL non défini — lance « aidros edit »")
	}
	resolved, err := resolveServeModelPath(model)
	if err != nil {
		return err
	}
	model = resolved
	if parallelBuild() {
		if err := parallelWritablePath(model); err != nil {
			return err
		}
	}
	if _, err := os.Stat(model); err != nil {
		return fmt.Errorf("modèle introuvable : %s", model)
	}
	if missing := shardFamilyMissing(filepath.Dir(model), filepath.Base(model)); len(missing) > 0 {
		return fmt.Errorf("modèle incomplet : il manque %s dans %s — ce modèle tient en %d fichiers, télécharge-les tous",
			strings.Join(missing, ", "), filepath.Dir(model), len(shardFamily(filepath.Base(model))))
	}
	bin, err := engineEnsure(
		func(s string) { fmt.Fprintln(os.Stderr, "[aidros serve]   "+s) },
		func(s string) { fmt.Fprintln(os.Stderr, "[aidros serve] moteur : "+s) },
	)
	if err != nil {
		return fmt.Errorf("moteur llama.cpp indisponible : %w", err)
	}

	setLibraryPath(filepath.Dir(bin))

	if v := cfg["CUDA_VISIBLE_DEVICES"]; v != "" {
		_ = os.Setenv("CUDA_VISIBLE_DEVICES", v)
		_ = os.Setenv("CUDA_DEVICE_ORDER", "PCI_BUS_ID")
	}

	get := func(key, fallback string) string {
		if v, ok := cfg[key]; ok && v != "" {
			return v
		}
		return fallback
	}
	kv := get("KV_TYPE", "")
	ktv := get("KV_TYPE_K", kv)
	vtv := get("KV_TYPE_V", kv)

	llmArgs := []string{bin,
		"-m", model,
		"-ngl", get("NGL", "999"),
		"-c", get("CTX", "32768"),
		"-b", get("BATCH", "2048"),
		"-ub", get("UBATCH", "512"),
		"-np", get("NP", "1"),
		"--host", get("HOST", "0.0.0.0"),
		"--port", get("PORT", "8080"),
	}
	for _, kf := range [][2]string{{"THREADS", "-t"}, {"THREADS_BATCH", "-tb"}} {
		if n, err := strconv.Atoi(strings.TrimSpace(cfg[kf[0]])); err == nil && n > 0 {
			llmArgs = append(llmArgs, kf[1], strconv.Itoa(n))
		}
	}
	if ktv != "" {
		llmArgs = append(llmArgs, "-ctk", ktv)
	}
	if vtv != "" {
		llmArgs = append(llmArgs, "-ctv", vtv)
	}
	if mm := strings.TrimSpace(cfg["MMPROJ"]); mm != "" {
		mmPath, err := resolveServeModelPath(mm)
		if err != nil {
			return fmt.Errorf("projecteur vision introuvable : %s (%v)", mm, err)
		}
		if _, err := os.Stat(mmPath); err != nil {
			return fmt.Errorf("projecteur vision introuvable : %s", mmPath)
		}
		if parallelBuild() {
			if err := parallelWritablePath(mmPath); err != nil {
				return err
			}
		}
		llmArgs = append(llmArgs, "--mmproj", mmPath)
	}
	if md := strings.TrimSpace(cfg["MODEL_DRAFT"]); md != "" {
		mdPath, err := resolveServeModelPath(md)
		if err != nil {
			return fmt.Errorf("modèle de draft introuvable : %s (%v)", md, err)
		}
		if _, err := os.Stat(mdPath); err != nil {
			return fmt.Errorf("modèle de draft introuvable : %s", mdPath)
		}
		if parallelBuild() {
			if err := parallelWritablePath(mdPath); err != nil {
				return err
			}
		}
		llmArgs = append(llmArgs, "--model-draft", mdPath)
	}
	if r := strings.TrimSpace(cfg["REASONING"]); r != "" {
		if reasoningActive(r) {
			llmArgs = append(llmArgs, "--reasoning", r, "--reasoning-budget", get("REASONING_BUDGET", "-1"))
		} else if binSupportsReasoningFlag(bin) {
			llmArgs = append(llmArgs, "--reasoning", "off")
		} else {
			fmt.Fprintf(os.Stderr, "[aidros serve] ce moteur ne connaît pas --reasoning : impossible de désactiver le raisonnement\n")
		}
	}
	if k := readAPIKey(); k != "" {
		llmArgs = append(llmArgs, "--api-key", k)
	} else if k := cfg["API_KEY"]; k != "" {
		llmArgs = append(llmArgs, "--api-key", k)
	}
	llmArgs = append(llmArgs, splitArgs(cfg["EXTRA_ARGS"])...)
	if parallelBuild() {
		llmArgs = append(parallelNetworkArgs(llmArgs), "--host", "127.0.0.1", "--port", parallelLocalEnginePort())
	}

	llmArgs = reconcileLoadMode(llmArgs, bin)

	_ = os.Chdir(AidrosHome())

	host, port := argValue(llmArgs, "--host"), argValue(llmArgs, "--port")
	if err := waitPortFree(host, port, 5*time.Second); err != nil {
		return err
	}
	warnKVCuda(ktv, vtv)

	fmt.Fprintf(os.Stderr, "[aidros serve] %s  model=%s  port=%s\n",
		bin, filepath.Base(model), port)
	_ = putBytes(bkState, engineCmdlineKey, []byte(engineCmdline(llmArgs)))

	return execServer(bin, llmArgs)
}

const engineCmdlineKey = "engine_cmdline"

func engineCmdline(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		if i > 0 && args[i-1] == "--api-key" {
			a = "<clé masquée>"
		}
		if a == "" || strings.ContainsAny(a, " \t\"") {
			a = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		}
		out[i] = a
	}
	return strings.Join(out, " ")
}

func handleEngineCmdline(w http.ResponseWriter, r *http.Request) {
	sendJSON(w, 200, map[string]any{"ok": true, "cmdline": string(getBytes(bkState, engineCmdlineKey))})
}

func argValue(args []string, flag string) string {
	v := ""
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			v = args[i+1]
		}
	}
	return v
}

func waitPortFree(host, port string, wait time.Duration) error {
	if port == "" {
		return nil
	}
	h := strings.Trim(host, "[]")
	if h == "" || h == "0.0.0.0" || h == "::" {
		h = "127.0.0.1"
	}
	addr := net.JoinHostPort(h, port)
	deadline := time.Now().Add(wait)
	for {
		c, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
		if err != nil {
			return nil
		}
		c.Close()
		if time.Now().After(deadline) {
			return fmt.Errorf("le port %s est déjà utilisé (sans doute un ancien llama-server encore actif) : "+
				"arrête-le (Gestionnaire des tâches, ou « aidros stop » en admin s'il a été lancé en admin) ou change PORT", port)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

var fastKVCuda = map[string]bool{"f16|f16": true, "q8_0|q8_0": true, "q4_0|q4_0": true, "bf16|bf16": true}

func warnKVCuda(k, v string) {
	if e := engineInstalled(); e == nil || e.Variant != "cuda" {
		return
	}
	if k == "" {
		k = "f16"
	}
	if v == "" {
		v = "f16"
	}
	if !fastKVCuda[k+"|"+v] {
		fmt.Fprintf(os.Stderr, "[aidros serve] avertissement : cache KV %s/%s non accéléré par le moteur CUDA "+
			"(converti en f16 à chaque pas, lent). Préfère q8_0, q4_0 ou f16.\n", k, v)
	}
}
