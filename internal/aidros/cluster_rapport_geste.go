package aidros

import (
	"strconv"
	"strings"
)

const (
	emetteurAgent = "agent"

	plafondCorpsRapport   = 256 << 10
	plafondProgressionPct = 100

	codeRapportEvenementRef   = "rapport_evenement_refuse"
	codeRapportSansOuverture  = "rapport_sans_execution_ouverte"
	codeRapportSansNoeud      = "rapport_sans_noeud"
	codeRapportProgressionRef = "rapport_progression_refusee"
)

var evenementsDuRapport = []string{
	evenementDemarre,
	evenementProgres,
	evenementAcheve,
	evenementEchec,
}

var etatSelonLeRapport = map[string]string{
	evenementDemarre: jobEnCours,
	evenementProgres: jobEnCours,
	evenementAcheve:  jobReussi,
	evenementEchec:   jobEchoue,
}

var evenementsQuiOuvrent = []string{evenementDemarre}

var evenementsQuiFerment = []string{evenementAcheve, evenementEchec}

type carteRapportDuJob struct {
	JobID             string
	Etat              string
	Evenement         string
	ExecutionID       string
	Tentative         int
	Fermee            bool
	ResultatIncertain bool
	Relance           bool
	Motif             string
}

func evenementDuRapportAccepte(evenement string) bool {
	for _, autorise := range evenementsDuRapport {
		if evenement == autorise {
			return true
		}
	}
	return false
}

func fonctionDuRapport(evenement string) (vers string, ouvre bool, ferme bool) {
	vers, connu := etatSelonLeRapport[evenement]
	if !connu {
		return "", false, false
	}
	for _, nomme := range evenementsQuiOuvrent {
		if nomme == evenement {
			return vers, true, false
		}
	}
	for _, nomme := range evenementsQuiFerment {
		if nomme == evenement {
			return vers, false, true
		}
	}
	return vers, false, false
}

func executionOuverteDuJob(executions []JobExecution) (JobExecution, bool) {
	var ouverte JobExecution
	trouve := false
	for _, ex := range executions {
		if strings.TrimSpace(ex.Fin) != "" {
			continue
		}
		if !trouve || ex.Tentative > ouverte.Tentative {
			ouverte = ex
			trouve = true
		}
	}
	return ouverte, trouve
}

func prochaineTentativeDuJob(executions []JobExecution) int {
	haute := 0
	for _, ex := range executions {
		if ex.Tentative > haute {
			haute = ex.Tentative
		}
	}
	return haute + 1
}

func bailDuJob(jobID string) (ResourceReservation, bool) {
	if strings.TrimSpace(jobID) == "" {
		return ResourceReservation{}, false
	}
	var vivant ResourceReservation
	trouve := false
	for _, r := range listeDesBaux() {
		if r.JobID != jobID {
			continue
		}
		etat := etatDuBail(r)
		if etat.Expire || estUnJobTermine(etat.EtatJob) {
			continue
		}
		if !trouve || r.AccordeeLe > vivant.AccordeeLe {
			vivant = r
			trouve = true
		}
	}
	return vivant, trouve
}

func progressionDuRapport(brute *int) (*int, *ClusterErreur) {
	if brute == nil {
		return nil, nil
	}
	if *brute < 0 || *brute > plafondProgressionPct {
		return nil, &ClusterErreur{
			Code:       codeRapportProgressionRef,
			Message:    "une progression se dit en pourcentage : hors de cette échelle, elle ne se range nulle part",
			Recu:       strconv.Itoa(*brute),
			Attendu:    "zéro à " + strconv.Itoa(plafondProgressionPct),
			Champ:      "progression_pct",
			Remediable: true,
		}
	}
	n := *brute
	return &n, nil
}

func artefactsDuRapport(bruts []string) []string {
	gardes := make([]string, 0, len(bruts))
	for _, brut := range bruts {
		if propre := strings.TrimSpace(brut); propre != "" {
			gardes = append(gardes, propre)
		}
	}
	if len(gardes) == 0 {
		return nil
	}
	return gardes
}

func rapporteLeJob(jobID, evenement, noeud, message string, progressionRecue *int,
	resultat map[string]any, erreur *ClusterErreur, artefacts []string) (carteRapportDuJob, *ClusterErreur) {

	j, vu := jobDuMagasin(jobID)
	if !vu {
		return carteRapportDuJob{}, &ClusterErreur{
			Code:       cleRefusJobInconnu,
			Message:    "le job rapporté n'est pas dans le magasin",
			Recu:       jobID,
			Attendu:    "un job déjà reçu par le Hub",
			Champ:      cleCorpsJobID,
			Remediable: true,
		}
	}

	if !evenementJobConnu(evenement) {
		return carteRapportDuJob{}, &ClusterErreur{
			Code:       codeJobEvenementInco,
			Message:    "cet événement n'est pas du protocole Aidros : il ne peut rien annoncer",
			Recu:       evenement,
			Attendu:    listeDesEvenementsJob(),
			Champ:      "type",
			Remediable: true,
		}
	}
	if !evenementDuRapportAccepte(evenement) {
		return carteRapportDuJob{}, &ClusterErreur{
			Code:       codeRapportEvenementRef,
			Message:    "ce n'est pas un compte rendu d'exécution : le Hub émet les trois premiers événements lui-même, le réconciliateur émet le dernier",
			Recu:       evenement,
			Attendu:    strings.Join(evenementsDuRapport, " | "),
			Champ:      "type",
			Remediable: true,
		}
	}

	vers, ouvre, ferme := fonctionDuRapport(evenement)
	if e := transitionDuJob(j.Etat, vers, evenement); e != nil {
		return carteRapportDuJob{}, e
	}

	pct, e := progressionDuRapport(progressionRecue)
	if e != nil {
		return carteRapportDuJob{}, e
	}

	executions := executionsDuJob(j.JobID)
	ouverte, trouvee := executionOuverteDuJob(executions)

	if !ouvre && !trouvee {
		return carteRapportDuJob{}, &ClusterErreur{
			Code:       codeRapportSansOuverture,
			Message:    "aucune exécution n'est ouverte sur ce job : on ne peut ni le faire progresser ni le clore",
			Recu:       j.Etat,
			Attendu:    "une exécution ouverte, annoncée par " + evenementDemarre,
			Champ:      "execution_id",
			Remediable: true,
		}
	}

	maintenant := heureDuJob()
	carte := carteRapportDuJob{JobID: j.JobID, Etat: vers, Evenement: evenement}

	if ouvre && trouvee {
		carte.ExecutionID = ouverte.ExecutionID
		carte.Tentative = ouverte.Tentative
		return carte, nil
	}

	if ouvre {
		bail, bailTrouve := bailDuJob(j.JobID)
		quiFait := strings.TrimSpace(bail.NodeID)
		if !bailTrouve {
			quiFait = strings.TrimSpace(noeud)
		}
		if quiFait == "" {
			return carteRapportDuJob{}, &ClusterErreur{
				Code:       codeRapportSansNoeud,
				Message:    "démarrer une exécution sans machine nommée ne laisse rien à retrouver : ni bail ouvert, ni nœud déclaré",
				Recu:       "(vide)",
				Attendu:    cleRenduNoeud,
				Champ:      cleRenduNoeud,
				Remediable: true,
			}
		}
		ouverte = JobExecution{
			SchemaVersion:  schemaVersion,
			ExecutionID:    identifiantDuJob("exec"),
			JobID:          j.JobID,
			Tentative:      prochaineTentativeDuJob(executions),
			NodeID:         quiFait,
			ReservationID:  bail.ReservationID,
			Etat:           jobEnCours,
			Debut:          maintenant,
			ProgressionPct: pct,
		}
	} else {
		ouverte.Etat = vers
		if pct != nil {
			ouverte.ProgressionPct = pct
		}
		if ferme {
			ouverte.Fin = maintenant
			if evenement == evenementAcheve {
				ouverte.Resultat = resultat
			} else {
				ouverte.Erreur = erreur
			}
			carte.Fermee = true
		}
	}
	carte.ExecutionID = ouverte.ExecutionID
	carte.Tentative = ouverte.Tentative

	if e := ecrireLExecution(ouverte); e != nil {
		return carteRapportDuJob{}, e
	}

	j.Etat = vers
	j.MisAJourLe = maintenant
	if ferme {
		if evenement == evenementAcheve {
			j.Resultat = resultat
		} else {
			j.Erreur = erreur
		}
		if noms := artefactsDuRapport(artefacts); noms != nil {
			j.ArtifactIDs = noms
		}
	}
	if e := ecrireLeJob(j); e != nil {
		return carteRapportDuJob{}, e
	}

	if e := enregistrerLEvenement(JobEvent{
		SchemaVersion:  schemaVersion,
		JobID:          j.JobID,
		Type:           evenement,
		Emetteur:       emetteurAgent,
		ExecutionID:    ouverte.ExecutionID,
		ProgressionPct: pct,
		Message:        message,
	}); e != nil {
		return carteRapportDuJob{}, e
	}

	if ferme {
		incertain := evenement == evenementEchec && erreur == nil
		carte.ResultatIncertain = incertain
		ok, motif := relanceAutorisee(j, ouverte.Tentative, incertain)
		carte.Relance = ok
		carte.Motif = motif
	}
	return carte, nil
}
