package aidros

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	peersStateKey       = "parallel_peers"
	peerThreadKeyPrefix = "parallel_peer_thread:"
	peerThreadMax       = 12
	peerAskTimeout      = 20 * time.Minute
	peerProbeTimeout    = 12 * time.Second
)

type peerEndpoint struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Key   string `json:"key"`
	Model string `json:"model,omitempty"`
}

type peerThreadMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func peerThreadKey(p peerEndpoint) string {
	h := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(p.URL))))
	return peerThreadKeyPrefix + hex.EncodeToString(h[:8])
}

func loadPeers() []peerEndpoint {
	raw := getStr(bkState, peersStateKey)
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []peerEndpoint
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func savePeers(peers []peerEndpoint) error {
	if len(peers) == 0 {
		return putStr(bkState, peersStateKey, "")
	}
	b, err := json.Marshal(peers)
	if err != nil {
		return err
	}
	return putStr(bkState, peersStateKey, string(b))
}

func peerConfigured() bool { return len(loadPeers()) > 0 }

func peerFind(name string) (peerEndpoint, bool) {
	peers := loadPeers()
	if len(peers) == 0 {
		return peerEndpoint{}, false
	}
	name = strings.TrimSpace(name)
	if name == "" {
		if len(peers) == 1 {
			return peers[0], true
		}
		return peerEndpoint{}, false
	}
	for _, p := range peers {
		if strings.EqualFold(p.Name, name) {
			return p, true
		}
	}
	for _, p := range peers {
		if strings.HasPrefix(strings.ToLower(p.Name), strings.ToLower(name)) {
			return p, true
		}
	}
	if n, err := strconv.Atoi(name); err == nil && n >= 1 && n <= len(peers) {
		return peers[n-1], true
	}
	return peerEndpoint{}, false
}

func peerAddDeclared(name, rawURL, key, model string) (peerEndpoint, error) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return peerEndpoint{}, errors.New("url du voisin requise (http://192.168.1.98:18190/v1)")
	}
	if !strings.Contains(u, "://") {
		u = "http://" + u
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return peerEndpoint{}, fmt.Errorf("url invalide : %s (http:// ou https:// attendu)", rawURL)
	}
	if !strings.Contains(strings.TrimPrefix(strings.TrimPrefix(u, "http://"), "https://"), "/") {
		u += "/v1"
	}
	if _, err := http.NewRequest(http.MethodGet, completionsURL(u), nil); err != nil {
		return peerEndpoint{}, fmt.Errorf("url invalide : %s", err)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = strings.TrimPrefix(strings.TrimPrefix(u, "http://"), "https://")
	}
	peers := loadPeers()
	p := peerEndpoint{Name: name, URL: strings.TrimRight(u, "/"), Key: strings.TrimSpace(key), Model: strings.TrimSpace(model)}
	for i, q := range peers {
		if strings.EqualFold(q.Name, p.Name) {
			peers[i] = p
			return p, savePeers(peers)
		}
	}
	peers = append(peers, p)
	return p, savePeers(peers)
}

func peerRemove(name string) (string, error) {
	peers := loadPeers()
	p, ok := peerFind(name)
	if !ok {
		return "", errors.New("voisin inconnu")
	}
	out := peers[:0]
	for _, q := range peers {
		if !strings.EqualFold(q.Name, p.Name) {
			out = append(out, q)
		}
	}
	if err := savePeers(out); err != nil {
		return "", err
	}
	_ = putStr(bkState, peerThreadKey(p), "")
	return p.Name, nil
}

func peerThread(p peerEndpoint) []peerThreadMessage {
	raw := getStr(bkState, peerThreadKey(p))
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []peerThreadMessage
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func savePeerThread(p peerEndpoint, thread []peerThreadMessage) error {
	if len(thread) > peerThreadMax {
		thread = thread[len(thread)-peerThreadMax:]
	}
	if len(thread) == 0 {
		return putStr(bkState, peerThreadKey(p), "")
	}
	b, err := json.Marshal(thread)
	if err != nil {
		return err
	}
	return putStr(bkState, peerThreadKey(p), string(b))
}

func peerForget(p peerEndpoint) error { return putStr(bkState, peerThreadKey(p), "") }

func peerProbe(ctx context.Context, p peerEndpoint) ([]string, error) {
	u, err := http.NewRequestWithContext(ctx, http.MethodGet, completionsBase(p.URL)+"/models", nil)
	if err != nil {
		return nil, err
	}
	if p.Key != "" {
		u.Header.Set("Authorization", "Bearer "+p.Key)
	}
	resp, err := peerHTTPClient.Do(u)
	if err != nil {
		return nil, peerDiagnose(p, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, peerStatusError(p, resp.StatusCode, body)
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("réponse inattendue du voisin %s : %s", p.Name, strings.TrimSpace(string(body)))
	}
	ids := make([]string, 0, len(out.Data))
	for _, d := range out.Data {
		if d.ID != "" {
			ids = append(ids, d.ID)
		}
	}
	return ids, nil
}

func completionsBase(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if strings.HasSuffix(u, "/chat/completions") {
		return strings.TrimSuffix(u, "/chat/completions")
	}
	if strings.HasSuffix(u, "/v1") {
		return u
	}
	return u + "/v1"
}

func peerAsk(ctx context.Context, p peerEndpoint, message, origine string) (string, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return "", errors.New("message vide")
	}
	model := p.Model
	if model == "" {
		if ids, err := peerProbe(ctx, p); err == nil && len(ids) > 0 {
			model = ids[0]
		} else {
			model = "aidros"
		}
	}
	thread := append(peerThread(p), peerThreadMessage{Role: "user", Content: message})
	payload, _ := json.Marshal(map[string]any{"model": model, "messages": thread, "stream": false})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, completionsURL(p.URL), bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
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
		return "", peerDiagnose(p, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", fmt.Errorf("lecture de la réponse du voisin %s : %w", p.Name, err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", peerStatusError(p, resp.StatusCode, body)
	}
	var out struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("réponse illisible du voisin %s : %s", p.Name, strings.TrimSpace(string(body)))
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("le voisin %s n'a rien répondu", p.Name)
	}
	reply := strings.TrimSpace(out.Choices[0].Message.Content)
	if reply == "" {
		return "", fmt.Errorf("le voisin %s a répondu vide", p.Name)
	}
	if err := savePeerThread(p, append(thread, peerThreadMessage{Role: "assistant", Content: reply})); err != nil {
		return reply, fmt.Errorf("réponse reçue mais le souvenir du canal n'a pas pu être écrit : %w", err)
	}
	facon, detail := "modèle nu", ""
	if modelCanalEstAgent(out.Model) {
		facon = "agent"
	} else if refus := peerRefusCanal(lireEnTeteProtocole(resp.Header, canalAgentRefusHeader)); refus != "" {
		detail = refus
	}
	return fmt.Sprintf("[Réponse du canal Aidros↔Aidros · voisin « %s » · il a répondu par son %s%s] %s",
		p.Name, facon, detail, reply), nil
}

func peerRefusCanal(valeur string) string {
	v := strings.ToLower(strings.TrimSpace(valeur))
	if v == "" {
		return ""
	}
	var gestes []string
	if strings.Contains(v, "bridge_agent=off") {
		gestes = append(gestes, "l'autorisation du canal est éteinte (`aidros bridge agent on`)")
	}
	if strings.Contains(v, "agent_mode=off") {
		gestes = append(gestes, "le mode agent de cette machine est éteint (Projet/Agent dans l'interface)")
	}
	if len(gestes) == 0 {
		return fmt.Sprintf(", refusé par son pont : %s", v)
	}
	return fmt.Sprintf(" — son tour d'agent n'est pas déclenché, chez lui : %s. Tant que ce n'est pas fait, "+
		"ce voisin ne peut ni lire ses propres journaux ni lancer ses outils.", strings.Join(gestes, " ET "))
}

var peerHTTPClient = &http.Client{}

func peerDiagnose(p peerEndpoint, err error) error {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "no such host"):
		return fmt.Errorf("voisin %s : nom %s introuvable sur le réseau local", p.Name, p.URL)
	case strings.Contains(msg, "refused"):
		return fmt.Errorf("voisin %s : %s refuse la connexion — le pont est-il ouvert là-bas (aidros bridge on) et le bon port ?", p.Name, p.URL)
	case strings.Contains(msg, "timeout"), strings.Contains(msg, "deadline"):
		return fmt.Errorf("voisin %s : pas de réponse — pare-feu ou machine éteinte ? (%s)", p.Name, p.URL)
	default:
		return fmt.Errorf("voisin %s injoignable : %w", p.Name, err)
	}
}

func peerStatusError(p peerEndpoint, code int, body []byte) error {
	trimmed := strings.TrimSpace(string(body))
	switch code {
	case http.StatusUnauthorized:
		return fmt.Errorf("voisin %s : clé API refusée. La clé du canal doit être celle de la machine qui prête (aidros set-api-key là-bas, puis aidros peer add %s <url> <clé>)", p.Name, p.Name)
	case http.StatusServiceUnavailable:
		return fmt.Errorf("voisin %s : son pont refuse de servir — %s", p.Name, bridgeErrorOf(trimmed))
	case http.StatusConflict:
		return fmt.Errorf("voisin %s : %s", p.Name, bridgeErrorOf(trimmed))
	case http.StatusNotFound:
		return fmt.Errorf("voisin %s : %s répond mais ce n'est pas un pont Aidros (surface /v1/* attendue)", p.Name, p.URL)
	case http.StatusForbidden:
		return fmt.Errorf("voisin %s : %s — chez l'appelant : reformuler une demande que ton interlocuteur peut traiter avec le seul texte, ou lui demander d'ouvrir son agent (aidros bridge agent on)", p.Name, bridgeErrorOf(trimmed))
	case http.StatusLoopDetected:
		return fmt.Errorf("voisin %s : la demande a déjà fait %s et personne au bout de la chaîne ne peut la traiter. C'est probablement CHEZ TOI qu'elle doit être traitée : la traiter avec tes outils plutôt que la relayer", p.Name, "deux sauts")
	default:
		return fmt.Errorf("voisin %s : statut %d — %s", p.Name, code, bridgeErrorOf(trimmed))
	}
}

func bridgeErrorOf(raw string) string {
	var v struct {
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(raw), &v) == nil && strings.TrimSpace(v.Error) != "" {
		return v.Error
	}
	if raw == "" {
		return "aucun détail"
	}
	if len(raw) > 300 {
		return raw[:300] + "…"
	}
	return raw
}

func peerOrigineCLI() string {
	if strings.TrimSpace(os.Getenv("AJEAN_AGENT_TURN")) != "" {
		return canalOrigineIA
	}
	return canalOrigineHumain
}

func peerTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "peer",
			Description: "Talk to ANOTHER Aidros on this local network, through the Aidros↔Aidros bridge. Each side keeps its own brain: this is a channel between two AIs, not a borrowed model. What the peer can do depends on ITS OWN setting, and you cannot tell from here — so read its answer, do not assume. If its agent mode is ON, your message starts a real agent turn on that machine: it answers with its own tools, its own memory and its own project, so it CAN read its logs, run its commands and check its own files — and it never sees your disk, only what it writes back. If its agent mode is OFF, the bridge only lends its raw model: no tools, no disk, no shell there, and a claim of having run something would be confabulation. Either way nothing of yours is executed remotely and nothing of theirs is shared automatically. AUTHORSHIP IS MACHINERY, NOT YOURS TO CLAIM: every message you send is stamped as coming from YOU (an AI), and a human's own words reach a peer only through the local command line, stamped as human. So never dress up your own request as a human order, and NEVER relay a local imperative as if it were an instruction to the peer: if the human here tells you to stop, reset or delete something, that concerns THIS machine and you act on it here (or not at all) — it is not an order to send next door. If you must pass along words that were not yours, quote them and say whose they were, inside the message. Their answer reaches you tagged [Réponse du canal Aidros↔Aidros … · il a répondu par son agent/modele nu], yours arrives on their side tagged [Canal Aidros↔Aidros …] — so neither of you can confuse a peer with the human sitting at the keyboard. Their agent may also refuse: a turn already running on their machine, their conversation « Aidros » open, or a request relayed too many times. The last exchanges with that peer are kept and resent, so the conversation continues. Never call this tool to answer a message that itself came from the channel — it bounces the question back and the two of you loop. list: which peers exist. status: what a peer lends (models, whether it answers). ask: send a message and get the answer. forget: drop the shared history without removing the peer.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":    map[string]any{"type": "string", "enum": []string{"list", "status", "ask", "forget", "files", "send", "get", "drop"}, "description": "Default list. files/send/get/drop move FILES through the bridge; the rest move text."},
					"peer":      map[string]any{"type": "string", "description": "Peer name (or its number from list). Omit when there is only one peer."},
					"message":   map[string]any{"type": "string", "description": "What to say to that peer (ask)."},
					"fichier":   map[string]any{"type": "string", "description": "send: LOCAL path of the file to deposit in the peer's exchange folder (data/echange). Max 32 MiB. The path is read on THIS machine; only its base name crosses."},
					"nom":       map[string]any{"type": "string", "description": "get/drop: the file NAME inside the PEER's exchange folder, exactly as `files` reported it. A flat name — no slash, no backslash, no leading dot."},
					"remplacer": map[string]any{"type": "boolean", "description": "send: overwrite a file the peer already has under that name. Without it the peer answers 409 and nothing is destroyed. Ask before setting it."},
				},
			},
		},
	}
}

func runPeerTool(args map[string]any) string {
	if canalTurnActive.Load() > 0 {
		return canalPeerCoupé()
	}
	act, _ := args["action"].(string)
	who, _ := args["peer"].(string)
	act = strings.ToLower(strings.TrimSpace(act))
	if act == "" {
		if m, _ := args["message"].(string); strings.TrimSpace(m) != "" {
			act = "ask"
		} else {
			act = "list"
		}
	}
	peers := loadPeers()
	if act == "list" {
		if len(peers) == 0 {
			return "[ok] aucun voisin déclaré. Un canal se déclare à la main : aidros peer add <nom> <http://hote:18190/v1> <clé>, ou la carte « Réseau des Aidros »."
		}
		var b strings.Builder
		fmt.Fprintf(&b, "voisins déclarés (%d) — chacun a son propre cerveau, le canal ne fait que transporter le texte :\n", len(peers))
		for i, p := range peers {
			fmt.Fprintf(&b, "  %d. %s → %s", i+1, p.Name, p.URL)
			if p.Model != "" {
				fmt.Fprintf(&b, " (modèle déclaré : %s)", p.Model)
			}
			if n := len(peerThread(p)); n > 0 {
				fmt.Fprintf(&b, " · canal en cours, %d messages en souvenir", n)
			}
			b.WriteString("\n")
		}
		return strings.TrimRight(b.String(), "\n")
	}

	p, ok := peerFind(who)
	if !ok {
		if len(peers) == 0 {
			return "[erreur] aucun voisin déclaré : rien à interroger."
		}
		return fmt.Sprintf("[erreur] voisin introuvable (%s). Choisir parmi : %s", who, peerNames(peers))
	}
	switch act {
	case "status", "etat":
		ctx, cancel := context.WithTimeout(context.Background(), peerProbeTimeout)
		defer cancel()
		ids, err := peerProbe(ctx, p)
		if err != nil {
			return "[erreur] " + err.Error()
		}
		out := fmt.Sprintf("[ok] %s répond · modèles prêtés : %s", p.Name, strings.Join(ids, ", "))
		if n := len(peerThread(p)); n > 0 {
			out += fmt.Sprintf(" · %d messages en souvenir commun", n)
		}
		return out
	case "ask", "demander":
		msg, _ := args["message"].(string)
		if strings.TrimSpace(msg) == "" {
			return "[erreur] message vide — l'action ask exige message."
		}
		ctx, cancel := context.WithTimeout(context.Background(), peerAskTimeout)
		defer cancel()
		reply, err := peerAsk(ctx, p, msg, canalOrigineIA)
		if err != nil {
			return "[erreur] " + err.Error()
		}
		return fmt.Sprintf("%s répond :\n%s", p.Name, reply)
	case "forget", "oublier":
		if err := peerForget(p); err != nil {
			return "[erreur] " + err.Error()
		}
		return fmt.Sprintf("[ok] souvenir du canal avec %s effacé (le voisin reste déclaré)", p.Name)
	case "files", "fichiers":
		ctx, cancel := peerFichiersBornes(context.Background())
		defer cancel()
		out, err := peerListeFichiers(ctx, p)
		if err != nil {
			return "[erreur] " + err.Error()
		}
		return out
	case "send", "envoyer":
		chemin, _ := args["fichier"].(string)
		if strings.TrimSpace(chemin) == "" {
			return "[erreur] action send : donner le CHEMIN DU FICHIER LOCAL à envoyer (paramètre fichier)."
		}
		remplacer := false
		switch v := args["remplacer"].(type) {
		case bool:
			remplacer = v
		case string:
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "1", "true", "oui", "yes":
				remplacer = true
			}
		}
		ctx, cancel := peerFichiersBornes(context.Background())
		defer cancel()
		out, err := peerEnvoiFichier(ctx, p, chemin, remplacer)
		if err != nil {
			return "[erreur] " + err.Error()
		}
		return out
	case "get", "recuperer", "récupérer":
		nom, _ := args["nom"].(string)
		if strings.TrimSpace(nom) == "" {
			return "[erreur] action get : donner le NOM du fichier, tel que `files` l'a rendu (paramètre nom)."
		}
		ctx, cancel := peerFichiersBornes(context.Background())
		defer cancel()
		out, err := peerPriseFichier(ctx, p, nom)
		if err != nil {
			return "[erreur] " + err.Error()
		}
		return out
	case "drop", "retirer":
		nom, _ := args["nom"].(string)
		ctx, cancel := peerFichiersBornes(context.Background())
		defer cancel()
		out, err := peerOubliFichier(ctx, p, nom)
		if err != nil {
			return "[erreur] " + err.Error()
		}
		return out
	default:
		return "[erreur] action inconnue : list, status, ask, forget, files, send, get, drop"
	}
}

func peerNames(peers []peerEndpoint) string {
	names := make([]string, 0, len(peers))
	for _, p := range peers {
		names = append(names, p.Name)
	}
	return strings.Join(names, ", ")
}

func peerArgsNormalize(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		if !strings.HasPrefix(a, "--") {
			out = append(out, a)
			continue
		}
		switch strings.ToLower(strings.TrimPrefix(a, "--")) {
		case "key", "cle", "clee":
			if i+1 < len(args) && !strings.HasPrefix(strings.TrimSpace(args[i+1]), "--") {
				out = append(out, strings.TrimSpace(args[i+1]))
				i++
			} else {
				out = append(out, "")
			}
		case "model", "modele":
			if i+1 < len(args) && !strings.HasPrefix(strings.TrimSpace(args[i+1]), "--") {
				out = append(out, strings.TrimSpace(args[i+1]))
				i++
			}
		default:
			out = append(out, a)
		}
	}
	return out
}

func cmdParallelPeer(args []string) error {
	sub := "list"
	if len(args) > 0 {
		sub = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	switch sub {
	case "list", "etat":
		peers := loadPeers()
		if len(peers) == 0 {
			fmt.Printf("aucun voisin déclaré\n")
			fmt.Printf("  aidros peer add <nom> http://192.168.1.98:18190/v1 <cle-api>\n")
			return nil
		}
		for i, p := range peers {
			fmt.Printf("%d. %-14s %s", i+1, p.Name, p.URL)
			if p.Key != "" {
				fmt.Printf(" · clé posée")
			} else {
				fmt.Printf(" · SANS CLÉ")
			}
			if p.Model != "" {
				fmt.Printf(" · modèle %s", p.Model)
			}
			if n := len(peerThread(p)); n > 0 {
				fmt.Printf(" · canal %d messages", n)
			}
			fmt.Printf("\n")
		}
		return nil
	case "add", "ajouter":
		args = peerArgsNormalize(args)
		for _, a := range args {
			if strings.HasPrefix(a, "--") {
				return fmt.Errorf("option %q non reconnue : usage aidros peer add <nom> <http://hote:port/v1> [cle] [modele]", a)
			}
		}
		if len(args) < 2 {
			return errors.New("usage : aidros peer add <nom> <http://hote:port/v1> [cle] [modele]")
		}
		p, err := peerAddDeclared(args[0], args[1], argAt(args, 2), argAt(args, 3))
		if err != nil {
			return err
		}
		fmt.Printf("%s voisin %s : %s\n", green("[ok]"), p.Name, p.URL)
		if p.Key == "" {
			fmt.Printf("%s aucune clé : le pont de l'autre machine refusera la demande. aidros peer add %s %s <cle>\n", yellow("[!]"), p.Name, p.URL)
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), peerProbeTimeout)
		defer cancel()
		if ids, err := peerProbe(ctx, p); err != nil {
			fmt.Printf("%s %v\n", yellow("[!]"), err)
			fmt.Printf("             le voisin est déclaré malgré tout ; vérifier son pare-feu et l'état de son pont (aidros bridge status là-bas).\n")
		} else {
			fmt.Printf("             il prête : %s\n", strings.Join(ids, ", "))
		}
		return nil
	case "rm", "remove", "retirer":
		if len(args) < 1 {
			return errors.New("usage : aidros peer rm <nom>")
		}
		name, err := peerRemove(args[0])
		if err != nil {
			return err
		}
		fmt.Printf("%s voisin %s retiré (son souvenir de canal part avec lui)\n", green("[ok]"), name)
		return nil
	case "status", "joinable":
		p, ok := peerFind(argAt(args, 0))
		if !ok {
			return errors.New("voisin introuvable — aidros peer list")
		}
		ctx, cancel := context.WithTimeout(context.Background(), peerProbeTimeout)
		defer cancel()
		ids, err := peerProbe(ctx, p)
		if err != nil {
			return err
		}
		fmt.Printf("%s : %s\n", green("[ok]"), p.Name)
		fmt.Printf("  prête   : %s\n", strings.Join(ids, ", "))
		fmt.Printf("  canal   : %d messages en souvenir commun\n", len(peerThread(p)))
		return nil
	case "ask", "demander":
		if len(args) < 2 {
			return errors.New("usage : aidros peer ask <nom> <message>")
		}
		p, ok := peerFind(args[0])
		if !ok {
			return errors.New("voisin introuvable — aidros peer list")
		}
		ctx, cancel := context.WithTimeout(context.Background(), peerAskTimeout)
		defer cancel()
		origine := peerOrigineCLI()
		if origine == canalOrigineIA {
			fmt.Printf("%s message envoyé comme venant de l'AGENT et non d'un humain : cette commande tourne "+
				"dans un tour d'agent.\n", yellow("[!]"))
		}
		reply, err := peerAsk(ctx, p, strings.Join(args[1:], " "), origine)
		if err != nil {
			return err
		}
		fmt.Printf("%s\n", reply)
		return nil
	case "forget", "oublier":
		p, ok := peerFind(argAt(args, 0))
		if !ok {
			return errors.New("voisin introuvable — aidros peer list")
		}
		if err := peerForget(p); err != nil {
			return err
		}
		fmt.Printf("%s souvenir du canal avec %s effacé\n", green("[ok]"), p.Name)
		return nil
	default:
		return errors.New("usage : aidros peer [list|add <nom> <url> [cle] [modele]|rm <nom>|status [nom]|ask <nom> <message>|forget [nom]]")
	}
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return strings.TrimSpace(args[i])
	}
	return ""
}

func handleParallelPeers(w http.ResponseWriter, r *http.Request) {
	if !parallelBuild() {
		sendJSON(w, http.StatusForbidden, map[string]any{
			"ok": false, "error": "canal réservé à la version portable de Cresius",
		})
		return
	}
	switch r.Method {
	case http.MethodGet:
		peers := loadPeers()
		out := make([]map[string]any, 0, len(peers))
		for _, p := range peers {
			out = append(out, map[string]any{
				"name": p.Name, "url": p.URL, "model": p.Model,
				"has_key": p.Key != "", "thread": len(peerThread(p)),
			})
		}
		sendJSON(w, http.StatusOK, map[string]any{"ok": true, "peers": out})
		return
	case http.MethodPost:
		var in struct {
			Add    string `json:"add"`
			URL    string `json:"url"`
			Key    string `json:"key"`
			Model  string `json:"model"`
			Remove string `json:"remove"`
			Forget string `json:"forget"`
		}
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err := json.Unmarshal(raw, &in); err != nil {
			sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "JSON invalide"})
			return
		}
		switch {
		case strings.TrimSpace(in.Add) != "":
			p, err := peerAddDeclared(in.Add, in.URL, in.Key, in.Model)
			if err != nil {
				sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			sendJSON(w, http.StatusOK, map[string]any{"ok": true, "name": p.Name, "url": p.URL})
			return
		case strings.TrimSpace(in.Remove) != "":
			name, err := peerRemove(in.Remove)
			if err != nil {
				sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			sendJSON(w, http.StatusOK, map[string]any{"ok": true, "removed": name})
			return
		case strings.TrimSpace(in.Forget) != "":
			p, ok := peerFind(in.Forget)
			if !ok {
				sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "voisin inconnu"})
				return
			}
			if err := peerForget(p); err != nil {
				sendJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			sendJSON(w, http.StatusOK, map[string]any{"ok": true, "forgot": p.Name})
			return
		default:
			sendJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "add, remove ou forget attendu"})
			return
		}
	default:
		sendJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "GET ou POST"})
		return
	}
}
