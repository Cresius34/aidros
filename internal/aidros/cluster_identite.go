package aidros

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const bkCluster = "cluster"

const (
	cleNoeud       = "noeud"
	cleAppairage   = "appairage"
	dureeAppairage = 15 * time.Minute
)

func noeudDuJour() (ClusterNode, error) {
	var n ClusterNode
	if getJSON(bkCluster, cleNoeud, &n) && n.NodeID != "" {
		n.DerniereVue = time.Now().UTC().Format(time.RFC3339)
		return n, nil
	}
	nodeID := empreinteHasardee(16)
	if nodeID == "" {
		return n, fmt.Errorf("l'identité du nœud ne peut pas être créée sans source aléatoire")
	}
	n = ClusterNode{
		SchemaVersion:      schemaVersion,
		ProtocoleMajeur:    protocoleMajeur,
		ProtocoleMineur:    protocoleMineur,
		NodeID:             nodeID,
		NomAffiche:         nomMachine(),
		Role:               roleAgent,
		EtatEnregistrement: enregistrementInconnu,
	}
	maintenant := time.Now().UTC().Format(time.RFC3339)
	n.PremiereVue = maintenant
	n.DerniereVue = maintenant
	if err := putJSON(bkCluster, cleNoeud, n); err != nil {
		return n, err
	}
	var relu ClusterNode
	if !getJSON(bkCluster, cleNoeud, &relu) || relu.NodeID != n.NodeID {
		return n, fmt.Errorf("l'identité écrite ne se relit pas : écrit %q, relu %q", n.NodeID, relu.NodeID)
	}
	return relu, nil
}

func nomMachine() string {
	if h, err := os.Hostname(); err == nil {
		if h = strings.TrimSpace(h); h != "" {
			return h
		}
	}
	return "cette machine"
}

func empreinteHasardee(nOctets int) string {
	b := make([]byte, nOctets)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

func enregistreNoeud(role, etat string) (ClusterNode, *ClusterErreur) {
	n, err := noeudDuJour()
	if err != nil {
		return n, &ClusterErreur{Code: "identite_illisible", Message: "l'identité de la machine n'a pas pu être lue", Recu: err.Error(), Champ: "node_id", Remediable: true}
	}
	if role != roleHub && role != roleAgent && role != roleLesDeux {
		return n, &ClusterErreur{Code: "role_inconnu", Message: "ce rôle n'est pas du protocole Aidros", Recu: role, Attendu: roleAgent + " | " + roleHub + " | " + roleLesDeux, Champ: "role", Remediable: true}
	}
	if etat != enregistrementEnregistre && etat != enregistrementRevoque && etat != enregistrementEnAttente {
		return n, &ClusterErreur{Code: "etat_enregistrement_inconnu", Message: "cet état d'enregistrement n'est pas du protocole Aidros", Recu: etat, Attendu: enregistrementEnregistre + " | " + enregistrementRevoque + " | " + enregistrementEnAttente, Champ: "etat_enregistrement", Remediable: true}
	}
	n.Role = role
	n.EtatEnregistrement = etat
	n.DerniereVue = time.Now().UTC().Format(time.RFC3339)
	if err := putJSON(bkCluster, cleNoeud, n); err != nil {
		return n, &ClusterErreur{Code: "identite_non_enregistree", Message: "l'état d'enregistrement n'a pas pu être écrit", Recu: err.Error(), Champ: "etat_enregistrement", Remediable: true}
	}
	return n, nil
}

type jetonAppairage struct {
	Jeton    string `json:"jeton"`
	CreeLe   string `json:"cree_le"`
	ExpireLe string `json:"expire_le"`
	Consomme bool   `json:"consomme"`
	NodeID   string `json:"node_id,omitempty"`
	NoeudLie string `json:"noeud_lie,omitempty"`
}

func creeJetonAppairage() (jetonAppairage, error) {
	jeton := empreinteHasardee(16)
	if jeton == "" {
		return jetonAppairage{}, fmt.Errorf("le jeton d'appairage ne peut pas être créé sans source aléatoire")
	}
	j := jetonAppairage{
		Jeton:    jeton,
		CreeLe:   time.Now().UTC().Format(time.RFC3339),
		ExpireLe: time.Now().UTC().Add(dureeAppairage).Format(time.RFC3339),
	}
	if err := putJSON(bkCluster, cleAppairage, j); err != nil {
		return j, err
	}
	return j, nil
}

func valideJetonAppairage(recu, noeudQuiDemande string) *ClusterErreur {
	var j jetonAppairage
	if !getJSON(bkCluster, cleAppairage, &j) || j.Jeton == "" {
		return &ClusterErreur{Code: "appairage_absent", Message: "aucune procédure d'enregistrement n'est ouverte sur ce Hub", Recu: noeudQuiDemande, Attendu: "un jeton ouvert", Champ: "jeton", Remediable: false}
	}
	if j.Consomme {
		return &ClusterErreur{Code: "appairage_deja_consomme", Message: "ce jeton a déjà servi, un second Agent ne peut pas le brûler", Recu: noeudQuiDemande, Attendu: "un jeton neuf", Champ: "jeton", Remediable: false}
	}
	if j.ExpireLe <= time.Now().UTC().Format(time.RFC3339) {
		return &ClusterErreur{Code: "appairage_perime", Message: "la fenêtre d'enregistrement est fermée", Recu: j.ExpireLe, Attendu: "> maintenant", Champ: "expire_le", Remediable: true}
	}
	if recu != j.Jeton {
		return &ClusterErreur{Code: "appairage_incorrect", Message: "le jeton ne correspond pas", Recu: "jeton fourni", Attendu: "le jeton ouvert par ce Hub", Champ: "jeton", Remediable: true}
	}
	j.Consomme = true
	j.NoeudLie = noeudQuiDemande
	if err := putJSON(bkCluster, cleAppairage, j); err != nil {
		return &ClusterErreur{Code: "appairage_non_marque", Message: "le jeton a été accepté mais sa consommation n'a pas été écrite", Recu: err.Error(), Champ: "consomme", Remediable: true}
	}
	return nil
}

func handleClusterNode(w http.ResponseWriter, r *http.Request) {
	n, err := noeudDuJour()
	if err != nil {
		sendJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "identité de la machine illisible — réessaie dans un instant",
		})
		return
	}
	capacites := []string{}
	var caps []WorkerCapability
	if getJSON(bkCluster, cleAgentCapacites, &caps) {
		for _, c := range caps {
			if c.CapabiliteID != "" {
				capacites = append(capacites, c.CapabiliteID)
			}
		}
	}
	carte := map[string]any{
		"node_id":             n.NodeID,
		"nom_affiche":         n.NomAffiche,
		"role":                n.Role,
		"etat_enregistrement": n.EtatEnregistrement,
		"protocole_majeur":    n.ProtocoleMajeur,
		"protocole_mineur":    n.ProtocoleMineur,
		"schema_version":      n.SchemaVersion,
		"premiere_vue":        n.PremiereVue,
		"derniere_vue":        n.DerniereVue,
		"capacites":           capacites,
	}
	if pemCert, empreinte, e := certificatDuNoeud(n.NodeID); e == nil {
		carte["certificat"] = pemCert
		carte["certificat_empreinte"] = empreinte
		carte["certificat_expire_le"] = certificatExpireLe(pemCert)
	} else {
		carte["certificat_avis"] = e.Code + " : " + e.Message
	}
	sendJSON(w, http.StatusOK, clusterSansSecrets(carte))
}

func noeudEnRegistre() (ClusterNode, bool) {
	var n ClusterNode
	if !getJSON(bkCluster, cleNoeud, &n) {
		return n, false
	}
	var brut map[string]any
	if json.Unmarshal(getBytes(bkCluster, cleNoeud), &brut) != nil {
		return n, false
	}
	if brut["node_id"] == nil {
		return n, false
	}
	return n, true
}

func reconnexionNoeud() (ClusterNode, *ClusterErreur) {
	n, ok := noeudEnRegistre()
	if !ok || n.NodeID == "" {
		return n, &ClusterErreur{Code: "noeud_jamais_appaire", Message: "aucune identité n'est sur ce disque : la fenêtre d'enregistrement doit d'abord être ouverte", Recu: "aucun noeud", Attendu: "un noeud appairé", Champ: "node_id", Remediable: true}
	}
	if n.EtatEnregistrement == enregistrementRevoque {
		return n, &ClusterErreur{Code: "noeud_revoque", Message: "ce nœud a été révoqué, sa connexion est refusée", Recu: n.NodeID, Attendu: enregistrementEnregistre, Champ: "etat_enregistrement", Remediable: false}
	}
	n.DerniereVue = time.Now().UTC().Format(time.RFC3339)
	if err := putJSON(bkCluster, cleNoeud, n); err != nil {
		return n, &ClusterErreur{Code: "reconnexion_non_enregistree", Message: "la reconnexion n'a pas pu être écrite", Recu: err.Error(), Champ: "derniere_vue", Remediable: true}
	}
	return n, nil
}

var clesDeSecrets = []string{"jeton", "cle", "key", "secret", "token", "authorization", "mot_de_passe", "password", "sk-"}

var identifiantsPublics = []string{
	"node_id", "worker_id", "capabilite_id", "gpu_id", "reservation_id",
	"modele_id", "job_id", "request_id", "execution_id", "event_id",
	"artifact_id", "project_slug", "schema_version", "idempotency_key",
	"empreinte_sha256", "empreinte_verifiee_le", "certificat_empreinte",
	"certificat_expire_le",
}

func clusterSansSecrets(d map[string]any) map[string]any {
	if d == nil {
		return nil
	}
	out := make(map[string]any, len(d))
	for k, v := range d {
		if estUnIdentifiantPublic(k) {
			out[k] = v
			continue
		}
		if porteUnNomDeSecret(k) {
			continue
		}
		if s, estChaine := v.(string); estChaine && porteUneFormeDeCle(s) {
			continue
		}
		out[k] = v
	}
	return out
}

func estUnIdentifiantPublic(cle string) bool {
	c := strings.ToLower(strings.TrimSpace(cle))
	for _, id := range identifiantsPublics {
		if c == id {
			return true
		}
	}
	return false
}

func porteUnNomDeSecret(cle string) bool {
	c := strings.ToLower(strings.TrimSpace(cle))
	for _, m := range clesDeSecrets {
		if strings.Contains(c, m) {
			return true
		}
	}
	return false
}

func porteUneFormeDeCle(s string) bool {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "sk-") {
		return true
	}
	if len(s) < 32 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		hexadecimal := (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
		if !hexadecimal {
			return false
		}
	}
	return true
}
