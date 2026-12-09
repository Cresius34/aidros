package aidros

import "strings"

const bkBattements = "cluster_battements"

func cleDuBattement(nodeID string) string {
	return "battement:" + nodeID
}

func consigneBattementDuNoeud(hb NodeHeartbeat) *ClusterErreur {
	if strings.TrimSpace(hb.NodeID) == "" {
		return &ClusterErreur{
			Code:       "battement_sans_identifiant",
			Message:    "un battement sans identifiant ne dit rien de personne, donc on ne sait sous qui le ranger",
			Recu:       "(vide)",
			Attendu:    "un node_id",
			Champ:      "node_id",
			Remediable: false,
		}
	}
	if err := putJSON(bkBattements, cleDuBattement(hb.NodeID), hb); err != nil {
		return &ClusterErreur{
			Code:       "battement_non_enregistre",
			Message:    "le battement est arrivé mais n'a pas pu être rangé : la mesure est perdue",
			Recu:       err.Error(),
			Attendu:    "aucune erreur du magasin",
			Champ:      "(magasin)",
			Remediable: true,
		}
	}
	return nil
}

func battementConserve(nodeID string) (NodeHeartbeat, bool) {
	if strings.TrimSpace(nodeID) == "" {
		return NodeHeartbeat{}, false
	}
	var hb NodeHeartbeat
	if !getJSON(bkBattements, cleDuBattement(nodeID), &hb) {
		return NodeHeartbeat{}, false
	}
	if hb.NodeID == "" {
		return NodeHeartbeat{}, false
	}
	return hb, true
}

func vramLibreMinDuBattement(hb NodeHeartbeat) (minMiB int, cartes int, mesure bool) {
	for _, g := range hb.Gpu {
		if g.VramLibreMiB == nil {
			continue
		}
		v := *g.VramLibreMiB
		if !mesure || v < minMiB {
			minMiB = v
		}
		mesure = true
		cartes++
	}
	return minMiB, cartes, mesure
}
