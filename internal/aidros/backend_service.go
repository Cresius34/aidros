package aidros

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	svcKeyCmd     = "SERVICE_CMD"
	svcKeyWorkdir = "SERVICE_WORKDIR"
	svcKeyEnv     = "SERVICE_ENV"
)

func serviceCmdOf(cfg map[string]string) string {
	if !isExternalConfig(cfg) {
		return ""
	}
	return strings.TrimSpace(cfg[svcKeyCmd])
}

func usesRemoteEndpoint(cfg map[string]string) bool {
	return isExternalConfig(cfg) && serviceCmdOf(cfg) == ""
}

func presetServiceAction(action string) string {
	if (action == "start" || action == "restart") && usesRemoteEndpoint(ReadConfig()) {
		return "stop"
	}
	return action
}

var rePortFlag = regexp.MustCompile(`^(?:--port|-p)(?:=(\d+))?$`)

func portFromCommand(cmd string) string {
	toks := splitArgs(cmd)
	for i, a := range toks {
		m := rePortFlag.FindStringSubmatch(a)
		if m == nil {
			continue
		}
		if m[1] != "" {
			return m[1]
		}
		if i+1 < len(toks) {
			if _, err := fmt.Sscanf(toks[i+1], "%d", new(int)); err == nil {
				return toks[i+1]
			}
		}
	}
	return ""
}

func serviceURLFromCommand(cmd string) string {
	if p := portFromCommand(cmd); p != "" {
		return "http://127.0.0.1:" + p + "/v1"
	}
	return ""
}

func extBaseURL(cfg map[string]string) string {
	if u := strings.TrimSpace(cfg[extKeyURL]); u != "" {
		return u
	}
	if cmd := serviceCmdOf(cfg); cmd != "" {
		return serviceURLFromCommand(cmd)
	}
	return ""
}

func serviceKeyFromCommand(cmd string) string {
	toks := splitArgs(cmd)
	for i, a := range toks {
		if v, ok := strings.CutPrefix(a, "--api-key="); ok {
			return v
		}
		if a == "--api-key" && i+1 < len(toks) {
			return toks[i+1]
		}
	}
	return ""
}

func extAPIKey(cfg map[string]string) string {
	if k := strings.TrimSpace(cfg[extKeyToken]); k != "" {
		return k
	}
	if cmd := serviceCmdOf(cfg); cmd != "" {
		return serviceKeyFromCommand(cmd)
	}
	return ""
}

func parseServiceEnv(s string) ([]string, error) {
	var out []string
	for _, kv := range splitArgs(s) {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("variable d'environnement invalide : %q (attendu CLE=valeur)", kv)
		}
		out = append(out, kv)
	}
	return out, nil
}

func serviceProgram(cmd string) (string, []string, error) {
	args := splitArgs(cmd)
	if len(args) == 0 {
		return "", nil, fmt.Errorf("commande du service vide")
	}
	bin, err := exec.LookPath(args[0])
	if err != nil {
		return "", nil, fmt.Errorf("programme introuvable : %s (chemin complet, ou présent dans le PATH du service)", args[0])
	}
	return bin, args, nil
}

func serveServiceCmd(cfg map[string]string, cmd string) error {
	bin, args, err := serviceProgram(cmd)
	if err != nil {
		return err
	}
	if extBaseURL(cfg) == "" {
		return fmt.Errorf("adresse de l'API du service inconnue : la commande n'indique pas de port (--port), renseigne l'adresse dans le preset")
	}
	env, err := parseServiceEnv(cfg[svcKeyEnv])
	if err != nil {
		return err
	}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		_ = os.Setenv(k, v)
	}
	if v := cfg["CUDA_VISIBLE_DEVICES"]; v != "" {
		_ = os.Setenv("CUDA_VISIBLE_DEVICES", v)
		_ = os.Setenv("CUDA_DEVICE_ORDER", "PCI_BUS_ID")
	}
	dir := strings.TrimSpace(cfg[svcKeyWorkdir])
	if dir == "" {
		dir = AidrosHome()
	}
	if err := os.Chdir(dir); err != nil {
		return fmt.Errorf("dossier de travail du service : %w", err)
	}
	if port := portFromCommand(cmd); port != "" {
		if err := waitPortFree("127.0.0.1", port, 5*time.Second); err != nil {
			return err
		}
	}
	fmt.Fprintf(os.Stderr, "[aidros serve] service système : %s\n", engineCmdline(args))
	_ = putBytes(bkState, engineCmdlineKey, []byte(engineCmdline(args)))
	args[0] = bin
	return execServer(bin, args)
}

func serviceAPIAnswers(cfg map[string]string) bool {
	api := strings.TrimSuffix(completionsURL(extBaseURL(cfg)), "/chat/completions")
	if api == "" {
		return false
	}
	root := strings.TrimSuffix(api, "/v1")
	key := extAPIKey(cfg)
	for _, u := range []string{root + "/health", api + "/models"} {
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			return false
		}
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := extHealthClient.Do(req)
		if err != nil {
			return false
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return true
		}
	}
	return false
}

func serviceCmdReady(cfg map[string]string) bool {
	return serviceCmdOf(cfg) != "" && serviceAPIAnswers(cfg)
}

var (
	svcModelMu    sync.Mutex
	svcModelCache = map[string]string{}
)

func serviceFirstModel(cfg map[string]string) string {
	api := strings.TrimSuffix(completionsURL(extBaseURL(cfg)), "/chat/completions")
	if api == "" {
		return "default"
	}
	svcModelMu.Lock()
	m := svcModelCache[api]
	svcModelMu.Unlock()
	if m != "" {
		return m
	}
	req, err := http.NewRequest("GET", api+"/models", nil)
	if err != nil {
		return "default"
	}
	if key := extAPIKey(cfg); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := extHealthClient.Do(req)
	if err != nil {
		return "default"
	}
	defer resp.Body.Close()
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&list) != nil || len(list.Data) == 0 || list.Data[0].ID == "" {
		return "default"
	}
	svcModelMu.Lock()
	svcModelCache[api] = list.Data[0].ID
	svcModelMu.Unlock()
	return list.Data[0].ID
}
