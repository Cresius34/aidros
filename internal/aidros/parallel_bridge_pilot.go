package aidros

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const peerPilotTimeout = 12 * time.Second

func peerPilotURL(p peerEndpoint, route string) string {
	return completionsBase(p.URL) + route
}

func peerPilotDo(ctx context.Context, p peerEndpoint, method, route string, corps []byte, origine string) ([]byte, int, error) {
	var corpsLecteur io.Reader
	if corps != nil {
		corpsLecteur = bytes.NewReader(corps)
	}
	req, err := http.NewRequestWithContext(ctx, method, peerPilotURL(p, route), corpsLecteur)
	if err != nil {
		return nil, 0, err
	}
	if corps != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set(canalHeader, "1")
	req.Header.Set(canalFromHeader, canalMachineNom())
	req.Header.Set(canalHopHeader, "1")
	if strings.TrimSpace(origine) == "" {
		origine = canalOrigineIA
	}
	req.Header.Set(canalOriginHeader, origine)
	if p.Key != "" {
		req.Header.Set("Authorization", "Bearer "+p.Key)
	}
	resp, err := peerHTTPClient.Do(req)
	if err != nil {
		return nil, 0, peerDiagnose(p, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("lecture de la réponse du voisin %s : %w", p.Name, err)
	}
	return body, resp.StatusCode, nil
}

func peerPresetsDistants(ctx context.Context, p peerEndpoint, origine string) (map[string]any, error) {
	body, code, err := peerPilotDo(ctx, p, http.MethodGet, "/presets", nil, origine)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, peerStatusError(p, code, body)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("voisin %s : sa liste de presets n'est pas du JSON attendu", p.Name)
	}
	return out, nil
}

func peerSwitchDistance(ctx context.Context, p peerEndpoint, id, origine string) (map[string]any, error) {
	corps, _ := json.Marshal(map[string]string{"id": id})
	body, code, err := peerPilotDo(ctx, p, http.MethodPost, "/presets/switch", corps, origine)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, peerStatusError(p, code, body)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("voisin %s : sa réponse au basculement n'est pas du JSON attendu", p.Name)
	}
	return out, nil
}

func peerAgentDistance(ctx context.Context, p peerEndpoint, on bool, origine string) (map[string]any, error) {
	corps, _ := json.Marshal(map[string]string{"agent": map[bool]string{true: "on", false: "off"}[on]})
	body, code, err := peerPilotDo(ctx, p, http.MethodPost, "/mode", corps, origine)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, peerStatusError(p, code, body)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("voisin %s : sa réponse sur le mode n'est pas du JSON attendu", p.Name)
	}
	return out, nil
}

func handlePeerPilot(w http.ResponseWriter, r *http.Request) {
	if !parallelBuild() {
		sendJSON(w, http.StatusForbidden, map[string]any{
			"ok": false, "error": "canal réservé à la version portable de Cresius",
		})
		return
	}
	if r.Method != http.MethodPost {
		sendJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "POST seulement"})
		return
	}
	var in struct {
		Name   string `json:"name"`
		Action string `json:"action"`
		ID     string `json:"id"`
		On     *bool  `json:"on"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err := json.Unmarshal(raw, &in); err != nil {
		sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "JSON invalide"})
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "aucun voisin désigné"})
		return
	}
	p, ok := peerFind(name)
	if !ok {
		sendJSON(w, http.StatusNotFound, map[string]any{
			"ok": false, "error": "voisin inconnu : " + name + " (le déclarer d'abord, page Réglages, section Pont)",
		})
		return
	}

	origine := canalOrigineHumain

	ctx, cancel := context.WithTimeout(context.Background(), peerPilotTimeout)
	defer cancel()

	action := strings.ToLower(strings.TrimSpace(in.Action))
	switch action {
	case "presets":
		out, err := peerPresetsDistants(ctx, p, origine)
		if err != nil {
			sendJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		sendJSON(w, http.StatusOK, out)
		return
	case "switch":
		id := strings.TrimSpace(in.ID)
		if id == "" {
			sendJSON(w, http.StatusBadRequest, map[string]any{
				"ok": false, "error": "aucun preset désigné chez le voisin (l'action presets rend ses id)",
			})
			return
		}
		out, err := peerSwitchDistance(ctx, p, id, origine)
		if err != nil {
			sendJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		fmt.Printf("%s canal : %s a basculé le preset de « %s »\n", green("[ok]"), origine, p.Name)
		sendJSON(w, http.StatusOK, out)
		return
	case "agent":
		if in.On == nil {
			sendJSON(w, http.StatusBadRequest, map[string]any{
				"ok": false, "error": `agent : donner "on" true ou false`,
			})
			return
		}
		out, err := peerAgentDistance(ctx, p, *in.On, origine)
		if err != nil {
			sendJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		fmt.Printf("%s canal : agent de « %s » %s par %s\n", green("[ok]"), p.Name,
			map[bool]string{true: "allumé", false: "éteint"}[*in.On], origine)
		sendJSON(w, http.StatusOK, out)
		return
	default:
		sendJSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": `action : "presets", "switch" (avec id) ou "agent" (avec on)`,
		})
		return
	}
}
