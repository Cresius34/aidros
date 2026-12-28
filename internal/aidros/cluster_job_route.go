package aidros

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
)

const (
	emetteurReception = "hub-reception"

	plafondCorpsDemandeDeJob = 256 << 10

	cleCorpsOperation   = "operation"
	cleCorpsExigences   = "requirements"
	cleCorpsCible       = "target"
	cleCorpsEntree      = "input"
	cleCorpsRelance     = "retry"
	cleCorpsIdempotence = "idempotency_key"

	cleQuestionJob     = "job"
	cleQuestionAnnuler = "annuler"

	cleRenduJobs             = "jobs"
	cleRenduJobsTotal        = "jobs_total"
	cleRenduJob              = "job"
	cleRenduEvenements       = "evenements"
	cleRenduExecutions       = "executions"
	cleRenduEvenementsEcrits = "evenements_ecrits"
	cleRenduDejaConnu        = "deja_connu"
	cleRenduAccepte          = "accepte"
	cleRenduEnFile           = "mis_en_file"
	cleRenduTaches           = "taches"
	cleRenduHorodatage       = "horodatage"
	cleRenduCreeLe           = "cree_le"
	cleRenduMisAJourLe       = "mis_a_jour_le"
	cleRenduArtefacts        = "artifact_ids"
	cleRenduResultat         = "resultat"
	cleRenduErreur           = "erreur"
	cleRenduSchema           = "schema_version"
	cleRenduEtat             = "etat"
	cleRenduPriorite         = "priorite"
	cleRenduTimeout          = "timeout_s"
	cleRenduPanier           = "panier"

	cleRefusJobInconnu     = "job_inconnu"
	cleRefusMethode        = "methode_refusee"
	cleRefusCorpsIllisible = "corps_illisible"
	cleRefusSansOperation  = "job_sans_operation"
)

func codeHTTPDuRefusDuJob(e *ClusterErreur) int {
	switch e.Code {
	case cleRefusJobInconnu:
		return http.StatusNotFound
	case cleRefusSansOperation, cleRefusJobDejaTermine,
		codeJobReglageRefuse, codeJobExigenceInconnue, codeRegimeInconnu,
		codeJobEtatInconnu, codeJobNatureInconnue, codeJobSansIdentifiant,
		codeJobTransitionRef, codeJobEvenementInco:
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

func carteDuJobPourLaRoute(j ClusterJob) map[string]any {
	carte := map[string]any{
		cleRenduSchema:   j.SchemaVersion,
		"job_id":         j.JobID,
		"request_id":     j.RequestID,
		cleRenduPriorite: j.Priorite,
		cleRenduEtat:     j.Etat,
		cleRenduTimeout:  j.TimeoutS,
		cleRenduPanier:   panierDuJob(j.Etat),
	}
	if j.IdempotencyKey != "" {
		carte[cleCorpsIdempotence] = j.IdempotencyKey
	}
	if len(j.Requirements) > 0 {
		carte[cleCorpsExigences] = j.Requirements
	}
	if len(j.Target) > 0 {
		carte[cleCorpsCible] = j.Target
	}
	if len(j.Input) > 0 {
		carte[cleCorpsEntree] = j.Input
	}
	if len(j.Retry) > 0 {
		carte[cleCorpsRelance] = j.Retry
	}
	if j.CreeLe != "" {
		carte[cleRenduCreeLe] = j.CreeLe
	}
	if j.MisAJourLe != "" {
		carte[cleRenduMisAJourLe] = j.MisAJourLe
	}
	if len(j.ArtifactIDs) > 0 {
		carte[cleRenduArtefacts] = j.ArtifactIDs
	}
	if j.Resultat != nil {
		carte[cleRenduResultat] = j.Resultat
	}
	if j.Erreur != nil {
		carte[cleRenduErreur] = j.Erreur
	}
	return clusterSansSecrets(carte)
}

func carteDeLEvenementPourLaRoute(ev JobEvent) map[string]any {
	carte := map[string]any{
		cleRenduSchema: ev.SchemaVersion,
		"event_id":     ev.EventID,
		"job_id":       ev.JobID,
		"date":         ev.Date,
		"type":         ev.Type,
		"emetteur":     ev.Emetteur,
	}
	if ev.ExecutionID != "" {
		carte["execution_id"] = ev.ExecutionID
	}
	if ev.ProgressionPct != nil {
		carte["progression_pct"] = *ev.ProgressionPct
	}
	if ev.Message != "" {
		carte["message"] = ev.Message
	}
	if len(ev.Donnees) > 0 {
		carte["donnees"] = ev.Donnees
	}
	return clusterSansSecrets(carte)
}

func carteDeLExecutionPourLaRoute(ex JobExecution) map[string]any {
	carte := map[string]any{
		cleRenduSchema: ex.SchemaVersion,
		"execution_id": ex.ExecutionID,
		"job_id":       ex.JobID,
		"tentative":    ex.Tentative,
		"node_id":      ex.NodeID,
		cleRenduEtat:   ex.Etat,
		"debut":        ex.Debut,
	}
	if ex.ReservationID != "" {
		carte[cleRenduResaID] = ex.ReservationID
	}
	if ex.Fin != "" {
		carte["fin"] = ex.Fin
	}
	if ex.ProgressionPct != nil {
		carte["progression_pct"] = *ex.ProgressionPct
	}
	if ex.Resultat != nil {
		carte[cleRenduResultat] = ex.Resultat
	}
	if ex.Erreur != nil {
		carte[cleRenduErreur] = ex.Erreur
	}
	return clusterSansSecrets(carte)
}

func cartesDesEvenementsDuJob(jobID string) []map[string]any {
	lues := evenementsDuJob(jobID)
	cartes := make([]map[string]any, 0, len(lues))
	for _, ev := range lues {
		cartes = append(cartes, carteDeLEvenementPourLaRoute(ev))
	}
	return cartes
}

func cartesDesExecutionsDuJob(jobID string) []map[string]any {
	lues := executionsDuJob(jobID)
	cartes := make([]map[string]any, 0, len(lues))
	for _, ex := range lues {
		cartes = append(cartes, carteDeLExecutionPourLaRoute(ex))
	}
	return cartes
}

func trierLesJobsPourLaVue(jobs []ClusterJob) {
	sort.SliceStable(jobs, func(i, j int) bool {
		if jobs[i].Priorite != jobs[j].Priorite {
			return jobs[i].Priorite > jobs[j].Priorite
		}
		if jobs[i].CreeLe != jobs[j].CreeLe {
			return jobs[i].CreeLe < jobs[j].CreeLe
		}
		return jobs[i].JobID < jobs[j].JobID
	})
}

type demandeDuJobRecue struct {
	Operation    string            `json:"operation"`
	RequestID    string            `json:"request_id"`
	Idempotency  string            `json:"idempotency_key"`
	Priorite     int               `json:"priorite"`
	TimeoutS     *int              `json:"timeout_s"`
	Requirements map[string]int    `json:"requirements"`
	Target       map[string]string `json:"target"`
	Input        map[string]any    `json:"input"`
	Retry        map[string]string `json:"retry"`
}

func carteDeLaListeDesJobs() map[string]any {
	jobs := listeDesJobsDuMagasin()
	trierLesJobsPourLaVue(jobs)
	cartes := make([]map[string]any, 0, len(jobs))
	for _, j := range jobs {
		cartes = append(cartes, carteDuJobPourLaRoute(j))
	}
	return map[string]any{
		cleRenduJobs:       cartes,
		cleRenduJobsTotal:  len(cartes),
		cleRenduTaches:     tachesDuMagasin(),
		cleRenduHorodatage: heureDuJob(),
	}
}

func carteDuJobDetaille(jobID string) map[string]any {
	j, vu := jobDuMagasin(jobID)
	if !vu {
		return nil
	}
	return map[string]any{
		cleRenduJob:        carteDuJobPourLaRoute(j),
		cleRenduEvenements: cartesDesEvenementsDuJob(jobID),
		cleRenduExecutions: cartesDesExecutionsDuJob(jobID),
		cleRenduHorodatage: heureDuJob(),
	}
}

func handleClusterJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if detail := strings.TrimSpace(r.URL.Query().Get(cleQuestionJob)); detail != "" {
			carte := carteDuJobDetaille(detail)
			if carte == nil {
				sendJSON(w, http.StatusNotFound, ClusterErreur{Code: cleRefusJobInconnu, Message: "le job demandé n'est pas dans le magasin", Recu: detail, Attendu: "un job déjà reçu", Champ: "job_id", Remediable: true})
				return
			}
			sendJSON(w, http.StatusOK, carte)
			return
		}
		sendJSON(w, http.StatusOK, carteDeLaListeDesJobs())
		return
	}

	if r.Method != http.MethodPost {
		sendJSON(w, http.StatusMethodNotAllowed, ClusterErreur{Code: cleRefusMethode, Message: "une demande de job se dépose par un POST, se lit par un GET", Recu: r.Method, Attendu: http.MethodPost, Champ: "(méthode)", Remediable: true})
		return
	}

	if demandeAnnulation := strings.TrimSpace(r.URL.Query().Get(cleQuestionAnnuler)); demandeAnnulation != "" {
		resultat, e := annulerLeJob(demandeAnnulation, strings.TrimSpace(r.URL.Query().Get(cleDonneeMotif)))
		if e != nil {
			sendJSON(w, codeHTTPDuRefusDuJob(e), *e)
			return
		}
		sendJSON(w, http.StatusOK, clusterSansSecrets(map[string]any{
			cleRenduAnnule:           true,
			cleRenduJob:              carteDuJobPourLaRoute(resultat.Job),
			cleRenduExecutionClose:   resultat.ExecutionClose,
			cleRenduBailLeve:         resultat.BailLeve,
			cleRenduEvenementsEcrits: []string{evenementAnnule},
			cleRenduHorodatage:       heureDuJob(),
		}))
		return
	}

	var recue demandeDuJobRecue
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, plafondCorpsDemandeDeJob)).Decode(&recue); err != nil {
			sendJSON(w, http.StatusBadRequest, ClusterErreur{Code: cleRefusCorpsIllisible, Message: "la demande de job n'est pas du JSON", Recu: err.Error(), Attendu: `{"operation": "…"}`, Champ: "(corps)", Remediable: true})
			return
		}
	}
	operation := strings.TrimSpace(recue.Operation)
	if operation == "" {
		sendJSON(w, http.StatusUnprocessableEntity, ClusterErreur{Code: cleRefusSansOperation, Message: "un job sans opération ne dit rien de ce qu'on demande", Recu: "(vide)", Attendu: "une opération", Champ: cleCorpsOperation, Remediable: true})
		return
	}

	job := jobNeuf(operation, recue.RequestID, recue.Idempotency)
	job.Priorite = recue.Priorite
	if recue.TimeoutS != nil {
		job.TimeoutS = *recue.TimeoutS
	}
	if len(recue.Requirements) > 0 {
		job.Requirements = recue.Requirements
	}
	if len(recue.Target) > 0 {
		if job.Target == nil {
			job.Target = map[string]string{}
		}
		for k, v := range recue.Target {
			job.Target[k] = v
		}
	}
	if len(recue.Input) > 0 {
		job.Input = recue.Input
	}
	if len(recue.Retry) > 0 {
		job.Retry = recue.Retry
	}

	if e := validationDuJob(job); e != nil {
		sendJSON(w, codeHTTPDuRefusDuJob(e), *e)
		return
	}

	empreinte := empreinteDeLaDemande(operation, recue.Idempotency, recue.RequestID)
	if existant, vu := jobParEmpreinte(empreinte); vu {
		sendJSON(w, http.StatusOK, map[string]any{
			cleRenduDejaConnu:  true,
			cleRenduAccepte:    true,
			cleRenduJob:        carteDuJobPourLaRoute(existant),
			cleRenduHorodatage: heureDuJob(),
		})
		return
	}

	job.JobID = identifiantDuJob("job")
	if e := ecrireLeJob(job); e != nil {
		sendJSON(w, codeHTTPDuRefusDuJob(e), *e)
		return
	}
	if empreinte != "" {
		if e := attacherEmpreinte(empreinte, job.JobID); e != nil {
			sendJSON(w, codeHTTPDuRefusDuJob(e), *e)
			return
		}
	}
	if e := enregistrerLEvenement(JobEvent{
		SchemaVersion: schemaVersion,
		JobID:         job.JobID,
		Type:          evenementAccepte,
		Emetteur:      emetteurReception,
		Message:       "le Hub a reçu la demande et l'a enregistrée",
	}); e != nil {
		sendJSON(w, codeHTTPDuRefusDuJob(e), *e)
		return
	}

	if e := transitionDuJob(jobAccepte, jobEnFile, evenementEnFile); e != nil {
		sendJSON(w, codeHTTPDuRefusDuJob(e), *e)
		return
	}
	job.Etat = jobEnFile
	if e := ecrireLeJob(job); e != nil {
		sendJSON(w, codeHTTPDuRefusDuJob(e), *e)
		return
	}
	if e := enregistrerLEvenement(JobEvent{
		SchemaVersion: schemaVersion,
		JobID:         job.JobID,
		Type:          evenementEnFile,
		Emetteur:      emetteurReception,
		Message:       "le Hub a mis la demande en file",
	}); e != nil {
		sendJSON(w, codeHTTPDuRefusDuJob(e), *e)
		return
	}

	sendJSON(w, http.StatusCreated, map[string]any{
		cleRenduAccepte:          true,
		cleRenduEnFile:           true,
		cleRenduDejaConnu:        false,
		cleRenduEvenementsEcrits: len(cartesDesEvenementsDuJob(job.JobID)),
		cleRenduJob:              carteDuJobPourLaRoute(job),
		cleRenduHorodatage:       heureDuJob(),
	})
}
