package aidros

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

var BuildFlavor string

const parallelMemoryRevision = 7

const buildFlavorSuffix = ""

const uiBadgeLabel = "Aidros"

const uiBadgeMarker = `<div id="memory-test-build" style=`

func displayVersion() string {
	if parallelBuild() {
		return Version + buildFlavorSuffix
	}
	return Version
}

func parallelBuild() bool { return BuildFlavor == "embedding-test" }
func parallelHome(executable string) string {
	return filepath.Join(filepath.Dir(executable), sousDossierDonnees)
}

func initParallelProfile() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err = os.Setenv("AJEAN_HOME", parallelHome(exe)); err != nil {
		return err
	}
	if err = os.Setenv("AJEAN_SERVICE", "ajean-embedding-test"); err != nil {
		return err
	}
	for _, d := range dataDirs() {
		if err = os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if len(ReadConfig()) == 0 {
		cfg := defaultConfig()
		cfg["MEM_MODE"] = "ondemand"
		if err = WriteConfig(cfg); err != nil {
			return err
		}
	}
	if err = WriteConfig(ReadConfig()); err != nil {
		return err
	}
	if presets, _ := ListPresets(); len(presets) == 0 && isExternalConfig(ReadConfig()) {
		if err = saveParallelSharedPreset(ReadConfig()); err != nil {
			return err
		}
	}
	var saved embeddingConfig
	if !getJSON(bkState, "memory_embeddings", &saved) {
		model := filepath.Join(AidrosHome(), "models", "embeddinggemma-2-Q8_0.gguf")
		_, e := os.Stat(model)
		binName := "llama-server"
		if strings.EqualFold(filepath.Ext(exe), ".exe") {
			binName += ".exe"
		}
		if err = saveEmbeddingConfig(embeddingConfig{
			Enabled: e == nil, Bin: filepath.Join(filepath.Dir(exe), "encoder", binName), Model: model, Port: 18081, Threads: 8,
		}); err != nil {
			return err
		}
	}
	if err = saveEmbeddingConfig(readEmbeddingDefaults()); err != nil {
		return err
	}
	return nil
}

func parallelCommandAllowed(cmd string) bool {
	switch cmd {
	case "app", "web", "help", "-h", "--help", "version", "-v", "--version", "where", "serve", "import-presets", "bridge", "peer":
		return true
	case "set-api-key":
		return true
	case "network":
		return true
	}
	return false
}

var parallelBlockedRoutes = []struct {
	prefix string
	msg    string
}{
	{"/api/update/", "Mise à jour désactivée : cette version portable de Cresius se met à jour à la main (le binaire est livré avec son patch)."},
	{"/api/cloud/", "GPU cloud désactivé dans cette version portable."},
}

func parallelHTTPHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/api/update" {
			sendJSON(w, 200, map[string]any{"current": Version, "available": false, "parallel_test": true})
			return
		}
		if strings.HasPrefix(p, "/api/moe/") && runtime.GOOS != "windows" {
			sendJSON(w, 403, map[string]any{"ok": false, "error": "MoE portable : ce chemin d’installation est réservé à Windows x64."})
			return
		}
		for _, b := range parallelBlockedRoutes {
			if strings.HasPrefix(p, b.prefix) {
				sendJSON(w, 403, map[string]any{"ok": false, "error": b.msg})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

const uiOpenQueryParam = "aidros-main"

func parallelOpenURL(addr string) string {
	return "http://" + addr + "/?" + uiOpenQueryParam + "=" + displayVersion()
}

func cmdParallelApp() error {
	port := portDeLInterface()
	addr := "127.0.0.1:" + port
	url := parallelOpenURL(addr)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("port d’interface %s occupé ; aucun processus arrêté : %w (décaler avec AJEAN_UI_PORT=18094)", port, err)
	}
	noteLePortEcoule(ln.Addr())
	defer ln.Close()
	defer stopEmbeddingServer()
	defer parallelServiceAction("stop")
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	go func() { <-signals; stopEmbeddingServer(); _ = parallelServiceAction("stop"); os.Exit(0) }()
	mux := newWebMux()
	srv := &http.Server{Handler: parallelHTTPHandler(gzipHandler(mux)), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	if c := readEmbeddingConfig(); c.Enabled {
		if embeddingDeployEncoder() {
			c = readEmbeddingConfig()
		}
		if embeddingEncoderReady(c) {
			root, _ := filepath.Abs(memoryDir())
			queueEmbeddingIndex(root, c)
		}
	}
	armerLesVeillesDuCluster()
	if err := ensureParallelEnginePort(); err != nil {
		fmt.Printf("[moteur] port non aligné : %v\n", err)
	}
	bridgeStop := make(chan struct{})
	defer close(bridgeStop)
	if parallelBridgeEnabled() {
		if err := startParallelBridge(); err != nil {
			fmt.Printf("[pont aidros] non démarré : %v\n", err)
		}
	}
	go parallelBridgeWatch(bridgeStop)
	fmt.Printf("Aidros — %s\n%s\nDonnées : %s\nMoteur local : 127.0.0.1:%s ; API existante disponible par preset.\n", displayVersion(), url, AidrosHome(), parallelLocalEnginePort())
	_ = openBrowser(url)
	runTray(url)
	return nil
}
