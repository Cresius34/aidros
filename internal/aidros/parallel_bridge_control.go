package aidros

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
)

const parallelBridgeControlKey = "parallel_bridge_control"

func parallelBridgeControlOn() bool {
	if v := strings.TrimSpace(os.Getenv("AJEAN_BRIDGE_CONTROL")); v != "" {
		return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "on")
	}
	return getBool(bkState, parallelBridgeControlKey)
}

func setParallelBridgeControlOn(on bool) error {
	return putBool(bkState, parallelBridgeControlKey, on)
}

func piloteCanal(r *http.Request) (machine, auteur string) {
	machine = lireEnTeteProtocole(r.Header, canalFromHeader)
	if machine == "" {
		machine = "machine voisine"
	}
	return machine, canalOrigine(r)
}

func controlRoute(p string) bool {
	switch {
	case p == "/v1/presets", strings.HasPrefix(p, "/v1/presets/"):
		return true
	case p == "/v1/mode":
		return true
	}
	return false
}

func handleControl(w http.ResponseWriter, r *http.Request) {
	if !parallelBridgeControlOn() {
		sendJSON(w, http.StatusForbidden, map[string]any{
			"ok":    false,
			"error": "le pilotage à distance est éteint sur ce poste. L'allumer : aidros bridge control on, ou le menu Pont (le basculement d'un preset arrête le moteur en place)",
		})
		return
	}
	switch {
	case r.URL.Path == "/v1/presets" && r.Method == http.MethodGet:
		handleControlPresets(w)
	case r.URL.Path == "/v1/presets/switch" && r.Method == http.MethodPost:
		handleControlSwitch(w, r)
	case r.URL.Path == "/v1/mode" && r.Method == http.MethodGet:
		handleControlModeGet(w)
	case r.URL.Path == "/v1/mode" && r.Method == http.MethodPost:
		handleControlModePost(w, r)
	default:
		sendJSON(w, http.StatusMethodNotAllowed, map[string]any{
			"ok":    false,
			"error": "méthode non admise : GET /v1/presets · POST /v1/presets/switch · GET|POST /v1/mode",
		})
	}
}

func handleControlPresets(w http.ResponseWriter) {
	list, err := ListPresets()
	if err != nil {
		sendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	out := []map[string]any{}
	for _, p := range list {
		item := map[string]any{"id": p.ID, "name": p.Name, "active": p.Active}
		if contenu, err := ReadPreset(p.ID); err == nil {
			cfg := parseEnv(contenu)
			switch {
			case isMoeConfig(cfg):
				item["moe"] = true
				if v := moeMillésimeDe(cfg); v != "" {
					item["moteur"] = v
				}
			case isExternalConfig(cfg):
				item["external"] = true
				if m := strings.TrimSpace(cfg[extKeyModel]); m != "" {
					item["modele"] = m
				}
			}
		}
		out = append(out, item)
	}
	sendJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"presets":       out,
		"moteurs_poses": moteursPosésDuPoste(),
		"attention":     "basculer un preset arrête le moteur en place et redémarre l'application : le pont de ce poste s'éteint le temps du redémarrage",
	})
}

func moteursPosésDuPoste() []string {
	var out []string
	for _, m := range moteursStrataPoses() {
		if m.Complet {
			out = append(out, m.Mill)
		}
	}
	return out
}

func moeMillésimeDe(cfg map[string]string) string {
	for _, k := range []string{"MOE_CONFIG", "MOE_PYTHON", "MOE_SOURCE"} {
		if v := moeMillésimeDuChemin(cfg[k]); v != "" {
			return v
		}
	}
	return ""
}

func moeMillésimeDuChemin(chemin string) string {
	c := strings.ToLower(strings.TrimSpace(chemin))
	if c == "" {
		return ""
	}
	c = strings.ReplaceAll(c, "/", "\\")
	for _, seg := range strings.Split(c, "\\") {
		if !strings.HasPrefix(seg, "strata-") {
			continue
		}
		reste := strings.TrimPrefix(seg, "strata-")
		if i := strings.IndexByte(reste, '-'); i > 0 {
			reste = reste[:i]
		}
		reste = strings.TrimSuffix(reste, "-hip")
		if reste != "" {
			return reste
		}
	}
	return ""
}

func handleControlSwitch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		sendJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "error": "aucun preset désigné : donner son id (GET /v1/presets le rend)",
		})
		return
	}
	machine, auteur := piloteCanal(r)
	nom, err := switchToPresetByID(id)
	if err != nil {
		sendJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	fmt.Printf("%s pilotage du pont : %s (poste « %s ») a basculé le preset sur %s\n",
		green("[ok]"), auteur, machine, nom)
	sendJSON(w, http.StatusOK, map[string]any{
		"ok": true, "preset": nom,
		"effet": "le moteur en place est arrêté, l'application redémarre : le pont de ce poste coupe quelques secondes",
	})
}

func handleControlModeGet(w http.ResponseWriter) {
	sendJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"agent":        parallelBridgeAgentOn(),
		"agent_local":  agentEnabled(),
		"pilotage":     parallelBridgeControlOn(),
		"declenchable": parallelBridgeAgentOn() && agentEnabled(),
	})
}

func handleControlModePost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Agent string `json:"agent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	demande := strings.ToLower(strings.TrimSpace(req.Agent))
	var on bool
	switch demande {
	case "on", "activer", "oui", "1", "vrai", "true":
		on = true
	case "off", "couper", "non", "0", "faux", "false":
		on = false
	default:
		sendJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "error": `agent : "on" ou "off"`,
		})
		return
	}
	machine, auteur := piloteCanal(r)
	if err := setParallelBridgeAgentOn(on); err != nil {
		sendJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	reponse := map[string]any{"ok": true, "agent": on}
	if on && !agentEnabled() {
		reponse["attention"] = "l'autorisation du pont est prise, mais le mode agent de cette machine est éteint : rien ne se déclenchera tant que l'interface n'est pas en mode Projet/Agent"
	}
	fmt.Printf("%s pilotage du pont : agent %s par %s (poste « %s »)\n",
		green("[ok]"), map[bool]string{true: "allumé", false: "éteint"}[on], auteur, machine)
	sendJSON(w, http.StatusOK, reponse)
}
