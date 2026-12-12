package aidros

import (
	"encoding/json"
	"net/http"
	"strings"
)

const (
	cleRenduRapportFermee    = "execution_fermee"
	cleRenduRapportIncertain = "resultat_incertain"
	cleRenduRapportRelance   = "relance_autorisee"
)

func codeHTTPDuRefusDuRapport(e *ClusterErreur) int {
	switch e.Code {
	case codeRapportEvenementRef, codeRapportSansOuverture,
		codeRapportSansNoeud, codeRapportProgressionRef:
		return http.StatusUnprocessableEntity
	default:
		return codeHTTPDuRefusDuJob(e)
	}
}

type rapportDuJobRecu struct {
	JobID       string         `json:"job_id"`
	Type        string         `json:"type"`
	NodeID      string         `json:"node_id"`
	Message     string         `json:"message"`
	Progression *int           `json:"progression_pct"`
	Resultat    map[string]any `json:"resultat"`
	Erreur      *ClusterErreur `json:"erreur"`
	ArtifactIDs []string       `json:"artifact_ids"`
}

func handleClusterRapport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		sendJSON(w, http.StatusMethodNotAllowed, ClusterErreur{Code: cleRefusMethode, Message: "un compte rendu d'exécution se dépose par un POST ; il se lit par le détail du job", Recu: r.Method, Attendu: http.MethodPost, Champ: "(méthode)", Remediable: true})
		return
	}

	var recu rapportDuJobRecu
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, plafondCorpsRapport)).Decode(&recu); err != nil {
			sendJSON(w, http.StatusBadRequest, ClusterErreur{Code: cleRefusCorpsIllisible, Message: "le compte rendu n'est pas du JSON", Recu: err.Error(), Attendu: `{"job_id": "…", "type": "job.started"}`, Champ: "(corps)", Remediable: true})
			return
		}
	}

	carte, e := rapporteLeJob(
		strings.TrimSpace(recu.JobID),
		strings.TrimSpace(recu.Type),
		recu.NodeID,
		strings.TrimSpace(recu.Message),
		recu.Progression,
		recu.Resultat,
		recu.Erreur,
		recu.ArtifactIDs,
	)
	if e != nil {
		sendJSON(w, codeHTTPDuRefusDuRapport(e), *e)
		return
	}

	execution := map[string]any(nil)
	for _, ex := range executionsDuJob(carte.JobID) {
		if ex.ExecutionID == carte.ExecutionID {
			execution = carteDeLExecutionPourLaRoute(ex)
		}
	}

	sendJSON(w, http.StatusOK, clusterSansSecrets(map[string]any{
		cleRenduJob:              carte.JobID,
		cleRenduEtat:             carte.Etat,
		"type":                   carte.Evenement,
		"execution_id":           carte.ExecutionID,
		"tentative":              carte.Tentative,
		cleRenduRapportFermee:    carte.Fermee,
		cleRenduRapportIncertain: carte.ResultatIncertain,
		cleRenduRapportRelance:   carte.Relance,
		cleRenduMotif:            carte.Motif,
		"execution":              execution,
		cleRenduEvenementsEcrits: len(cartesDesEvenementsDuJob(carte.JobID)),
		cleRenduHorodatage:       heureDuJob(),
	}))
}
