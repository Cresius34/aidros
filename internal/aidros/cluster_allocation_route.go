package aidros

import (
	"encoding/json"
	"net/http"
	"strings"
)

const (
	cleCorpsJobID     = "job_id"
	cleRenduPlace     = "place"
	cleRenduReserve   = "reserve"
	cleRenduNoeud     = "node_id"
	cleRenduCarte     = "carte"
	cleRenduResaID    = "reservation_id"
	cleRenduVram      = "vram_reservee_mib"
	cleRenduMotif     = "motif"
	plafondCorpsRoute = 32 << 10
)

func codeHTTPDuRefus(e *ClusterErreur) int {
	switch e.Code {
	case "registre_eteint":
		return http.StatusServiceUnavailable
	case "job_inconnu":
		return http.StatusNotFound
	case "job_pas_en_file", "aucun_candidat", "aucun_noeud_eligible", "vram_insuffisante", "ram_insuffisante",
		"lecture_vram_absente", "lecture_ram_absente", "reserve_au_dessus_du_plafond", "transition_interdite",
		"exigence_negative", "reservation_negative", codeJobReglageRefuse, codeJobExigenceInconnue:
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

func handleClusterAllocation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		sendJSON(w, http.StatusMethodNotAllowed, ClusterErreur{Code: "methode_refusee", Message: "placer un job se demande par un POST", Recu: r.Method, Attendu: http.MethodPost, Champ: "(méthode)", Remediable: true})
		return
	}

	var demande struct {
		JobID string `json:"job_id"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, plafondCorpsRoute)).Decode(&demande); err != nil {
			sendJSON(w, http.StatusBadRequest, ClusterErreur{Code: "corps_illisible", Message: "la demande d'allocation n'est pas du JSON", Recu: err.Error(), Attendu: `{"job_id": "…"}`, Champ: "(corps)", Remediable: true})
			return
		}
	}
	if strings.TrimSpace(demande.JobID) == "" {
		sendJSON(w, http.StatusUnprocessableEntity, ClusterErreur{Code: "job_sans_identifiant", Message: "on ne peut placer qu'un job nommé", Recu: "(vide)", Attendu: cleCorpsJobID, Champ: cleCorpsJobID, Remediable: true})
		return
	}

	res, e := placeLeJob(demande.JobID)
	if e != nil {
		sendJSON(w, codeHTTPDuRefus(e), *e)
		return
	}

	sendJSON(w, http.StatusOK, map[string]any{
		cleRenduPlace:   true,
		cleRenduReserve: true,
		cleRenduNoeud:   res.Reservation.NodeID,
		cleRenduCarte:   res.Reservation.GpuID,
		cleRenduResaID:  res.Reservation.ReservationID,
		cleRenduVram:    res.Reservation.VramReserveeMiB,
		cleRenduMotif:   res.Decision.Motif,
	})
}
