package aidros

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

var firewallInert bool

const hostLocalOnly = "127.0.0.1"

const hostAllInterfaces = "0.0.0.0"

func engineHost() string {
	h := strings.TrimSpace(ReadConfig()["HOST"])
	if h == "" {
		if parallelBuild() {
			return hostLocalOnly
		}
		return hostAllInterfaces
	}
	return h
}

func lanExposed() bool {
	h := engineHost()
	return h != hostLocalOnly && h != "::1" && !strings.EqualFold(h, "localhost")
}

type netStatus struct {
	Exposed  bool   `json:"exposed"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	URL      string `json:"url"`
	Firewall string `json:"firewall"`
	Hint     string `json:"hint"`
}

func hôteAnnoncéDeLEndpoint() string {
	if !lanExposed() {
		return hostLocalOnly
	}
	return localIP()
}

func networkStatus() netStatus {
	st := netStatus{Exposed: lanExposed(), Host: engineHost(), Port: LLMPort()}
	st.URL = fmt.Sprintf("http://%s:%d/v1", hôteAnnoncéDeLEndpoint(), st.Port)
	st.Firewall = firewallState(st.Port)
	if st.Exposed && st.Firewall == "ferme" {
		st.Hint = firewallManualHint(st.Port)
	}
	return st
}

func setLANExposure(on bool) (netStatus, error) {
	host := hostLocalOnly
	if on {
		host = hostAllInterfaces
	}
	if err := SetConfigKey("HOST", host); err != nil {
		return netStatus{}, err
	}
	port := LLMPort()
	switch {
	case firewallInert:
	case on:
		_ = firewallOpen(port)
	default:
		_ = firewallClose(port)
	}
	return networkStatus(), nil
}

func cmdNetwork(args []string) error {
	sub := "status"
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "on", "off":
		st, err := setLANExposure(sub == "on")
		if err != nil {
			return err
		}
		if st.Exposed {
			fmt.Printf("%s le moteur écoutera sur tout le réseau (%s)\n", green("[ok]"), st.URL)
		} else {
			fmt.Printf("%s le moteur n'écoutera plus que sur cette machine\n", green("[ok]"))
		}
		printNetHint(st)
		fmt.Printf("%s redémarre le moteur pour appliquer : %s\n", dim("[info]"), bold("aidros restart"))
		return nil
	case "status", "":
		st := networkStatus()
		state := dim("cette machine seulement")
		if st.Exposed {
			state = green("tout le réseau")
		}
		fmt.Printf("%s  écoute: %s (HOST=%s, PORT=%d)\n", cyan("Réseau"), state, st.Host, st.Port)
		switch st.Firewall {
		case "ouvert":
			fmt.Printf("  pare-feu : %s\n", green("port autorisé"))
		case "ferme":
			fmt.Printf("  pare-feu : %s\n", yellow("aucune règle pour ce port"))
		default:
			fmt.Printf("  pare-feu : %s\n", dim("non géré par Aidros sur cette plateforme"))
		}
		if st.Exposed {
			fmt.Printf("  endpoint OpenAI : %s\n", bold(st.URL))
		}
		printNetHint(st)
		return nil
	}
	return fmt.Errorf("usage: aidros network [on|off|status]")
}

func printNetHint(st netStatus) {
	if st.Hint != "" {
		fmt.Printf("%s %s\n", yellow("[attention]"), st.Hint)
	}
}

func handleNetwork(w http.ResponseWriter, r *http.Request) {
	if !allowReadOrPost(w, r) {
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			Exposed *bool `json:"exposed"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if req.Exposed != nil {
			st, err := setLANExposure(*req.Exposed)
			if err != nil {
				sendJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			sendJSON(w, 200, map[string]any{"ok": true, "status": st})
			return
		}
	}
	sendJSON(w, 200, map[string]any{"ok": true, "status": networkStatus()})
}
