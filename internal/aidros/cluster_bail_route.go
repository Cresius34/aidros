package aidros

import (
	"net/http"
	"strconv"
	"strings"
)

func codeHTTPDuRefusDuBail(e *ClusterErreur) int {
	switch e.Code {
	case "bail_inconnu":
		return http.StatusNotFound
	case "bail_expire", "bail_sur_job_termine", "duree_renouvellement_trop_longue",
		"bail_sans_echeance_lisible", "moteur_en_service", "job_inconnu", "transition_interdite", "reservation_negative":
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

func handleClusterBaux(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	if r.Method == http.MethodGet {
		baux := make([]map[string]any, 0)
		for _, res := range listeDesBaux() {
			etat := etatDuBail(res)
			ligne := map[string]any{
				cleDonneeReservationID: res.ReservationID,
				"job_id":               res.JobID,
				"node_id":              res.NodeID,
				"carte":                res.GpuID,
				"vram_reservee_mib":    res.VramReserveeMiB,
				"accordee_le":          res.AccordeeLe,
				"expire_le":            res.ExpireLe,
				"vie":                  etat.VieNoeud,
				"expire":               etat.Expire,
				"echeance_lisible":     etat.EcheanceRelue,
			}
			if res.RenouveleeLe != "" {
				ligne["renouvelee_le"] = res.RenouveleeLe
			}
			if etat.JobExiste {
				ligne["etat_du_job"] = etat.EtatJob
			}
			baux = append(baux, ligne)
		}
		sendJSON(w, http.StatusOK, clusterSansSecrets(map[string]any{
			"baux":       baux,
			"baux_total": len(baux),
			"horodatage": heureDuJob(),
		}))
		return
	}

	if r.Method != http.MethodPost {
		sendJSON(w, http.StatusMethodNotAllowed, ClusterErreur{Code: "methode_refusee", Message: "un bail se lit par un GET, se renouvelle et se libère par un POST", Recu: r.Method, Attendu: http.MethodPost, Champ: "(méthode)", Remediable: true})
		return
	}

	if strings.TrimSpace(q.Get(cleReconcilier)) != "" {
		sendJSON(w, http.StatusOK, carteDesBaux(reconcilieLesBaux()))
		return
	}

	rid := strings.TrimSpace(q.Get(cleDonneeReservationID))
	if rid == "" {
		sendJSON(w, http.StatusUnprocessableEntity, ClusterErreur{Code: "reservation_sans_identifiant", Message: "on ne renouvelle et on ne libère qu'un bail nommé", Recu: "(vide)", Attendu: cleDonneeReservationID, Champ: cleDonneeReservationID, Remediable: true})
		return
	}

	switch {
	case strings.TrimSpace(q.Get(cleRenouveler)) != "":
		secondes := plancherDureeResaSec
		if brut := strings.TrimSpace(q.Get(cleDuree)); brut != "" {
			n, err := strconv.Atoi(brut)
			if err != nil {
				sendJSON(w, http.StatusUnprocessableEntity, ClusterErreur{Code: "duree_illisible", Message: "la durée de renouvellement n'est pas un nombre de secondes", Recu: brut, Attendu: "un entier", Champ: cleDuree, Remediable: true})
				return
			}
			secondes = n
		}
		res, e := renouvelleLaReservation(rid, secondes)
		if e != nil {
			sendJSON(w, codeHTTPDuRefusDuBail(e), *e)
			return
		}
		sendJSON(w, http.StatusOK, clusterSansSecrets(map[string]any{
			cleDonneeReservationID: res.ReservationID,
			"renouvelee_le":        res.RenouveleeLe,
			"expire_le":            res.ExpireLe,
		}))

	case strings.TrimSpace(q.Get(cleLiberer)) != "":
		forcer := strings.TrimSpace(q.Get(cleForcer)) != ""
		motif := strings.TrimSpace(q.Get("motif"))
		if e := libereLaReservation(rid, forcer, motif); e != nil {
			sendJSON(w, codeHTTPDuRefusDuBail(e), *e)
			return
		}
		sendJSON(w, http.StatusOK, clusterSansSecrets(map[string]any{
			cleDonneeReservationID: rid,
			"libere":               true,
			"force":                forcer,
		}))

	default:
		sendJSON(w, http.StatusUnprocessableEntity, ClusterErreur{Code: "action_du_bail_inconnue", Message: "un bail se renouvelle ou se libère, jamais les deux à la fois ni aucun", Recu: "(aucune action)", Attendu: cleRenouveler + " ou " + cleLiberer, Champ: "(requête)", Remediable: true})
	}
}
