package aidros

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	bkNoeuds = "cluster_noeuds"

	cleRegistreActif = "registre_actif"

	dureeHeartbeatSecondes = 15

	mortsApresBattementsManques = 4
)

const (
	travailHub          = "hub"
	travailGPUWorker    = "gpu-worker"
	travailCPUWorker    = "cpu-worker"
	travailHybridWorker = "hybrid-worker"
)

var rolesDeTravailAutorises = []string{
	travailHub,
	travailGPUWorker,
	travailCPUWorker,
	travailHybridWorker,
}

func roleDeTravailInconnu(role string) bool {
	for _, autorise := range rolesDeTravailAutorises {
		if role == autorise {
			return false
		}
	}
	return true
}

func roleNoeudInconnu(role string) bool {
	return role != roleHub && role != roleAgent && role != roleLesDeux
}

func rolesDeTravailValides(roles []string) *ClusterErreur {
	vues := map[string]bool{}
	for _, r := range roles {
		if r == "" {
			continue
		}
		if roleDeTravailInconnu(r) {
			return &ClusterErreur{Code: "role_de_travail_inconnu", Message: "ce rôle de travail n'est pas dans la liste fermée", Recu: r, Attendu: strings.Join(rolesDeTravailAutorises, " | "), Champ: "roles", Remediable: true}
		}
		if vues[r] {
			return &ClusterErreur{Code: "role_de_travail_duplique", Message: "un rôle cumulé une fois ne doit pas être écrit deux fois", Recu: r, Attendu: "une seule occurrence", Champ: "roles", Remediable: true}
		}
		vues[r] = true
	}
	return nil
}

func plafondSilenceDuRegistre() time.Duration {
	return time.Duration(dureeHeartbeatSecondes*mortsApresBattementsManques) * time.Second
}

func seuilSansVieLu() string {
	return strconv.Itoa(dureeHeartbeatSecondes*mortsApresBattementsManques) + " secondes sans battement"
}

func noeudInscrit(n ClusterNode) *ClusterErreur {
	if n.NodeID == "" {
		return &ClusterErreur{Code: "noeud_sans_identifiant", Message: "le registre refuse une entrée sans identifiant : elle serait invisible et éternelle", Champ: "node_id", Remediable: false}
	}
	if n.Role == "" {
		return &ClusterErreur{Code: "noeud_sans_role", Message: "le registre refuse une entrée sans rôle d'identité", Recu: n.NodeID, Attendu: roleHub + " | " + roleAgent + " | " + roleLesDeux, Champ: "role", Remediable: true}
	}
	if roleNoeudInconnu(n.Role) {
		return &ClusterErreur{Code: "role_inconnu", Message: "ce rôle d'identité n'est pas du protocole Aidros", Recu: n.Role, Attendu: roleHub + " | " + roleAgent + " | " + roleLesDeux, Champ: "role", Remediable: true}
	}
	return rolesDeTravailValides(n.Roles)
}

func enregistreNoeudDuRegistre(n ClusterNode) (ClusterNode, *ClusterErreur) {
	if e := noeudInscrit(n); e != nil {
		return n, e
	}
	maintenant := time.Now().UTC().Format(time.RFC3339)

	var existant ClusterNode
	if getJSON(bkNoeuds, cleNoeud+":"+n.NodeID, &existant) {
		if existant.EtatEnregistrement == enregistrementRevoque && n.EtatEnregistrement != enregistrementRevoque {
			return existant, &ClusterErreur{Code: "noeud_revoque", Message: "ce nœud est révoqué : le registre ne se rouvre pas tout seul, la révocation est une décision", Recu: n.NodeID, Attendu: "révoquer, puis inscrire à nouveau", Champ: "etat_enregistrement", Remediable: false}
		}
		if existant.PremiereVue != "" {
			n.PremiereVue = existant.PremiereVue
		}
	}
	if n.PremiereVue == "" {
		n.PremiereVue = maintenant
	}
	n.DerniereVue = maintenant
	if n.SchemaVersion == 0 {
		n.SchemaVersion = schemaVersion
	}
	if n.ProtocoleMajeur == 0 {
		n.ProtocoleMajeur = protocoleMajeur
		n.ProtocoleMineur = protocoleMineur
	}

	if err := putJSON(bkNoeuds, cleNoeud+":"+n.NodeID, n); err != nil {
		return n, &ClusterErreur{Code: "registre_illisible", Message: "le registre n'a pas accepté l'écriture", Recu: n.NodeID, Attendu: "aucune erreur du magasin", Champ: "node_id", Remediable: true}
	}
	return n, nil
}

func battementNoeud(nodeID string) (ClusterNode, *ClusterErreur) {
	if strings.TrimSpace(nodeID) == "" {
		return ClusterNode{}, &ClusterErreur{Code: "noeud_sans_identifiant", Message: "un battement sans identifiant ne dit rien de personne", Champ: "node_id", Remediable: false}
	}
	var n ClusterNode
	if !getJSON(bkNoeuds, cleNoeud+":"+nodeID, &n) {
		return n, &ClusterErreur{Code: "noeud_inconnu_du_registre", Message: "le Hub ne bat pas au rythme d'un nœud qu'il n'a jamais enregistré", Recu: nodeID, Attendu: "un nœud enregistré", Champ: "node_id", Remediable: true}
	}
	if n.EtatEnregistrement == enregistrementRevoque {
		return n, &ClusterErreur{Code: "noeud_revoque", Message: "un nœud révoqué ne peut pas se maintenir en vie par ses battements", Recu: nodeID, Attendu: "révoquer, puis inscrire à nouveau", Champ: "node_id", Remediable: false}
	}
	n.DerniereVue = time.Now().UTC().Format(time.RFC3339)
	if err := putJSON(bkNoeuds, cleNoeud+":"+nodeID, n); err != nil {
		return n, &ClusterErreur{Code: "registre_illisible", Message: "le battement n'a pas pu être daté", Recu: nodeID, Attendu: "aucune erreur du magasin", Champ: "node_id", Remediable: true}
	}
	return n, nil
}

const (
	vieRegistreVivant       = "vivant"
	vieRegistreSansVie      = "sans-vie"
	vieRegistreJamaisVu     = "jamais-vu"
	vieRegistreRevoque      = "révoqué"
	vieRegistreEnAttenteVie = "en-attente"
)

func ageDuNoeud(n ClusterNode) (time.Duration, *ClusterErreur) {
	if n.DerniereVue == "" {
		return 0, &ClusterErreur{Code: "noeud_sans_derniere_vue", Message: "le registre n'a aucune date pour ce nœud", Recu: n.NodeID, Attendu: "une date RFC3339", Champ: "derniere_vue", Remediable: true}
	}
	t, err := time.Parse(time.RFC3339, n.DerniereVue)
	if err != nil {
		return 0, &ClusterErreur{Code: "derniere_vue_illegible", Message: "la dernière vue du nœud n'est pas une date : le Hub ne peut pas juger de sa vie", Recu: n.DerniereVue, Attendu: "RFC3339", Champ: "derniere_vue", Remediable: true}
	}
	return time.Now().UTC().Sub(t.UTC()), nil
}

func vieDuNoeud(n ClusterNode) string {
	if n.EtatEnregistrement == enregistrementRevoque {
		return vieRegistreRevoque
	}
	if n.EtatEnregistrement == enregistrementEnAttente {
		return vieRegistreEnAttenteVie
	}
	duree, e := ageDuNoeud(n)
	if e != nil {
		return vieRegistreJamaisVu
	}
	if duree > plafondSilenceDuRegistre() {
		return vieRegistreSansVie
	}
	return vieRegistreVivant
}

func noeudsDuRegistre() []ClusterNode {
	cles := allKeys(bkNoeuds)
	entrees := make([]ClusterNode, 0, len(cles))
	for _, cle := range cles {
		if !strings.HasPrefix(cle, cleNoeud+":") {
			continue
		}
		var n ClusterNode
		if !getJSON(bkNoeuds, cle, &n) || n.NodeID == "" {
			continue
		}
		entrees = append(entrees, n)
	}
	sort.Slice(entrees, func(i, j int) bool { return entrees[i].NodeID < entrees[j].NodeID })
	return entrees
}

func carteRegistre() map[string]any {
	noeuds := noeudsDuRegistre()
	vivants := 0
	sansVie := 0
	lignes := make([]map[string]any, 0, len(noeuds))
	for _, n := range noeuds {
		vie := vieDuNoeud(n)
		switch vie {
		case vieRegistreVivant:
			vivants++
		case vieRegistreSansVie:
			sansVie++
		}
		ligne := map[string]any{
			"node_id":            n.NodeID,
			"nom_affiche":        n.NomAffiche,
			"hote":               n.Hote,
			"port_interface":     n.PortInterface,
			"systeme":            n.Systeme,
			"version":            n.Version,
			"etat":               n.EtatEnregistrement,
			"vie":                vie,
			"role":               n.Role,
			"roles":              n.Roles,
			"premiere_vue":       n.PremiereVue,
			"derniere_vue":       n.DerniereVue,
			"battements_manques": 0,
		}
		if duree, e := ageDuNoeud(n); e == nil {
			ligne["silence_secondes"] = int64(duree.Seconds())
			ligne["battements_manques"] = int64(duree / (time.Duration(dureeHeartbeatSecondes) * time.Second))
		}
		ligne[cleMateriel] = carteDuNoeud(n.NodeID, NodeHeartbeat{})
		if hb, vu := battementConserve(n.NodeID); vu {
			ligne[cleMateriel] = carteDuNoeud(n.NodeID, hb)
			ligne["battement_date"] = hb.Date
			ligne["gpu_compte"] = len(hb.Gpu)
			if minMiB, _, mesure := vramLibreMinDuBattement(hb); mesure {
				ligne["vram_libre_mib"] = minMiB
			}
			if hb.RamLibreMiB != nil {
				ligne["ram_libre_mib"] = *hb.RamLibreMiB
			}
			if hb.StockageLibreOctets != nil {
				ligne["stockage_libre_octets"] = *hb.StockageLibreOctets
			}
			if hb.LatenceMs != nil {
				ligne["latence_ms"] = *hb.LatenceMs
			}
			if len(hb.MoteursActifs) > 0 {
				ligne["moteurs_actifs"] = hb.MoteursActifs
			}
		}
		if n.Avis != "" {
			ligne["avis"] = n.Avis
		}
		lignes = append(lignes, ligne)
	}
	return clusterSansSecrets(map[string]any{
		"registre":               lignes,
		"total":                  len(lignes),
		"vivants":                vivants,
		"sans_vie":               sansVie,
		cleMateriel:              materielDuCluster(lignes),
		"battement_secondes":     dureeHeartbeatSecondes,
		"declare_sans_vie_apres": dureeHeartbeatSecondes * mortsApresBattementsManques,
		"seuil_sans_vie_lu":      seuilSansVieLu(),
		"roles_de_travail_admis": rolesDeTravailAutorises,
		"repartition_gpu_active": false,
	})
}

func relitNoeudDuRegistre(nodeID string) (ClusterNode, bool) {
	if nodeID == "" {
		return ClusterNode{}, false
	}
	var n ClusterNode
	if !getJSON(bkNoeuds, cleNoeud+":"+nodeID, &n) || n.NodeID == "" {
		return ClusterNode{}, false
	}
	return n, true
}

func ouvreFenetreAppairageDuHub() (jetonAppairage, *ClusterErreur) {
	j, err := creeJetonAppairage()
	if err != nil {
		return j, &ClusterErreur{Code: "fenetre_non_ouverte", Message: "la fenêtre d'enregistrement n'a pas pu être écrite", Recu: err.Error(), Attendu: "aucune erreur du magasin", Champ: "appairage", Remediable: true}
	}
	return j, nil
}

func etatDeLaFenetreAppairage() map[string]any {
	var j jetonAppairage
	if !getJSON(bkCluster, cleAppairage, &j) || j.Jeton == "" {
		return map[string]any{"ouverte": false, "consomme": false}
	}
	return map[string]any{
		"ouverte":   !j.Consomme,
		"consomme":  j.Consomme,
		"expire_le": j.ExpireLe,
		"noeud_lie": j.NoeudLie,
	}
}

func sInscritChezLeHub(n ClusterNode, jeton string, admis bool) (ClusterNode, *ClusterErreur) {
	if admis {
		return enregistreNoeudDuRegistre(n)
	}
	if _, connu := relitNoeudDuRegistre(n.NodeID); !connu {
		if e := valideJetonAppairage(jeton, n.NodeID); e != nil {
			return ClusterNode{}, e
		}
	}
	return enregistreNoeudDuRegistre(n)
}

func statutSelonErreurCluster(e *ClusterErreur) int {
	if e.Code == "appairage_absent" || e.Code == "appairage_deja_consomme" {
		return http.StatusForbidden
	}
	return http.StatusUnprocessableEntity
}

func registreEteint() bool { return !getBool(bkCluster, cleRegistreActif) }

func activeRegistre(on bool) error { return putBool(bkCluster, cleRegistreActif, on) }

func handleClusterRegistre(w http.ResponseWriter, r *http.Request) {
	allume := strings.TrimSpace(r.URL.Query().Get("activer"))
	eteint := strings.TrimSpace(r.URL.Query().Get("arreter"))

	if r.Method == http.MethodPost && allume != "" && eteint != "" {
		sendJSON(w, http.StatusUnprocessableEntity, ClusterErreur{Code: "registre_reglages_contradictoires", Message: "une seule demande ne peut pas allumer et éteindre le registre à la fois", Recu: "activer et arreter", Attendu: "un seul des deux", Champ: "(requête)", Remediable: true})
		return
	}

	if r.Method == http.MethodPost && eteint != "" {
		if err := activeRegistre(false); err != nil {
			sendJSON(w, http.StatusInternalServerError, ClusterErreur{Code: "registre_refuse_de_seteindre", Message: "le registre n'a pas pu s'éteindre", Recu: err.Error(), Attendu: "aucune erreur du magasin", Champ: "(registre)", Remediable: true})
			return
		}
		sendJSON(w, http.StatusOK, clusterSansSecrets(map[string]any{"registre_actif": false}))
		return
	}

	etaitEteint := registreEteint()
	if etaitEteint {
		if !(r.Method == http.MethodPost && allume != "") {
			sendJSON(w, http.StatusServiceUnavailable, clusterSansSecrets(map[string]any{
				"code":       "registre_eteint",
				"message":    "le registre du Hub est éteint : ce nœud fonctionne seul, comme avant le cluster. Un POST avec ?activer=1 l'allume",
				"remediable": true,
			}))
			return
		}
		if err := activeRegistre(true); err != nil {
			sendJSON(w, http.StatusInternalServerError, ClusterErreur{Code: "registre_refuse_dallumage", Message: "le registre n'a pas pu s'allumer", Recu: err.Error(), Attendu: "aucune erreur du magasin", Champ: "(registre)", Remediable: true})
			return
		}
	}

	switch r.Method {
	case http.MethodGet:
		carte := carteRegistre()
		carte["fenetre_appairage"] = etatDeLaFenetreAppairage()
		sendJSON(w, http.StatusOK, carte)

	case http.MethodPost:
		if strings.TrimSpace(r.URL.Query().Get("fenetre")) != "" {
			j, e := ouvreFenetreAppairageDuHub()
			if e != nil {
				sendJSON(w, http.StatusInternalServerError, *e)
				return
			}
			sendJSON(w, http.StatusOK, map[string]any{
				"fenetre_ouverte": true,
				"jeton":           j.Jeton,
				"expire_le":       j.ExpireLe,
				"duree_minutes":   int(dureeAppairage.Minutes()),
			})
			return
		}

		var brut []byte
		if r.Body != nil {
			brut, _ = io.ReadAll(r.Body)
		}
		if strings.TrimSpace(string(brut)) == "" {
			if strings.TrimSpace(r.URL.Query().Get("activer")) != "" {
				sendJSON(w, http.StatusOK, clusterSansSecrets(map[string]any{"registre_actif": true}))
				return
			}
			sendJSON(w, http.StatusBadRequest, ClusterErreur{Code: "noeud_illisible", Message: "le corps de la demande n'est pas une entrée de registre", Recu: "(corps vide)", Attendu: "un objet JSON", Champ: "(corps)", Remediable: true})
			return
		}

		var n ClusterNode
		if err := json.Unmarshal(brut, &n); err != nil {
			sendJSON(w, http.StatusBadRequest, ClusterErreur{Code: "noeud_illisible", Message: "le corps de la demande n'est pas une entrée de registre", Recu: err.Error(), Attendu: "un objet JSON", Champ: "(corps)", Remediable: true})
			return
		}
		if strings.TrimSpace(n.Hote) == "" {
			if hote, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
				n.Hote = hote
			}
		}
		jeton := strings.TrimSpace(r.Header.Get(enteteJetonAppairage))
		inscrit, e := sInscritChezLeHub(n, jeton, etaitEteint)
		if e != nil {
			sendJSON(w, statutSelonErreurCluster(e), *e)
			return
		}
		sendJSON(w, http.StatusOK, clusterSansSecrets(map[string]any{"noeud": inscrit, "battement_secondes": dureeHeartbeatSecondes}))

	case http.MethodPatch:
		battu, e := battementNoeud(r.URL.Query().Get("node_id"))
		if e != nil {
			sendJSON(w, http.StatusNotFound, *e)
			return
		}
		mesureGardee := false
		var avisMesure string
		if r.Body != nil {
			if brut, _ := io.ReadAll(r.Body); strings.TrimSpace(string(brut)) != "" {
				var hb NodeHeartbeat
				if err := json.Unmarshal(brut, &hb); err != nil {
					avisMesure = "le battement reçu n'est pas lisible : " + err.Error()
				} else {
					if strings.TrimSpace(hb.NodeID) == "" {
						hb.NodeID = battu.NodeID
					}
					if e := consigneBattementDuNoeud(hb); e != nil {
						avisMesure = e.Code + " : " + e.Message
					} else {
						mesureGardee = true
					}
				}
			}
		}
		rendu := map[string]any{"node_id": battu.NodeID, "derniere_vue": battu.DerniereVue, "vie": vieDuNoeud(battu)}
		if mesureGardee {
			rendu["mesure_gardee"] = true
		}
		if avisMesure != "" {
			rendu["avis_mesure"] = avisMesure
		}
		sendJSON(w, http.StatusOK, clusterSansSecrets(rendu))

	default:
		sendJSON(w, http.StatusMethodNotAllowed, ClusterErreur{Code: "methode_refusee", Message: "le registre se lit, s'écrit par une inscription, se tient par un battement", Recu: r.Method, Attendu: "GET | POST | PATCH", Champ: "(méthode)", Remediable: true})
	}
}
