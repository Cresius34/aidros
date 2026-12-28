package aidros

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	bkJobs       = "cluster_jobs"
	bkExecutions = "cluster_executions"
	bkEvenements = "cluster_evenements"
	bkEmpreintes = "cluster_empreintes"
)

const (
	cleJob        = "job"
	cleExecution  = "execution"
	cleEvenement  = "evenement"
	cleEmpreinte  = "empreinte"
	cleSeparateur = ":"

	cleOperation = "operation"
	cleNature    = "nature"
	cleEssais    = "essais"
)

const (
	codeJobSansOperation     = "job_sans_operation"
	codeJobEtatInconnu       = "job_etat_inconnu"
	codeJobTransitionRef     = "transition_interdite"
	codeJobEvenementInco     = "evenement_inconnu"
	codeJobIllisible         = "job_illisible"
	codeJobSansIdentifiant   = "job_sans_identifiant"
	codeJobEmpreinteRien     = "empreinte_sans_objet"
	codeJobReglageRefuse     = "job_reglage_refuse"
	codeJobNatureInconnue    = "job_nature_de_relance_inconnue"
	codeJobExigenceInconnue  = "job_exigence_inconnue"
	defautTimeoutDuJob       = 600
	defautEssaisIdempotente  = 3
	defautEssaisEffets       = 1
	defautEssaisCouteuse     = 0
	formeDeLHeureCompacte    = "20060102T150405Z"
	nOctetsHasardPourUnIdent = 6
)

const (
	evenementAccepte = "job.accepted"
	evenementEnFile  = "job.queued"
	evenementReserve = "job.reserved"
	evenementDemarre = "job.started"
	evenementProgres = "job.progress"
	evenementAcheve  = "job.completed"
	evenementEchec   = "job.failed"
	evenementAnnule  = "job.cancelled"
	evenementPerdu   = "job.lost"
)

var typesDEvenementsJob = []string{
	evenementAccepte,
	evenementEnFile,
	evenementReserve,
	evenementDemarre,
	evenementProgres,
	evenementAcheve,
	evenementEchec,
	evenementAnnule,
	evenementPerdu,
}

var etatSelonEvenement = map[string]string{
	evenementAccepte: jobAccepte,
	evenementEnFile:  jobEnFile,
	evenementReserve: jobReserve,
	evenementDemarre: jobEnCours,
	evenementAcheve:  jobReussi,
	evenementEchec:   jobEchoue,
	evenementAnnule:  jobAnnule,
	evenementPerdu:   jobPerdu,
}

const (
	natureIdempotente = "idempotente"
	natureEffets      = "effets"
	natureCouteuse    = "couteuse"
	natureInconnue    = "inconnue"
)

func listeDesEvenementsJob() string {
	return strings.Join(typesDEvenementsJob, " | ")
}

func evenementJobConnu(typeEvenement string) bool {
	for _, connu := range typesDEvenementsJob {
		if typeEvenement == connu {
			return true
		}
	}
	return false
}

func operationDuJob(j ClusterJob) string {
	if j.Target == nil {
		return ""
	}
	return strings.TrimSpace(j.Target[cleOperation])
}

func listeDesEtatsDuJob() string {
	return strings.Join(etatsAutorisesDuJob, " | ")
}

func etatDuJobConnu(etat string) bool {
	for _, autorise := range etatsAutorisesDuJob {
		if etat == autorise {
			return true
		}
	}
	return false
}

func natureDeRelanceConnue(nature string) bool {
	return nature == natureIdempotente || nature == natureEffets || nature == natureCouteuse
}

func natureDeRelanceDuJob(j ClusterJob) string {
	if j.Retry == nil {
		return natureInconnue
	}
	if brute := strings.TrimSpace(j.Retry[cleNature]); brute != "" {
		return brute
	}
	return natureInconnue
}

func plafondEssaisDuJob(j ClusterJob) int {
	if brut := strings.TrimSpace(j.Retry[cleEssais]); brut != "" {
		if n, err := strconv.Atoi(brut); err == nil && n >= 0 {
			return n
		}
	}
	switch natureDeRelanceDuJob(j) {
	case natureIdempotente:
		return defautEssaisIdempotente
	case natureEffets:
		return defautEssaisEffets
	case natureCouteuse:
		return defautEssaisCouteuse
	}
	return defautEssaisEffets
}

func relanceAutorisee(j ClusterJob, tentative int, resultatIncertain bool) (bool, string) {
	nature := natureDeRelanceDuJob(j)
	if resultatIncertain && nature != natureIdempotente {
		return false, "le résultat de la tentative " + strconv.Itoa(tentative) +
			" est incertain et le travail est de nature " + nature +
			" : le relancer serait rejouer un effet peut-être déjà produit"
	}
	if tentative > plafondEssaisDuJob(j) {
		return false, "la tentative " + strconv.Itoa(tentative) +
			" dépasse le plafond de " + strconv.Itoa(plafondEssaisDuJob(j)) +
			" essais pour un travail de nature " + nature
	}
	return true, ""
}

func validationDuJob(j ClusterJob) *ClusterErreur {
	if operationDuJob(j) == "" {
		return &ClusterErreur{Code: codeJobSansOperation, Message: "un job sans opération ne dit rien de ce qu'on demande", Recu: "(vide)", Attendu: "une opération dans target." + cleOperation, Champ: cleOperation, Remediable: true}
	}
	if j.TimeoutS < 0 {
		return &ClusterErreur{Code: codeJobReglageRefuse, Message: "un délai négatif n'attend rien", Recu: strconv.Itoa(j.TimeoutS), Attendu: "zéro ou un nombre de secondes", Champ: "timeout_s", Remediable: true}
	}
	if j.Priorite < 0 {
		return &ClusterErreur{Code: codeJobReglageRefuse, Message: "une priorité négative ne se range nulle part", Recu: strconv.Itoa(j.Priorite), Attendu: "zéro ou un rang", Champ: "priorite", Remediable: true}
	}
	if regime := regimeDuJob(j); regime != "" && !regimeConnu(regime) {
		return &ClusterErreur{Code: codeRegimeInconnu, Message: "ce régime de travail n'est pas du protocole Aidros : le Hub ne saurait pas quelle durée de bail en tirer", Recu: regime, Attendu: listeDesRegimes(), Champ: "target." + cleRegime, Remediable: true}
	}
	if j.Etat != "" && !etatDuJobConnu(j.Etat) {
		return &ClusterErreur{Code: codeJobEtatInconnu, Message: "cet état n'est pas du protocole Aidros", Recu: j.Etat, Attendu: listeDesEtatsDuJob(), Champ: "etat", Remediable: true}
	}
	if cle, quantite, inconnue := cleExigenceInconnueDuJob(j); inconnue {
		return &ClusterErreur{Code: codeJobExigenceInconnue, Message: "cette exigence ne dit rien au placeur : il ne sait pas quoi en retenir", Recu: cle + "=" + strconv.Itoa(quantite), Attendu: listeDesClesExigence(), Champ: "requirements." + cle, Remediable: true}
	}
	cles := make([]string, 0, len(j.Requirements))
	for cle := range j.Requirements {
		cles = append(cles, cle)
	}
	sort.Strings(cles)
	for _, cle := range cles {
		if quantite := j.Requirements[cle]; quantite < 0 {
			return &ClusterErreur{Code: codeJobReglageRefuse, Message: "une exigence négative ne retient aucune ressource", Recu: strconv.Itoa(quantite), Attendu: "zéro ou un nombre de Mio", Champ: "requirements." + cle, Remediable: true}
		}
	}
	if j.Retry != nil {
		if nature := strings.TrimSpace(j.Retry[cleNature]); nature != "" && !natureDeRelanceConnue(nature) {
			return &ClusterErreur{Code: codeJobNatureInconnue, Message: "cette nature de travail ne dit pas si la relancer est sûre", Recu: nature, Attendu: natureIdempotente + " | " + natureEffets + " | " + natureCouteuse, Champ: "retry." + cleNature, Remediable: true}
		}
		if brut := strings.TrimSpace(j.Retry[cleEssais]); brut != "" {
			if n, err := strconv.Atoi(brut); err != nil || n < 0 {
				return &ClusterErreur{Code: codeJobReglageRefuse, Message: "ce plafond d'essais n'est pas un nombre d'essais", Recu: brut, Attendu: "zéro ou un nombre d'essais", Champ: "retry." + cleEssais, Remediable: true}
			}
		}
	}
	return nil
}

func transitionDuJob(de, vers, evenement string) *ClusterErreur {
	if !etatDuJobConnu(de) {
		return &ClusterErreur{Code: codeJobEtatInconnu, Message: "l'état de départ n'est pas du protocole Aidros", Recu: de, Attendu: listeDesEtatsDuJob(), Champ: "etat", Remediable: true}
	}
	if !etatDuJobConnu(vers) {
		return &ClusterErreur{Code: codeJobEtatInconnu, Message: "l'état d'arrivée n'est pas du protocole Aidros", Recu: vers, Attendu: listeDesEtatsDuJob(), Champ: "etat", Remediable: true}
	}
	if clusterTransitionInterdite(de, vers) {
		return &ClusterErreur{Code: codeJobTransitionRef, Message: "le contrat de la mission 03 interdit ce passage", Recu: de + " -> " + vers, Attendu: "une transition que le contrat autorise", Champ: "etat", Remediable: true}
	}
	if evenement != "" && !evenementJobConnu(evenement) {
		return &ClusterErreur{Code: codeJobEvenementInco, Message: "cet événement n'est pas du protocole Aidros : il ne peut rien annoncer", Recu: evenement, Attendu: listeDesEvenementsJob(), Champ: "type", Remediable: true}
	}
	if etatVoulu, nomme := etatSelonEvenement[evenement]; nomme && etatVoulu != vers {
		return &ClusterErreur{Code: codeJobEvenementInco, Message: "l'événement annoncé ne mène pas à cet état : l'historique et l'état se contrediraient", Recu: evenement + " -> " + vers, Attendu: evenement + " -> " + etatVoulu, Champ: "type", Remediable: true}
	}
	return nil
}

func heureDuJob() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func identifiantDuJob(prefixe string) string {
	hasard := empreinteHasardee(nOctetsHasardPourUnIdent)
	if hasard == "" {
		return ""
	}
	return prefixe + "-" + time.Now().UTC().Format(formeDeLHeureCompacte) + "-" + hasard
}

func jobNeuf(operation, demande, idempotence string) ClusterJob {
	maintenant := heureDuJob()
	return ClusterJob{
		SchemaVersion:  schemaVersion,
		RequestID:      demande,
		IdempotencyKey: idempotence,
		Etat:           jobAccepte,
		TimeoutS:       defautTimeoutDuJob,
		Target:         map[string]string{cleOperation: strings.TrimSpace(operation)},
		Retry:          map[string]string{cleNature: natureEffets},
		CreeLe:         maintenant,
		MisAJourLe:     maintenant,
	}
}

func cleDuJob(jobID string) string {
	return cleJob + cleSeparateur + jobID
}

func cleDeLEvenement(eventID string) string {
	return cleEvenement + cleSeparateur + eventID
}

func cleDeLExecution(executionID string) string {
	return cleExecution + cleSeparateur + executionID
}

func cleDeLEmpreinte(empreinte string) string {
	return cleEmpreinte + cleSeparateur + empreinte
}

func jobDuMagasin(jobID string) (ClusterJob, bool) {
	var j ClusterJob
	if strings.TrimSpace(jobID) == "" {
		return j, false
	}
	if !getJSON(bkJobs, cleDuJob(jobID), &j) {
		return j, false
	}
	return j, true
}

func ecrireLeJob(j ClusterJob) *ClusterErreur {
	if strings.TrimSpace(j.JobID) == "" {
		return &ClusterErreur{Code: codeJobSansIdentifiant, Message: "le magasin refuse un job sans identifiant : il n'aurait pas de clé", Champ: "job_id", Remediable: false}
	}
	if j.SchemaVersion == 0 {
		j.SchemaVersion = schemaVersion
	}
	j.MisAJourLe = heureDuJob()
	if err := putJSON(bkJobs, cleDuJob(j.JobID), j); err != nil {
		return &ClusterErreur{Code: codeJobIllisible, Message: "le magasin des jobs n'a pas accepté l'écriture", Recu: j.JobID, Attendu: "aucune erreur du magasin", Champ: "job_id", Remediable: true}
	}
	return nil
}

func enregistrerLEvenement(ev JobEvent) *ClusterErreur {
	if !evenementJobConnu(ev.Type) {
		return &ClusterErreur{Code: codeJobEvenementInco, Message: "cet événement n'est pas du protocole Aidros", Recu: ev.Type, Attendu: listeDesEvenementsJob(), Champ: "type", Remediable: true}
	}
	if strings.TrimSpace(ev.JobID) == "" {
		return &ClusterErreur{Code: codeJobSansIdentifiant, Message: "un événement sans job ne raconte rien", Champ: "job_id", Remediable: false}
	}
	if ev.SchemaVersion == 0 {
		ev.SchemaVersion = schemaVersion
	}
	if ev.Date == "" {
		ev.Date = heureDuJob()
	}
	if ev.EventID == "" {
		ev.EventID = identifiantDuJob("ev")
	}
	if ev.EventID == "" {
		return &ClusterErreur{Code: codeJobSansIdentifiant, Message: "le magasin refuse un événement sans identifiant : il n'aurait pas de clé", Champ: "event_id", Remediable: false}
	}
	if err := putJSON(bkEvenements, cleDeLEvenement(ev.EventID), ev); err != nil {
		return &ClusterErreur{Code: codeJobIllisible, Message: "l'historique n'a pas accepté l'événement", Recu: ev.Type, Attendu: "aucune erreur du magasin", Champ: "event_id", Remediable: true}
	}
	return nil
}

func ecrireLExecution(ex JobExecution) *ClusterErreur {
	if strings.TrimSpace(ex.ExecutionID) == "" {
		return &ClusterErreur{Code: codeJobSansIdentifiant, Message: "le magasin refuse une exécution sans identifiant", Champ: "execution_id", Remediable: false}
	}
	if ex.SchemaVersion == 0 {
		ex.SchemaVersion = schemaVersion
	}
	if err := putJSON(bkExecutions, cleDeLExecution(ex.ExecutionID), ex); err != nil {
		return &ClusterErreur{Code: codeJobIllisible, Message: "le magasin des exécutions n'a pas accepté l'écriture", Recu: ex.ExecutionID, Attendu: "aucune erreur du magasin", Champ: "execution_id", Remediable: true}
	}
	return nil
}

func rangDeLEvenement(typeEvenement string) int {
	for i, connu := range typesDEvenementsJob {
		if connu == typeEvenement {
			return i
		}
	}
	return len(typesDEvenementsJob)
}

func trierLesEvenements(evenements []JobEvent) {
	sort.SliceStable(evenements, func(i, j int) bool {
		if evenements[i].Date != evenements[j].Date {
			return evenements[i].Date < evenements[j].Date
		}
		ri := rangDeLEvenement(evenements[i].Type)
		rj := rangDeLEvenement(evenements[j].Type)
		if ri != rj {
			return ri < rj
		}
		return evenements[i].EventID < evenements[j].EventID
	})
}

func trierLesExecutions(executions []JobExecution) {
	sort.Slice(executions, func(i, j int) bool {
		if executions[i].Debut != executions[j].Debut {
			return executions[i].Debut < executions[j].Debut
		}
		return executions[i].ExecutionID < executions[j].ExecutionID
	})
}

func evenementsDuJob(jobID string) []JobEvent {
	evenements := make([]JobEvent, 0)
	if strings.TrimSpace(jobID) == "" {
		return evenements
	}
	for _, cle := range allKeys(bkEvenements) {
		if !strings.HasPrefix(cle, cleDeLEvenement("")) {
			continue
		}
		var ev JobEvent
		if !getJSON(bkEvenements, cle, &ev) || ev.JobID != jobID {
			continue
		}
		evenements = append(evenements, ev)
	}
	trierLesEvenements(evenements)
	return evenements
}

func executionsDuJob(jobID string) []JobExecution {
	executions := make([]JobExecution, 0)
	if strings.TrimSpace(jobID) == "" {
		return executions
	}
	for _, cle := range allKeys(bkExecutions) {
		if !strings.HasPrefix(cle, cleDeLExecution("")) {
			continue
		}
		var ex JobExecution
		if !getJSON(bkExecutions, cle, &ex) || ex.JobID != jobID {
			continue
		}
		executions = append(executions, ex)
	}
	trierLesExecutions(executions)
	return executions
}

func empreinteDeLaDemande(operation, idempotence, demande string) string {
	if strings.TrimSpace(idempotence) == "" && strings.TrimSpace(demande) == "" {
		return ""
	}
	brut, err := json.Marshal([3]string{strings.TrimSpace(operation), strings.TrimSpace(idempotence), strings.TrimSpace(demande)})
	if err != nil {
		return ""
	}
	return memoryDigest(string(brut))
}

func jobParEmpreinte(empreinte string) (ClusterJob, bool) {
	if empreinte == "" {
		return ClusterJob{}, false
	}
	var jobID string
	if !getJSON(bkEmpreintes, cleDeLEmpreinte(empreinte), &jobID) {
		return ClusterJob{}, false
	}
	return jobDuMagasin(jobID)
}

func attacherEmpreinte(empreinte, jobID string) *ClusterErreur {
	if empreinte == "" {
		return &ClusterErreur{Code: codeJobEmpreinteRien, Message: "rien à attacher : la demande ne porte ni clé d'idempotence ni identifiant de requête", Champ: "idempotency_key", Remediable: true}
	}
	if err := putJSON(bkEmpreintes, cleDeLEmpreinte(empreinte), jobID); err != nil {
		return &ClusterErreur{Code: codeJobIllisible, Message: "l'empreinte de la demande n'a pas été retenue", Recu: jobID, Attendu: "aucune erreur du magasin", Champ: "idempotency_key", Remediable: true}
	}
	return nil
}
