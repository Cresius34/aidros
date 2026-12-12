package aidros

const (
	emetteurAnnulation = "hub-annulation"

	cleRefusJobDejaTermine = "job_deja_termine"
	cleRenduAnnule         = "annule"
	cleRenduBailLeve       = "bail_leve"
	cleRenduExecutionClose = "execution_closee"
	cleCodeJobAnnule       = "job_annule"
)

type resultatAnnulation struct {
	Job            ClusterJob
	ExecutionID    string
	ExecutionClose bool
	BailLeve       bool
	ReservationID  string
}

func annulerLeJob(jobID, motif string) (resultatAnnulation, *ClusterErreur) {
	if motif == "" {
		motif = "annulé par le Hub"
	}

	j, vu := jobDuMagasin(jobID)
	if !vu {
		return resultatAnnulation{}, &ClusterErreur{
			Code:       cleRefusJobInconnu,
			Message:    "le job à annuler n'est pas dans le magasin",
			Recu:       jobID,
			Attendu:    "un job déjà reçu par le Hub",
			Champ:      "job_id",
			Remediable: true,
		}
	}

	if estUnJobTermine(j.Etat) {
		return resultatAnnulation{}, &ClusterErreur{
			Code:       cleRefusJobDejaTermine,
			Message:    "ce job est " + j.Etat + " : il ne reste rien à arrêter, et son histoire est écrite",
			Recu:       j.Etat,
			Attendu:    "un job qui court encore (" + jobAccepte + ", " + jobEnFile + ", " + jobReserve + ", " + jobEnCours + ", " + jobFinalise + ")",
			Champ:      "etat",
			Remediable: true,
		}
	}

	if e := transitionDuJob(j.Etat, jobAnnule, evenementAnnule); e != nil {
		return resultatAnnulation{}, e
	}

	maintenant := heureDuJob()
	resultat := resultatAnnulation{Job: j}

	executionID := ""
	if executions := executionsDuJob(j.JobID); len(executions) > 0 {
		if ouverte, trouvee := executionOuverteDuJob(executions); trouvee {
			ouverte.Etat = jobAnnule
			ouverte.Fin = maintenant
			ouverte.Erreur = &ClusterErreur{
				Code:       cleCodeJobAnnule,
				Message:    motif,
				Recu:       j.Etat,
				Attendu:    "une exécution menée jusqu'à son terme",
				Champ:      "etat",
				Remediable: true,
			}
			if e := ecrireLExecution(ouverte); e != nil {
				return resultatAnnulation{}, e
			}
			executionID = ouverte.ExecutionID
			resultat.ExecutionID = ouverte.ExecutionID
			resultat.ExecutionClose = true
		}
	}

	if bail, bailTrouve := bailDuJob(j.JobID); bailTrouve {
		if e := effaceLaReservation(bail.ReservationID); e != nil {
			return resultatAnnulation{}, e
		}
		resultat.BailLeve = true
		resultat.ReservationID = bail.ReservationID
	}

	j.Etat = jobAnnule
	j.MisAJourLe = maintenant
	if e := ecrireLeJob(j); e != nil {
		return resultatAnnulation{}, e
	}
	resultat.Job = j

	donnees := map[string]any{cleDonneeMotif: motif}
	if executionID != "" {
		donnees["execution_id"] = executionID
	}
	if resultat.ReservationID != "" {
		donnees[cleDonneeReservationID] = resultat.ReservationID
	}

	if e := enregistrerLEvenement(JobEvent{
		SchemaVersion: schemaVersion,
		JobID:         j.JobID,
		Type:          evenementAnnule,
		Emetteur:      emetteurAnnulation,
		ExecutionID:   executionID,
		Message:       motif,
		Donnees:       donnees,
	}); e != nil {
		return resultatAnnulation{}, e
	}

	return resultat, nil
}
