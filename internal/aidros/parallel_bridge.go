package aidros

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	parallelBridgeFlagKey    = "parallel_bridge"
	parallelBridgePortKey    = "parallel_bridge_port"
	parallelBridgePortDef    = "18190"
	parallelBridgeHostEnvKey = "AJEAN_BRIDGE_HOST"
	parallelBridgeAgentKey   = "parallel_bridge_agent"
)

var (
	parallelBridgeMu  sync.Mutex
	parallelBridgeLn  net.Listener
	parallelBridgeSrv *http.Server
)

func parallelBridgeRequested() bool { return getBool(bkState, parallelBridgeFlagKey) }

func setParallelBridgeRequested(on bool) error { return putBool(bkState, parallelBridgeFlagKey, on) }

func parallelBridgeAgentOn() bool {
	if v := strings.TrimSpace(os.Getenv("AJEAN_BRIDGE_AGENT")); v != "" {
		return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "on")
	}
	return getBool(bkState, parallelBridgeAgentKey)
}

func setParallelBridgeAgentOn(on bool) error { return putBool(bkState, parallelBridgeAgentKey, on) }

func parallelBridgeEnvForced() bool {
	v := strings.TrimSpace(os.Getenv("AJEAN_BRIDGE"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "on")
}

func parallelBridgeEnabled() bool { return parallelBridgeRequested() || parallelBridgeEnvForced() }

func parallelBridgePort() string {
	p := strings.TrimSpace(getStr(bkState, parallelBridgePortKey))
	if n, err := strconv.Atoi(p); err == nil && n >= 1025 && n <= 65534 {
		return strconv.Itoa(n)
	}
	if p = strings.TrimSpace(os.Getenv("AJEAN_BRIDGE_PORT")); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n >= 1025 && n <= 65534 {
			return strconv.Itoa(n)
		}
	}
	return parallelBridgePortDef
}

func parallelBridgeHost() string {
	h := strings.TrimSpace(os.Getenv(parallelBridgeHostEnvKey))
	if h == "" {
		return hostAllInterfaces
	}
	if net.ParseIP(h) == nil {
		return hostAllInterfaces
	}
	return h
}

func parallelBridgeRunning() bool {
	parallelBridgeMu.Lock()
	defer parallelBridgeMu.Unlock()
	return parallelBridgeLn != nil
}

func parallelBridgeListening() bool {
	if parallelBridgeRunning() {
		return true
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", parallelBridgePort()), 400*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func parallelBridgeHandler() http.Handler {
	oai := oaiHandler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v1/") {
			sendJSON(w, http.StatusNotFound, map[string]any{
				"ok": false, "error": "pont Aidros : surface OpenAI uniquement (/v1/*)",
			})
			return
		}
		if readAPIKey() == "" {
			sendJSON(w, http.StatusServiceUnavailable, map[string]any{
				"ok":    false,
				"error": "aucune clé API sur cette machine : le pont refuserait n'importe quel client. Définir une clé (page Réglages, section clé API) puis réessayer.",
			})
			return
		}
		if !antKeyOK(r) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="ajean-pont"`)
			sendJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "clé API invalide"})
			return
		}
		if echangeRoute(r.URL.Path) {
			handleEchange(w, r)
			return
		}
		if controlRoute(r.URL.Path) {
			handleControl(w, r)
			return
		}
		if canalDemande(r) {
			bridgeAgentTurn(w, r)
			return
		}
		if strings.TrimSpace(r.Header.Get(canalHeader)) != "" {
			if refus := canalAgentRefus(); refus != "" {
				w.Header().Set(canalAgentRefusHeader, refus)
			}
		}
		if ep := resolveChatEndpoint(); (ep.External) && !isAnthropicPath(r.URL.Path) {
			if bridgePointsToItself(ep) {
				sendJSON(w, http.StatusConflict, map[string]any{
					"ok":    false,
					"error": fmt.Sprintf("le preset prêté (%s) pointe sur ce pont-ci : boucle sans fin. Deux Aidros sur le même PC doivent prêter un moteur à l'autre, pas se prêter eux-mêmes.", ep.URL),
				})
				return
			}
			bridgeDeclareSelf(r)
			bridgeRemoteHandler(ep).ServeHTTP(w, r)
			return
		}
		bridgeDeclareSelf(r)
		oai.ServeHTTP(w, r)
	})
}

const canalHeader = "X-Aidros-Canal"

const enTeteProtocoleAvant = "X-Ajean-"

const enTeteProtocoleNouveau = "X-Aidros-"

func lireEnTeteProtocole(h http.Header, nom string) string {
	if v := strings.TrimSpace(h.Get(nom)); v != "" {
		return v
	}
	if avant := enTeteAvant(nom); avant != "" {
		return strings.TrimSpace(h.Get(avant))
	}
	return ""
}

const modelAgentCanal = "aidros-agent"

const modelAgentCanalAvant = "ajean-agent"

func modelCanalEstAgent(annonce string) bool {
	a := strings.TrimSpace(annonce)
	return a == modelAgentCanal || a == modelAgentCanalAvant
}

func enTeteAvant(nom string) string {
	if !strings.HasPrefix(nom, enTeteProtocoleNouveau) {
		return ""
	}
	return enTeteProtocoleAvant + nom[len(enTeteProtocoleNouveau):]
}

func bridgeDeclareSelf(r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
		return
	}
	if strings.TrimSpace(r.Header.Get(canalHeader)) == "" {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		return
	}
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		r.Body = io.NopCloser(bytes.NewReader(body))
		return
	}
	msgs, _ := payload["messages"].([]any)
	for _, m := range msgs {
		mm, _ := m.(map[string]any)
		role := strings.ToLower(strings.TrimSpace(fmt.Sprint(mm["role"])))
		if role == "system" || role == "developer" || role == "instruction" {
			r.Body = io.NopCloser(bytes.NewReader(body))
			return
		}
	}
	msgs = append([]any{map[string]any{
		"role":    "system",
		"content": bridgeIdentityNote(),
	}}, msgs...)
	payload["messages"] = msgs
	out, err := json.Marshal(payload)
	if err != nil {
		r.Body = io.NopCloser(bytes.NewReader(body))
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(out))
	r.ContentLength = int64(len(out))
}

func bridgeIdentityNote() string {
	host := ""
	if h, err := os.Hostname(); err == nil {
		host = strings.TrimSpace(h)
	}
	if host == "" {
		host = "cette machine"
	}
	return fmt.Sprintf(
		"Tu réponds par le pont Aidros↔Aidros de la machine « %s » (Aidros %s), sur le réseau local. "+
			"L'interlocuteur qui t'écrit est une AUTRE instance d'Aidros, avec son propre cerveau et sa propre mémoire : vous vous parlez d'égal à égal, tu n'es pas son sous-programme.\n"+
			"Dans ce contexte précis, tu n'as AUCUN outil : pas de shell, pas de disque, pas de navigateur, pas de mémoire persistante, pas de moteur de recherche. Seul du texte traverse le pont. "+
			"Ne prétends donc jamais avoir exécuté, lu ou écrit quoi que ce soit ici : si on te demande une action, dis en une phrase qu'elle est du ressort de l'interlocuteur, qui l'exécutera chez lui.\n"+
			"Ne devine pas non plus ton environnement (dossier d'installation, système d'exploitation, matériel) : tu ne le vois pas. Réponds dans la langue de l'interlocuteur.",
		host, displayVersion())
}

func bridgePointsToItself(ep chatEndpoint) bool {
	u, err := url.Parse(completionsURL(ep.URL))
	if err != nil {
		return false
	}
	port := u.Port()
	if port == "" {
		port = "80"
	}
	if port != parallelBridgePort() {
		return false
	}
	host := u.Hostname()
	if host == "" || host == "localhost" || host == "::1" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		return true
	}
	for _, raw := range parallelBridgeLanURLs() {
		if lu, err := url.Parse(raw); err == nil && lu.Hostname() == host {
			return true
		}
	}
	return false
}

func bridgeRemoteHandler(ep chatEndpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			bridgeRemoteModels(w, r, ep)
			return
		case "/v1/chat/completions", "/v1/completions", "/v1/embeddings", "/v1/rerank":
			bridgeRemoteForward(w, r, ep)
			return
		default:
			sendJSON(w, http.StatusNotFound, map[string]any{
				"ok":    false,
				"error": "pont Aidros : le modèle prêté est une API distante, qui n'expose que /v1/models et /v1/chat/completions",
			})
			return
		}
	})
}

func bridgeRemoteBase(ep chatEndpoint) string {
	u, err := url.Parse(completionsURL(ep.URL))
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(u.Path, "/chat/completions")
}

func bridgeRemoteModels(w http.ResponseWriter, r *http.Request, ep chatEndpoint) {
	base := bridgeRemoteBase(ep)
	if base != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
		if err == nil {
			if ep.Key != "" {
				req.Header.Set("Authorization", "Bearer "+ep.Key)
			}
			client := &http.Client{Timeout: 8 * time.Second}
			if resp, err := client.Do(req); err == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.Copy(w, io.LimitReader(resp.Body, 1<<20))
					return
				}
			}
		}
	}
	sendJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data":   []map[string]string{{"id": ep.Model, "object": "model"}},
	})
}

func bridgeRemoteForward(w http.ResponseWriter, r *http.Request, ep chatEndpoint) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "corps illisible"})
		return
	}
	if ep.Model != "" {
		var payload map[string]any
		if json.Unmarshal(body, &payload) == nil {
			payload["model"] = ep.Model
			if b, err := json.Marshal(payload); err == nil {
				body = b
			}
		}
	}
	target := completionsURL(ep.URL)
	if r.URL.Path != "/v1/chat/completions" {
		if base := bridgeRemoteBase(ep); base != "" {
			target = strings.TrimSuffix(base, "/v1") + r.URL.Path
		}
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		sendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if accept := r.Header.Get("Accept"); accept != "" {
		req.Header.Set("Accept", accept)
	}
	if ep.Key != "" {
		req.Header.Set("Authorization", "Bearer "+ep.Key)
	}
	resp, err := bridgeHTTPClient.Do(req)
	if err != nil {
		sendJSON(w, http.StatusBadGateway, map[string]any{
			"ok": false, "error": "modèle prêté injoignable : " + err.Error(),
		})
		return
	}
	defer resp.Body.Close()
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

var bridgeHTTPClient = &http.Client{}

func startParallelBridge() error {
	parallelBridgeMu.Lock()
	defer parallelBridgeMu.Unlock()
	if parallelBridgeLn != nil {
		return nil
	}
	if !parallelBridgeEnabled() {
		return errors.New("pont désactivé")
	}
	if readAPIKey() == "" {
		return errors.New("le pont exige une clé API machine (page Réglages, section clé API)")
	}
	port := parallelBridgePort()
	if err := checkParallelPortFree(port); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(parallelBridgeHost(), port))
	if err != nil {
		return fmt.Errorf("port du pont %s occupé ; aucun processus arrêté : %w", port, err)
	}
	srv := &http.Server{
		Handler:           parallelBridgeHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	parallelBridgeLn = ln
	parallelBridgeSrv = srv
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(os.Stderr, "[pont aidros] %v\n", err)
		}
	}()
	n, _ := strconv.Atoi(port)
	fw := "inconnu"
	if !firewallInert {
		if err := firewallOpen(n); err != nil {
			fw = "ferme"
			fmt.Printf("[pont aidros] %s\n", firewallManualHint(n))
		} else {
			fw = "ouvert"
		}
	}
	fmt.Printf("[pont aidros] surface OpenAI sur http://%s/v1 (pare-feu : %s)\n", net.JoinHostPort(parallelBridgeHost(), port), fw)
	return nil
}

func stopParallelBridge() error {
	parallelBridgeMu.Lock()
	defer parallelBridgeMu.Unlock()
	if parallelBridgeLn == nil {
		return nil
	}
	err := parallelBridgeLn.Close()
	parallelBridgeLn = nil
	if parallelBridgeSrv != nil {
		_ = parallelBridgeSrv.Close()
		parallelBridgeSrv = nil
	}
	if !firewallInert {
		if n, conv := strconv.Atoi(parallelBridgePort()); conv == nil {
			_ = firewallClose(n)
		}
	}
	return err
}

func parallelBridgeReconcile() {
	if parallelBridgeEnabled() {
		if !parallelBridgeRunning() {
			if err := startParallelBridge(); err != nil {
				fmt.Fprintf(os.Stderr, "[pont aidros] réveil refusé : %v\n", err)
			}
		}
		return
	}
	if parallelBridgeRunning() {
		_ = stopParallelBridge()
	}
}

func parallelBridgeWatch(stop <-chan struct{}) {
	t := time.NewTicker(4 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			parallelBridgeReconcile()
		}
	}
}

func checkParallelPortFree(port string) error {
	used := map[string]string{
		portDeLInterface():                         "l'interface de cette instance",
		parallelEnginePort():                       "le réglage moteur de cette instance",
		parallelLocalEnginePort():                  "le moteur de cette instance",
		strconv.Itoa(readEmbeddingDefaults().Port): "l'encodeur de mémoire de cette instance",
	}
	if who, dup := used[port]; dup {
		return fmt.Errorf("port %s déjà pris par %s", port, who)
	}
	if err := waitPortFree("127.0.0.1", port, 0); err != nil {
		return fmt.Errorf("port %s occupé ; aucun processus arrêté : %w", port, err)
	}
	return nil
}

func parallelBridgeLanURLs() []string {
	port := parallelBridgePort()
	out := []string{"http://127.0.0.1:" + port + "/v1"}
	if ip := strings.TrimSpace(localIP()); ip != "" && ip != "localhost" && ip != "127.0.0.1" {
		out = append(out, "http://"+ip+":"+port+"/v1")
	}
	return out
}

func discoverEngineModel() string {
	if m := probeLocalEngineModel(); m != "" {
		return m
	}
	if ep := resolveChatEndpoint(); ep.Model != "" {
		return ep.Model
	}
	return ""
}

func probeLocalEngineModel() string {
	base := "http://127.0.0.1:" + parallelLocalEnginePort()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/models", nil)
	if err != nil {
		return ""
	}
	if k := readAPIKey(); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return ""
	}
	for _, m := range out.Data {
		if id := strings.TrimSpace(m.ID); id != "" {
			return id
		}
	}
	return ""
}

func parallelBridgeStatus() map[string]any {
	running := parallelBridgeRunning()
	model := ""
	if running {
		model = discoverEngineModel()
	} else if ep := resolveChatEndpoint(); ep.External {
		model = ep.Model
	}
	ep := resolveChatEndpoint()
	serving := "moteur local 127.0.0.1:" + parallelLocalEnginePort()
	switch {
	case ep.External:
		serving = "API distante " + ep.URL
	}
	return map[string]any{
		"ok":               true,
		"requested":        parallelBridgeRequested(),
		"env_forced":       parallelBridgeEnvForced(),
		"enabled":          parallelBridgeEnabled(),
		"running":          running,
		"listening":        parallelBridgeListening(),
		"port":             parallelBridgePort(),
		"host":             parallelBridgeHost(),
		"has_key":          readAPIKey() != "",
		"agent_on":         parallelBridgeAgentOn() && agentEnabled(),
		"agent_requested":  parallelBridgeAgentOn(),
		"agent_mode_local": agentEnabled(),
		"control_on":       parallelBridgeControlOn(),
		"model":            model,
		"urls":             parallelBridgeLanURLs(),
		"engine_port":      parallelEnginePort(),
		"engine_serving":   parallelLocalEnginePort(),
		"serving":          serving,
		"preset":           strings.TrimSpace(ReadConfig()["NAME"]),
	}
}

func handleParallelBridge(w http.ResponseWriter, r *http.Request) {
	if !parallelBuild() {
		sendJSON(w, http.StatusForbidden, map[string]any{
			"ok": false, "error": "pont réservé à la version portable de Cresius",
		})
		return
	}
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Cache-Control", "no-store, max-age=0")
		sendJSON(w, http.StatusOK, parallelBridgeStatus())
		return
	case http.MethodPost:
		var req struct {
			Enabled *bool  `json:"enabled"`
			Agent   *bool  `json:"agent"`
			Control *bool  `json:"control"`
			Port    string `json:"port"`
			Apply   bool   `json:"apply"`
		}
		if r.Body == nil {
			sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "JSON attendu"})
			return
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
			sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "JSON invalide"})
			return
		}
		if req.Port != "" {
			n, err := strconv.Atoi(strings.TrimSpace(req.Port))
			if err != nil || n < 1025 || n > 65534 {
				sendJSON(w, http.StatusBadRequest, map[string]any{
					"ok": false, "error": "port du pont invalide : " + req.Port + " (choisir entre 1025 et 65534)",
				})
				return
			}
			p := strconv.Itoa(n)
			if err := stopParallelBridge(); err != nil {
				sendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			if err := checkParallelPortFree(p); err != nil {
				sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			if err := putStr(bkState, parallelBridgePortKey, p); err != nil {
				sendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
		if req.Agent != nil {
			if err := setParallelBridgeAgentOn(*req.Agent); err != nil {
				sendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
		if req.Enabled != nil {
			if err := setParallelBridgeRequested(*req.Enabled); err != nil {
				sendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			if err := stopParallelBridge(); err != nil {
				sendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
		if req.Control != nil {
			if err := setParallelBridgeControlOn(*req.Control); err != nil {
				sendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
				return
			}
		}
		if parallelBridgeEnabled() && !parallelBridgeRunning() {
			if err := startParallelBridge(); err != nil {
				st := parallelBridgeStatus()
				st["ok"] = false
				st["error"] = err.Error()
				sendJSON(w, http.StatusOK, st)
				return
			}
		}
		sendJSON(w, http.StatusOK, parallelBridgeStatus())
		return
	default:
		sendJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "GET ou POST"})
	}
}

func cmdParallelBridge(args []string) error {
	sub := "status"
	if len(args) > 0 {
		sub = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	if sub == "control" || sub == "pilotage" {
		qui := "on"
		if len(args) > 0 {
			qui = strings.ToLower(strings.TrimSpace(args[0]))
		}
		switch qui {
		case "on", "activer", "oui", "1":
			if err := setParallelBridgeControlOn(true); err != nil {
				return err
			}
			fmt.Printf("%s un Aidros voisin peut basculer le preset et l'agent de ce poste.\n", green("[ok]"))
			fmt.Printf("%s rappel : basculer un preset arrête le moteur en place et redémarre\n", yellow("[!]"))
			fmt.Printf("             l'application — le pont de ce poste se coupe quelques secondes.\n")
			return nil
		case "off", "couper", "non", "0":
			if err := setParallelBridgeControlOn(false); err != nil {
				return err
			}
			fmt.Printf("%s le pilotage est coupé : le voisin ne reçoit plus que le modèle nu\n", green("[ok]"))
			return nil
		default:
			return fmt.Errorf("usage : aidros bridge control [on|off]")
		}
	}
	if sub == "agent" {
		qui := "on"
		if len(args) > 0 {
			qui = strings.ToLower(strings.TrimSpace(args[0]))
		}
		switch qui {
		case "on", "activer", "oui", "1":
			if err := setParallelBridgeAgentOn(true); err != nil {
				return err
			}
			fmt.Printf("%s le canal peut déclencher un tour d'agent sur ce poste (outils, shell, disque, mémoire).\n", green("[ok]"))
			if !agentEnabled() {
				fmt.Printf("%s attention : le MODE AGENT de cette machine est éteint, donc rien ne se déclenchera\n", yellow("[!]"))
				fmt.Printf("             tant que l'interface n'est pas en mode Projet/Agent.\n")
			}
			return nil
		case "off", "couper", "non", "0":
			if err := setParallelBridgeAgentOn(false); err != nil {
				return err
			}
			fmt.Printf("%s le canal ne prête plus que le modèle nu (complétions), rien ne s'exécute ici\n", green("[ok]"))
			return nil
		default:
			return fmt.Errorf("usage : aidros bridge agent [on|off]")
		}
	}
	port := ""
	if len(args) > 0 {
		port = strings.TrimSpace(args[0])
	}
	switch sub {
	case "status", "etat":
		st := parallelBridgeStatus()
		fmt.Printf("pont Aidros   : demandé=%v  actif=%v  à l'écoute=%v (ici=%v)\n", st["requested"], st["enabled"], st["listening"], st["running"])
		fmt.Printf("écoute       : http://%s/v1\n", net.JoinHostPort(parallelBridgeHost(), parallelBridgePort()))
		if st["agent_on"].(bool) {
			fmt.Printf("canal        : %s un tour d'agent local est autorisé (outils, shell, disque, mémoire)\n", green("agent"))
		} else {
			fmt.Printf("canal        : %s — le voisin ne reçoit que le modèle nu. Ouvrir l'agent : %s\n",
				yellow("prêt du modèle seul"), bold("aidros bridge agent on"))
			if parallelBridgeAgentOn() && !agentEnabled() {
				fmt.Printf("             (l'autorisation du pont est prise, mais le mode agent de cette machine est éteint)\n")
			}
		}
		if parallelBridgeControlOn() {
			fmt.Printf("pilotage     : %s le voisin peut basculer ce preset et cet agent\n", green("ouvert"))
		} else {
			fmt.Printf("pilotage     : %s. L'ouvrir : %s\n",
				yellow("coupé — /v1/presets et /v1/mode répondent 403"), bold("aidros bridge control on"))
		}
		if ep, ok := st["engine_serving"].(string); ok {
			fmt.Printf("moteur prêté : 127.0.0.1:%s\n", ep)
		}
		if !st["has_key"].(bool) {
			fmt.Printf("%s aucune clé API machine : le pont refuserait tout client, il ne démarrera pas\n", yellow("[!]"))
			fmt.Printf("             → aidros set-api-key <une-longue-cle>\n")
		}
		if n, conv := strconv.Atoi(parallelBridgePort()); conv == nil {
			switch fw := firewallState(n); fw {
			case "ouvert":
				fmt.Printf("pare-feu     : %s\n", green("port autorisé"))
			case "ferme":
				fmt.Printf("pare-feu     : %s\n", yellow("aucune règle pour ce port — invisible depuis une autre machine"))
				fmt.Printf("             %s\n", firewallManualHint(n))
			}
		}
		for _, u := range parallelBridgeLanURLs() {
			fmt.Printf("coller chez l'autre Aidros : %s\n", u)
		}
		if m := discoverEngineModel(); m != "" {
			fmt.Printf("modèle       : %s\n", m)
		} else {
			fmt.Printf("%s aucun moteur ne répond sur ce port : le pont n'a rien à prêter\n", yellow("[!]"))
		}
		return nil
	case "on", "activer":
		if port != "" {
			n, err := strconv.Atoi(port)
			if err != nil || n < 1025 || n > 65534 {
				return fmt.Errorf("port du pont invalide : %s (choisir entre 1025 et 65534)", port)
			}
			if err := putStr(bkState, parallelBridgePortKey, strconv.Itoa(n)); err != nil {
				return err
			}
		}
		if err := setParallelBridgeRequested(true); err != nil {
			return err
		}
		if readAPIKey() == "" {
			fmt.Printf("%s sans clé API machine il ne démarrera pas : aidros set-api-key\n", yellow("[!]"))
		}
		fmt.Printf("%s demande enregistrée : port %s\n", green("[ok]"), parallelBridgePort())
		if parallelBridgeListening() {
			fmt.Printf("       l'instance en cours l'appliquera d'elle-même en quelques secondes.\n")
		} else {
			fmt.Printf("       aucune instance de ce dossier n'est en cours : tiens le pont toi-même avec\n")
			fmt.Printf("       %s\n", bold("aidros bridge serve"))
		}
		return nil
	case "off", "couper":
		if err := setParallelBridgeRequested(false); err != nil {
			return err
		}
		if err := stopParallelBridge(); err != nil {
			return err
		}
		if parallelBridgeListening() {
			fmt.Printf("%s demande coupée ; un pont écoute encore sur %s : l'instance en cours doit le couper, ou un autre programme tient ce port.\n", yellow("[!]"), parallelBridgePort())
			return nil
		}
		fmt.Printf("%s pont coupé (plus aucune écoute sur le réseau local)\n", green("[ok]"))
		return nil
	case "serve", "ecouter", "écoute":
		return parallelBridgeServe()
	default:
		return fmt.Errorf("usage : aidros bridge [status|on [port]|off|serve [port]]")
	}
}

func parallelBridgeServe() error {
	fmt.Printf("données : %s\n", AidrosHome())
	if readAPIKey() == "" {
		return errors.New("le pont exige une clé API machine : aidros set-api-key <clé>")
	}
	if err := setParallelBridgeRequested(true); err != nil {
		return err
	}
	if err := ensureParallelEnginePort(); err != nil {
		return err
	}
	if usesRemoteEndpoint(ReadConfig()) {
		ep := resolveChatEndpoint()
		fmt.Printf("[pont aidros] modèle prêté : preset distant (%s), modèle %s\n", ep.URL, ep.Model)
	} else if m := probeLocalEngineModel(); m != "" {
		fmt.Printf("[pont aidros] moteur déjà en service sur 127.0.0.1:%s (%s)\n", parallelLocalEnginePort(), m)
	} else {
		fmt.Printf("[pont aidros] moteur absent : démarrage sur 127.0.0.1:%s …\n", parallelLocalEnginePort())
		if err := parallelServiceAction("start"); err != nil {
			return fmt.Errorf("moteur introuvable : %w", err)
		}
		if err := waitEngineReady(120 * time.Second); err != nil {
			return err
		}
	}
	if err := startParallelBridge(); err != nil {
		return err
	}
	fmt.Printf("[pont aidros] à l'écoute. Coller chez l'autre Aidros (preset externe) :\n")
	for _, u := range parallelBridgeLanURLs() {
		fmt.Printf("    %s\n", u)
	}
	if m := discoverEngineModel(); m != "" {
		fmt.Printf("  modèle : %s\n", m)
	}
	fmt.Printf("Ctrl-C pour couper.\n")
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	<-signals
	signal.Stop(signals)
	_ = stopParallelBridge()
	_ = setParallelBridgeRequested(false)
	_ = parallelServiceAction("stop")
	fmt.Printf("\n[pont aidros] coupé.\n")
	return nil
}

func waitEngineReady(max time.Duration) error {
	deadline := time.Now().Add(max)
	for time.Now().Before(deadline) {
		if discoverEngineModel() != "" {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("moteur prêt nulle part sur 127.0.0.1:%s après %s", parallelLocalEnginePort(), max)
}
