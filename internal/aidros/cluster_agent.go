package aidros

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	cleAgentHub       = "agent_hub"
	cleAgentAppaire   = "agent_appaire"
	cleAgentCapacites = "agent_capacites"
	cleAgentBattement = "agent_battement"

	enteteJetonAppairage = "X-Aidros-Cluster-Jeton"
	enteteNoeudCluster   = "X-Aidros-Cluster-Noeud"

	cheminRegistreDuHub = "/api/cluster/registry"

	appelHubTimeout = 8 * time.Second

	battementMaximumSecondes = 600

	santeAgentVivant = "vivant"
)

type adresseDuHub struct {
	URL         string `json:"url"`
	Etablie     string `json:"etablie"`
	Echecs      int    `json:"echecs"`
	DernierAvis string `json:"dernier_avis,omitempty"`
}

type battementAgent struct {
	Secondes int    `json:"secondes"`
	Dernier  string `json:"dernier,omitempty"`
	Envoyes  int    `json:"envoyes"`
	Echecs   int    `json:"echecs"`
	Avis     string `json:"avis,omitempty"`
}

func systemeDuNoeud() string {
	return runtime.GOOS + "/" + runtime.GOARCH
}

// portInterfaceDeclare : le port que CE poste annonce au Hub. C'est l'écouteur
// de son interface qui fait foi (portAfficheDeLInterface), jamais un réglage
// lu à l'avance. Deux mesures l'ont dit : le 15/12, la ligne restait figée au
// port du jour de l'appairage (18293 pour un poste à 18090) ; le 16/12, un
// poste bâti sur l'autre défaut écoutait 8090 pendant que sa ligne annonçait
// 18090 — le Hub plaçait des jobs sur une adresse que personne n'écoutait.
func portInterfaceDeclare() int {
	return portAfficheDeLInterface()
}

func urlDuHubEtablie() (string, *ClusterErreur) {
	var a adresseDuHub
	if !getJSON(bkCluster, cleAgentHub, &a) || strings.TrimSpace(a.URL) == "" {
		return "", &ClusterErreur{Code: "hub_non_indique", Message: "aucun Hub n'est indiqué à cet Agent : il fonctionne seul, comme avant le cluster", Recu: "(vide)", Attendu: "http://hote:port", Champ: "url_du_hub", Remediable: true}
	}
	return urlDuHub(a.URL)
}

func etablitUrlDuHub(brut string) (adresseDuHub, *ClusterErreur) {
	propre, e := urlDuHub(brut)
	if e != nil {
		return adresseDuHub{}, e
	}
	a := adresseDuHub{URL: propre, Etablie: time.Now().UTC().Format(time.RFC3339)}
	if err := putJSON(bkCluster, cleAgentHub, a); err != nil {
		return a, &ClusterErreur{Code: "hub_non_enregistre", Message: "l'adresse du Hub n'a pas pu être écrite", Recu: err.Error(), Attendu: "aucune erreur du magasin", Champ: "url_du_hub", Remediable: true}
	}
	return a, nil
}

func valeurEntiere(m map[string]any, cle string) (int, bool) {
	switch v := m[cle].(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		return n, err == nil
	}
	return 0, false
}

func battementDuJour() (battementAgent, *ClusterErreur) {
	var b battementAgent
	if !getJSON(bkCluster, cleAgentBattement, &b) || b.Secondes <= 0 {
		b = battementAgent{Secondes: dureeHeartbeatSecondes}
		if err := putJSON(bkCluster, cleAgentBattement, b); err != nil {
			return b, &ClusterErreur{Code: "battement_non_enregistre", Message: "l'intervalle du battement n'a pas pu être écrit", Recu: err.Error(), Attendu: "aucune erreur du magasin", Champ: "battement_secondes", Remediable: true}
		}
	}
	if b.Secondes > battementMaximumSecondes {
		return b, &ClusterErreur{Code: "battement_trop_long", Message: "l'intervalle du battement dépasse la raison : le Hub déclarerait ce nœud sans vie entre deux envois", Recu: strconv.Itoa(b.Secondes), Attendu: "entre 1 et " + strconv.Itoa(battementMaximumSecondes) + " secondes", Champ: "battement_secondes", Remediable: true}
	}
	return b, nil
}

func changeBattement(secondes int) (battementAgent, *ClusterErreur) {
	if secondes <= 0 {
		return battementAgent{}, &ClusterErreur{Code: "battement_manquant", Message: "aucun intervalle n'est demandé", Recu: "(vide)", Attendu: "des secondes, entre 1 et " + strconv.Itoa(battementMaximumSecondes), Champ: "battement_secondes", Remediable: true}
	}
	if secondes > battementMaximumSecondes {
		return battementAgent{}, &ClusterErreur{Code: "battement_trop_long", Message: "l'intervalle demandé dépasse la raison : le Hub déclarerait ce nœud sans vie entre deux envois", Recu: strconv.Itoa(secondes), Attendu: "entre 1 et " + strconv.Itoa(battementMaximumSecondes) + " secondes", Champ: "battement_secondes", Remediable: true}
	}
	b := battementAgent{Secondes: secondes}
	if err := putJSON(bkCluster, cleAgentBattement, b); err != nil {
		return b, &ClusterErreur{Code: "battement_non_enregistre", Message: "l'intervalle du battement n'a pas pu être écrit", Recu: err.Error(), Attendu: "aucune erreur du magasin", Champ: "battement_secondes", Remediable: true}
	}
	return battementDuJour()
}

func relitReponseDuHub(resp *http.Response) (map[string]any, *ClusterErreur) {
	corps, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, &ClusterErreur{Code: "reponse_du_hub_illisible", Message: "la réponse du Hub n'a pas pu être lue", Recu: err.Error(), Attendu: "un corps lisible", Champ: "(reponse)", Remediable: true}
	}
	rendu := map[string]any{}
	if len(bytes.TrimSpace(corps)) > 0 {
		if err := json.Unmarshal(corps, &rendu); err != nil {
			return map[string]any{"brut": string(corps)}, &ClusterErreur{Code: "reponse_du_hub_non_json", Message: "le Hub a répondu dans une forme que l'Agent ne lit pas", Recu: strconv.Itoa(resp.StatusCode), Attendu: "du JSON", Champ: "(reponse)", Remediable: true}
		}
	}
	if resp.StatusCode >= 400 {
		code, _ := rendu["code"].(string)
		if strings.TrimSpace(code) == "" {
			code = "refus_du_hub"
		}
		message, _ := rendu["message"].(string)
		if strings.TrimSpace(message) == "" {
			message = "le Hub a refusé sans expliquer quoi que ce soit"
		}
		return rendu, &ClusterErreur{Code: code, Message: message, Recu: strconv.Itoa(resp.StatusCode), Attendu: "200", Champ: "(hub)", Remediable: true}
	}
	return rendu, nil
}

func appelleLeHub(ctx context.Context, methode, chemin string, corps any, jeton, nodeID string) (map[string]any, *ClusterErreur) {
	base, e := urlDuHubEtablie()
	if e != nil {
		return nil, e
	}
	var lecteur io.Reader
	if corps != nil {
		b, err := json.Marshal(corps)
		if err != nil {
			return nil, &ClusterErreur{Code: "requete_non_ecrite", Message: "ce que l'Agent envoie au Hub n'est pas inscriptible", Recu: err.Error(), Attendu: "du JSON", Champ: "(corps)", Remediable: true}
		}
		lecteur = bytes.NewReader(b)
	}
	dctx, annule := context.WithTimeout(ctx, appelHubTimeout)
	defer annule()

	req, err := http.NewRequestWithContext(dctx, methode, base+chemin, lecteur)
	if err != nil {
		return nil, &ClusterErreur{Code: "requete_impossible", Message: "la requête vers le Hub n'a pas pu être fabriquée", Recu: err.Error(), Attendu: "une adresse joignable", Champ: "url_du_hub", Remediable: true}
	}
	if lecteur != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if nodeID != "" {
		req.Header.Set(enteteNoeudCluster, nodeID)
	}
	if jeton != "" {
		req.Header.Set(enteteJetonAppairage, jeton)
	}
	resp, err := bridgeHTTPClient.Do(req)
	if err != nil {
		return nil, &ClusterErreur{Code: "hub_injoignable", Message: "le Hub n'a pas répondu : l'Agent reste autonome, rien de ce qu'il sait est perdu", Recu: err.Error(), Attendu: "une réponse HTTP", Champ: "url_du_hub", Remediable: true}
	}
	defer resp.Body.Close()
	return relitReponseDuHub(resp)
}

func rolesDeTravailDuNoeud() []string {
	roles := []string{travailCPUWorker}
	if len(vramGPUs()) > 0 {
		roles = append(roles, travailGPUWorker)
	}
	if !registreEteint() {
		roles = append([]string{travailHub}, roles...)
	}
	return roles
}

func capacitesDuNoeud(nodeID string) []WorkerCapability {
	caps := []WorkerCapability{{
		SchemaVersion: schemaVersion,
		CapabiliteID:  "cpu",
		NodeID:        nodeID,
		Type:          "cpu",
		Assurance:     assuranceAssure,
		DeclareLe:     time.Now().UTC().Format(time.RFC3339),
		Moteur:        systemeDuNoeud(),
		Avis:          "toute machine qui exécute Aidros a un processeur",
	}}
	_, total := ramUsageMB()
	caps = append(caps, WorkerCapability{
		SchemaVersion: schemaVersion,
		CapabiliteID:  "ram",
		NodeID:        nodeID,
		Type:          "ram",
		Assurance:     assuranceAssure,
		DeclareLe:     time.Now().UTC().Format(time.RFC3339),
		Moteur:        strconv.Itoa(total) + " Mo",
		Avis:          "lu par le même lecteur que la jauge de l'interface",
	})
	for i, g := range vramGPUs() {
		nom, _ := g["name"].(string)
		totalG, _ := valeurEntiere(g, "total")
		utilG, _ := valeurEntiere(g, "used")
		caps = append(caps, WorkerCapability{
			SchemaVersion: schemaVersion,
			CapabiliteID:  "gpu-" + strconv.Itoa(i),
			NodeID:        nodeID,
			Type:          "gpu",
			Assurance:     assuranceConstruitNonTeste,
			DeclareLe:     time.Now().UTC().Format(time.RFC3339),
			Moteur:        nom,
			Avis:          "VRAM " + strconv.Itoa(totalG) + " Mio, utilisée " + strconv.Itoa(utilG) + " Mio — relevé par le même lecteur que l'interface, jamais par une mesure sûre",
		})
	}
	if annonce := modelesDuBattement(); annonce.vu() {
		caps = append(caps, WorkerCapability{
			SchemaVersion: schemaVersion,
			CapabiliteID:  "modeles",
			NodeID:        nodeID,
			Type:          "modeles",
			Assurance:     assuranceConstruitNonTeste,
			DeclareLe:     time.Now().UTC().Format(time.RFC3339),
			Moteur:        annonce.Fournisseur,
			Modele:        annonce.Modeles[0],
			Avis:          "annoncé par le moteur lui-même sur " + cheminDesModelesDuMoteur + ", jamais deviné du preset qu'il n'a pas chargé",
		})
	}
	return caps
}

func publieCapacitesDuNoeud(nodeID string) ([]WorkerCapability, *ClusterErreur) {
	caps := capacitesDuNoeud(nodeID)
	if err := putJSON(bkCluster, cleAgentCapacites, caps); err != nil {
		return caps, &ClusterErreur{Code: "capacites_non_enregistrees", Message: "les capacités n'ont pas pu être écrites", Recu: err.Error(), Attendu: "aucune erreur du magasin", Champ: "capacites", Remediable: true}
	}
	return caps, nil
}

func battementDuNoeud(nodeID string) (NodeHeartbeat, *ClusterErreur) {
	used, total := ramUsageMB()
	libre := total - used
	if libre < 0 {
		libre = 0
	}
	hb := NodeHeartbeat{
		SchemaVersion:       schemaVersion,
		NodeID:              nodeID,
		Date:                time.Now().UTC().Format(time.RFC3339),
		Sante:               santeAgentVivant,
		RamLibreMiB:         &libre,
		StockageLibreOctets: stockageLibreDuNoeud(AidrosHome()),
		Cpu:                 cpuDuNoeud(nodeID),
		CompteJobs:          len(listeDesJobsDuMagasin()),
	}
	annonce, erreurAnnonce := lisVramLibreDuMoteur()
	var annonceVue *annonceVramDuMoteur
	if erreurAnnonce == nil {
		annonceVue = &annonce
	}
	for _, g := range vramGPUs() {
		i := len(hb.Gpu)
		hb.Gpu = append(hb.Gpu, ressourceGPUduBattement(i, nodeID, g, annonceVue))
	}
	if annonce := modelesDuBattement(); annonce.vu() {
		hb.Modeles = annonce.Modeles
		hb.FournisseurModeles = annonce.Fournisseur
	}
	hb.MoteursActifs = moteursActifsDuNoeud()
	return hb, nil
}

func enregistreAupresDuHub(jeton string) (map[string]any, *ClusterErreur) {
	n, err := noeudDuJour()
	if err != nil {
		return nil, &ClusterErreur{Code: "identite_illisible", Message: "l'identité de cette machine n'a pas pu être lue", Recu: err.Error(), Champ: "node_id", Remediable: true}
	}
	if _, e := publieCapacitesDuNoeud(n.NodeID); e != nil {
		return nil, e
	}
	if jeton = strings.TrimSpace(jeton); jeton == "" {
		return nil, &ClusterErreur{Code: "jeton_manquant", Message: "sans jeton d'appairage, l'Agent ne s'enregistre pas : le Hub ouvre la fenêtre, l'Agent la franchit", Recu: "(vide)", Attendu: "le jeton ouvert par le Hub", Champ: "jeton", Remediable: true}
	}
	corps := ClusterNode{
		SchemaVersion:      schemaVersion,
		ProtocoleMajeur:    protocoleMajeur,
		ProtocoleMineur:    protocoleMineur,
		NodeID:             n.NodeID,
		NomAffiche:         n.NomAffiche,
		Role:               n.Role,
		EtatEnregistrement: enregistrementEnregistre,
		Systeme:            systemeDuNoeud(),
		Version:            Version,
		Roles:              rolesDeTravailDuNoeud(),
		PortInterface:      portInterfaceDeclare(),
	}
	rendu, e := appelleLeHub(context.Background(), http.MethodPost, cheminRegistreDuHub, corps, jeton, n.NodeID)
	if e != nil {
		return rendu, e
	}
	if err := putJSON(bkCluster, cleAgentAppaire, map[string]any{
		"node_id":     n.NodeID,
		"hub":         rendu["noeud"],
		"inscription": time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		return rendu, &ClusterErreur{Code: "appairage_non_enregistre", Message: "l'enregistrement a réussi chez le Hub mais pas chez l'Agent", Recu: err.Error(), Attendu: "aucune erreur du magasin", Champ: "appairage", Remediable: true}
	}
	return rendu, nil
}

func envoieBattementDuNoeud() (map[string]any, *ClusterErreur) {
	n, err := noeudDuJour()
	if err != nil {
		return nil, &ClusterErreur{Code: "identite_illisible", Message: "l'identité de cette machine n'a pas pu être lue", Recu: err.Error(), Champ: "node_id", Remediable: true}
	}
	b, e := battementDuJour()
	if e != nil {
		return nil, e
	}
	hb, e := battementDuNoeud(n.NodeID)
	if e != nil {
		return nil, e
	}
	chemin := cheminRegistreDuHub + "?node_id=" + url.QueryEscape(n.NodeID)
	rendu, e := appelleLeHub(context.Background(), http.MethodPatch, chemin, hb, "", n.NodeID)

	b.Dernier = time.Now().UTC().Format(time.RFC3339)
	if e != nil {
		b.Echecs++
		b.Avis = e.Code + " : " + e.Message
	} else {
		b.Envoyes++
		b.Avis = ""
	}
	if err := putJSON(bkCluster, cleAgentBattement, b); err != nil {
		return rendu, &ClusterErreur{Code: "battement_non_enregistre", Message: "le battement a été envoyé mais son compte n'a pas pu être écrit", Recu: err.Error(), Attendu: "aucune erreur du magasin", Champ: "battement", Remediable: true}
	}
	return rendu, e
}

func etatDeLAgent() map[string]any {
	var a adresseDuHub
	joint := getJSON(bkCluster, cleAgentHub, &a) && strings.TrimSpace(a.URL) != ""

	var appaire map[string]any
	appariePresent := getJSON(bkCluster, cleAgentAppaire, &appaire)

	var caps []WorkerCapability
	getJSON(bkCluster, cleAgentCapacites, &caps)

	etat := map[string]any{
		"hub_indique":      joint,
		"enregistre":       appariePresent,
		"capacites":        caps,
		"nb_capacites":     len(caps),
		"roles_de_travail": rolesDeTravailDuNoeud(),
		"repartition_gpu":  false,
	}
	if joint {
		etat["url_du_hub"] = a.URL
	} else {
		etat["avis"] = "aucun Hub indiqué : cet Agent fonctionne seul, comme avant le cluster"
	}
	if b, e := battementDuJour(); e == nil {
		etat["battement"] = b
		etat["prochain_dans_secondes"] = b.Secondes
	} else {
		etat["battement_avis"] = e.Code + " : " + e.Message
	}
	etat["veille"] = carteVeilleDuBattement()
	if n, err := noeudDuJour(); err == nil {
		etat["node_id"] = n.NodeID
		etat["nom_affiche"] = n.NomAffiche
		etat["systeme"] = systemeDuNoeud()
		etat["version"] = Version
	}
	return clusterSansSecrets(etat)
}

func handleClusterAgent(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		sendJSON(w, http.StatusOK, etatDeLAgent())

	case http.MethodPost:
		var demande struct {
			Hub           string `json:"hub"`
			Jeton         string `json:"jeton"`
			Battement     *int   `json:"battement"`
			Battre        bool   `json:"battre"`
			Capacites     bool   `json:"capacites"`
			Operations    bool   `json:"operations"`
			OperationReue string `json:"operation"`
		}
		if r.Body == nil {
			sendJSON(w, http.StatusBadRequest, ClusterErreur{Code: "corps_manquant", Message: "rien n'est demandé à l'Agent", Recu: "(vide)", Attendu: "un objet JSON", Champ: "(corps)", Remediable: true})
			return
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&demande); err != nil {
			sendJSON(w, http.StatusBadRequest, ClusterErreur{Code: "corps_illisible", Message: "la demande à l'Agent n'est pas du JSON", Recu: err.Error(), Attendu: "un objet JSON", Champ: "(corps)", Remediable: true})
			return
		}
		rendu := map[string]any{}
		if strings.TrimSpace(demande.Hub) != "" {
			a, e := etablitUrlDuHub(demande.Hub)
			if e != nil {
				sendJSON(w, http.StatusUnprocessableEntity, *e)
				return
			}
			rendu["hub_etabli"] = a.URL
		}
		if demande.Battement != nil {
			b, e := changeBattement(*demande.Battement)
			if e != nil {
				sendJSON(w, http.StatusUnprocessableEntity, *e)
				return
			}
			rendu["battement"] = b
		}
		if strings.TrimSpace(demande.Jeton) != "" {
			inscrit, e := enregistreAupresDuHub(demande.Jeton)
			if e != nil {
				sendJSON(w, hubStatutSelonErreur(e), *e)
				return
			}
			rendu["noeud"] = inscrit["noeud"]
		}
		if demande.Capacites {
			n, err := noeudDuJour()
			if err != nil {
				sendJSON(w, http.StatusServiceUnavailable, ClusterErreur{Code: "identite_illisible", Message: "l'identité de cette machine n'a pas pu être lue", Recu: err.Error(), Champ: "node_id", Remediable: true})
				return
			}
			caps, e := publieCapacitesDuNoeud(n.NodeID)
			if e != nil {
				sendJSON(w, http.StatusInternalServerError, *e)
				return
			}
			rendu["capacites"] = caps
		}
		if demande.Battre {
			battu, e := envoieBattementDuNoeud()
			if e != nil {
				rendu["battement_avis"] = e.Code + " : " + e.Message
			} else {
				rendu["battement"] = battu
			}
		}
		if demande.Operations {
			rendu["operations"] = listeDesOperationsAgent()
		}
		if strings.TrimSpace(demande.OperationReue) != "" {
			if e := operationAgentAcceptee(demande.OperationReue); e != nil {
				rendu["operation_avis"] = e.Code + " : " + e.Message
			} else {
				rendu["operation_acceptee"] = true
				rendu["operation"] = strings.TrimSpace(demande.OperationReue)
			}
		}
		sendJSON(w, http.StatusOK, clusterSansSecrets(rendu))

	default:
		sendJSON(w, http.StatusMethodNotAllowed, ClusterErreur{Code: "methode_refusee", Message: "l'Agent se lit, se règle et s'enregistre par une demande nommée", Recu: r.Method, Attendu: "GET | POST", Champ: "(méthode)", Remediable: true})
	}
}

func hubStatutSelonErreur(e *ClusterErreur) int {
	if e.Code == "hub_injoignable" || e.Code == "requete_impossible" {
		return http.StatusBadGateway
	}
	if e.Code == "hub_non_indique" || e.Code == "jeton_manquant" {
		return http.StatusUnprocessableEntity
	}
	n, err := strconv.Atoi(e.Recu)
	if err == nil && n >= 400 && n <= 599 {
		return n
	}
	return http.StatusUnprocessableEntity
}
