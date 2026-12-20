package aidros

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
)

const parallelEnginePortDef = "18080"

func parallelEnginePort() string {
	if p := strings.TrimSpace(getStr(bkState, "parallel_engine_port")); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n >= 1025 && n <= 65534 {
			return strconv.Itoa(n)
		}
	}
	if p := strings.TrimSpace(os.Getenv("AJEAN_ENGINE_PORT")); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n >= 1025 && n <= 65534 {
			return strconv.Itoa(n)
		}
	}
	return parallelEnginePortDef
}

func portDeLInterface() string {
	for _, cle := range []string{"AIDROS_UI_PORT", "AJEAN_UI_PORT"} {
		if p := strings.TrimSpace(os.Getenv(cle)); p != "" {
			if n, err := strconv.Atoi(p); err == nil && n >= 1025 && n <= 65534 {
				return strconv.Itoa(n)
			}
		}
	}
	if p := strings.TrimSpace(getStr(bkState, "parallel_ui_port")); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n >= 1025 && n <= 65534 {
			return strconv.Itoa(n)
		}
	}
	return portDefautDeLInterface()
}

const (
	portDefautDuPortable  = "18090"
	portDefautDuClassique = "8090"
)

func portDefautDeLInterface() string {
	if parallelBuild() {
		return portDefautDuPortable
	}
	return portDefautDuClassique
}

func portDeLInterfaceEnEntier() int {
	n, err := strconv.Atoi(portDeLInterface())
	if err != nil || n <= 0 {
		n, _ = strconv.Atoi(portDefautDeLInterface())
	}
	return n
}

var portEcoule atomic.Int64

func noteLePortEcoule(adresse net.Addr) {
	if tcp, ok := adresse.(*net.TCPAddr); ok && tcp.Port > 0 {
		portEcoule.Store(int64(tcp.Port))
	}
}

func portAfficheDeLInterface() int {
	if n := portEcoule.Load(); n > 0 {
		return int(n)
	}
	return portDeLInterfaceEnEntier()
}

func parallelLocalEnginePort() string {
	if p := strings.TrimSpace(ReadConfig()["PORT"]); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			return strconv.Itoa(n)
		}
	}
	return parallelEnginePort()
}

func ensureParallelEnginePort() error {
	want := parallelEnginePort()
	if strings.TrimSpace(ReadConfig()["PORT"]) == want {
		return nil
	}
	return SetConfigKey("PORT", want)
}

func parallelNetworkArgs(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--host" || a == "--port" || a == "-host" || a == "-port" {
			if i+1 < len(args) {
				i++
			}
			continue
		}
		if strings.HasPrefix(a, "--host=") || strings.HasPrefix(a, "--port=") || strings.HasPrefix(a, "-host=") || strings.HasPrefix(a, "-port=") {
			continue
		}
		out = append(out, a)
	}
	return out
}

func normalizeParallelConfig(cfg map[string]string) (map[string]string, error) {
	if isMoeConfig(cfg) && !isStrataMoe(cfg) {
		return nil, fmt.Errorf("Cloud et les anciens moteurs MoE système restent désactivés ; utiliser le moteur MoE Windows portable")
	}
	next := make(map[string]string, len(cfg)+2)
	for k, v := range cfg {
		next[k] = v
	}
	if h := next["HOST"]; h != hostLocalOnly && h != hostAllInterfaces {
		next["HOST"] = hostLocalOnly
	}
	next["PORT"] = parallelEnginePort()
	if isStrataMoe(next) {
		for _, key := range []string{"MOE_CONFIG", "MOE_SOURCE", "MOE_PYTHON"} {
			p := next[key]
			if p == "" {
				return nil, fmt.Errorf("%s absent du preset MoE portable", key)
			}
			if !filepath.IsAbs(p) {
				p = filepath.Join(AidrosHome(), p)
			}
			if err := parallelWritablePath(p); err != nil {
				return nil, err
			}
			rel, err := filepath.Rel(AidrosHome(), p)
			if err != nil {
				return nil, err
			}
			next[key] = rel
		}
		if next["MOE_BACKEND"] != "hip" && next["MOE_BACKEND"] != "cuda" {
			return nil, fmt.Errorf("backend MoE Windows invalide")
		}
	}
	if err := validateEmbeddingPreset(next); err != nil {
		return nil, err
	}
	for _, key := range []string{"MEMORY_EMBED_BIN", "MEMORY_EMBED_MODEL"} {
		if p := next[key]; p != "" {
			if !filepath.IsAbs(p) {
				p = filepath.Join(AidrosHome(), p)
			}
			if err := parallelPackagePath(p); err != nil {
				return nil, err
			}
			rel, err := filepath.Rel(AidrosHome(), p)
			if err != nil {
				return nil, err
			}
			next[key] = rel
		}
	}
	delete(next, extKeyService)
	{
		for _, key := range []string{"BIN", "MODEL", "MMPROJ", "MODEL_DRAFT"} {
			if p := next[key]; filepath.IsAbs(p) {
				if err := parallelWritablePath(p); err != nil {
					if isExternalConfig(next) {
						delete(next, key)
						continue
					}
					return nil, fmt.Errorf("%s : utiliser Copier-Presets pour créer une copie portable (%w)", key, err)
				}
				rel, err := filepath.Rel(AidrosHome(), p)
				if err != nil {
					return nil, err
				}
				next[key] = rel
			}
		}
	}
	if extra := next["EXTRA_ARGS"]; extra != "" {
		args := parallelNetworkArgs(splitArgs(extra))
		for i := range args {
			prefix, value := "", args[i]
			if strings.HasPrefix(value, "-") {
				if p, v, ok := strings.Cut(value, "="); ok {
					prefix, value = p+"=", v
				}
			}
			if filepath.IsAbs(value) {
				if err := parallelWritablePath(value); err != nil {
					return nil, fmt.Errorf("EXTRA_ARGS : copier le fichier dans le dossier portable : %w", err)
				}
				rel, err := filepath.Rel(AidrosHome(), value)
				if err != nil {
					return nil, err
				}
				args[i] = prefix + rel
			}
			args[i] = quoteValue(args[i])
		}
		next["EXTRA_ARGS"] = strings.Join(args, " ")
	}
	return next, nil
}

func resolveParallelConfig(cfg map[string]string) map[string]string {
	next := make(map[string]string, len(cfg))
	for k, v := range cfg {
		next[k] = v
	}
	for _, key := range []string{"BIN", "MODEL", "MMPROJ", "MODEL_DRAFT", "MOE_CONFIG", "MOE_SOURCE", "MOE_PYTHON"} {
		p := next[key]
		if p != "" && !filepath.IsAbs(p) && (key == "BIN" || strings.ContainsAny(p, `/\`)) {
			next[key] = filepath.Join(AidrosHome(), p)
		}
	}
	return next
}

func parallelWritablePath(path string) error {
	return parallelPathUnder(AidrosHome(), path)
}

func parallelPackagePath(path string) error {
	return parallelPathUnder(filepath.Dir(AidrosHome()), path)
}

func parallelPathUnder(base, path string) error {
	root, err := filepath.Abs(base)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if !pathWithin(root, abs) {
		return fmt.Errorf("chemin partagé en lecture seule dans le TEST : %s", path)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	probe := abs
	var missing []string
	for {
		real, e := filepath.EvalSymlinks(probe)
		if e == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				real = filepath.Join(real, missing[i])
			}
			if !pathWithin(realRoot, real) {
				return fmt.Errorf("lien vers un dossier partagé en lecture seule : %s", path)
			}
			return nil
		}
		if !os.IsNotExist(e) {
			return e
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return e
		}
		missing = append(missing, filepath.Base(probe))
		probe = parent
	}
}

func saveParallelSharedPreset(cfg map[string]string) error {
	id := getStr(bkState, "parallel_shared_preset")
	if id != "" {
		body, err := ReadPreset(id)
		if err != nil || !isExternalConfig(parseEnv(body)) {
			id = ""
		}
	}
	id, err := SavePreset(id, "Swift · API existante", formatEnv(cfg))
	if err != nil {
		return err
	}
	if err = putStr(bkState, "parallel_shared_preset", id); err != nil {
		return err
	}
	return putStr(bkState, "active_preset", id)
}
