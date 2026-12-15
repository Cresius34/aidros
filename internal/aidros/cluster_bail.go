package aidros

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	cleRenouveler                 = "renouveler"
	cleLiberer                    = "liberer"
	cleReconcilier                = "reconcilier"
	cleDuree                      = "duree"
	cleForcer                     = "forcer"
	plafondDureeRenouvellementSec = 86400
	emetteurReconciliateur        = "hub-reconciliateur"
	cleDonneeMotif                = "motif"
)

type etatBail struct {
	Reservation   ResourceReservation
	JobExiste     bool
	EtatJob       string
	VieNoeud      string
	EcheanceRelue bool
	Expire        bool
}

type bilanBaux struct {
	Total     int
	Purges    []map[string]any
	Expiries  []map[string]any
	Perdus    []map[string]any
	EnService []map[string]any
	Inconnus  []map[string]any
}

func estUnJobTermine(etatJob string) bool {
	switch etatJob {
	case jobReussi, jobEchoue, jobAnnule, jobPerdu:
		return true
	}
	return false
}

func moteurEnService(etatJob string) bool {
	switch etatJob {
	case jobEnCours, jobFinalise:
		return true
	}
	return false
}

func etatDuBail(r ResourceReservation) etatBail {
	e := etatBail{Reservation: r}
	if j, vu := jobDuMagasin(r.JobID); vu {
		e.JobExiste = true
		e.EtatJob = j.Etat
	}
	if n, vu := relitNoeudDuRegistre(r.NodeID); vu {
		e.VieNoeud = vieDuNoeud(n)
	} else {
		e.VieNoeud = vieRegistreJamaisVu
	}
	echeance, err := time.Parse(time.RFC3339, r.ExpireLe)
	e.EcheanceRelue = err == nil
	e.Expire = err == nil && !echeance.After(time.Now().UTC())
	return e
}

func listeDesBaux() []ResourceReservation {
	cles := allKeys(bkReservations)
	baux := make([]ResourceReservation, 0, len(cles))
	for _, cle := range cles {
		if !strings.HasPrefix(cle, cleReservation+cleSeparateur) {
			continue
		}
		var r ResourceReservation
		if !getJSON(bkReservations, cle, &r) || r.ReservationID == "" {
			continue
		}
		baux = append(baux, r)
	}
	sort.Slice(baux, func(i, j int) bool { return baux[i].ReservationID < baux[j].ReservationID })
	return baux
}

func effaceLaReservation(reservationID string) *ClusterErreur {
	if strings.TrimSpace(reservationID) == "" {
		return &ClusterErreur{Code: "reservation_sans_identifiant", Message: "on ne peut effacer une réservation que si elle est nommée", Champ: "reservation_id", Remediable: false}
	}
	if err := putBytes(bkReservations, cleDeLaReservation(reservationID), nil); err != nil {
		return &ClusterErreur{Code: "reservation_non_effacee", Message: "le magasin des réservations n'a pas accepté l'effacement", Recu: reservationID, Attendu: "aucune erreur du magasin", Champ: "reservation_id", Remediable: true}
	}
	return nil
}

func renouvelleLaReservation(reservationID string, secondes int) (ResourceReservation, *ClusterErreur) {
	r, vu := reservationConservee(reservationID)
	if !vu {
		return r, &ClusterErreur{Code: "bail_inconnu", Message: "ce bail n'est pas dans le magasin : on ne renouvelle pas une réservation qu'on n'a jamais accordée", Recu: reservationID, Attendu: "une réservation en cours", Champ: "reservation_id", Remediable: true}
	}
	etat := etatDuBail(r)
	if !etat.EcheanceRelue {
		return r, &ClusterErreur{Code: "bail_sans_echeance_lisible", Message: "l'échéance de ce bail ne se relit pas : le renouvellement attendrait dans le vide", Recu: r.ExpireLe, Attendu: "une échéance ISO 8601", Champ: "expire_le", Remediable: true}
	}
	if etat.Expire {
		return r, &ClusterErreur{Code: "bail_expire", Message: "un bail expiré ne se ranime pas : le job retourne en file et sera replacé, la réservation d'avant ne revient pas", Recu: r.ExpireLe, Attendu: "un bail encore vivant", Champ: "expire_le", Remediable: false}
	}
	if !etat.JobExiste {
		return r, &ClusterErreur{Code: "job_inconnu", Message: "le job de ce bail n'est plus dans le magasin : le balayage le purgera, pas le renouvellement", Recu: r.JobID, Attendu: "un job vivant", Champ: "job_id", Remediable: true}
	}
	if estUnJobTermine(etat.EtatJob) {
		return r, &ClusterErreur{Code: "bail_sur_job_termine", Message: "le job est déjà terminé : renouveler sa réservation retiendrait une carte pour rien", Recu: etat.EtatJob, Attendu: "un job qui court encore", Champ: "etat", Remediable: false}
	}
	if secondes <= 0 {
		secondes = plancherDureeResaSec
	}
	if secondes > plafondDureeRenouvellementSec {
		return r, &ClusterErreur{Code: "duree_renouvellement_trop_longue", Message: "au-delà d'un jour, ce n'est plus un renouvellement : c'est une nouvelle réservation", Recu: strconv.Itoa(secondes), Attendu: "<= " + strconv.Itoa(plafondDureeRenouvellementSec), Champ: cleDuree, Remediable: true}
	}
	r.RenouveleeLe = heureDuJob()
	r.ExpireLe = time.Now().UTC().Add(time.Duration(secondes) * time.Second).Format(time.RFC3339)
	if e := consigneLaReservation(r); e != nil {
		return r, e
	}
	return r, nil
}

func libereLaReservation(reservationID string, force bool, motif string) *ClusterErreur {
	r, vu := reservationConservee(reservationID)
	if !vu {
		return &ClusterErreur{Code: "bail_inconnu", Message: "rien à libérer : cette réservation n'est pas dans le magasin", Recu: reservationID, Attendu: "une réservation en cours", Champ: "reservation_id", Remediable: true}
	}
	etat := etatDuBail(r)
	if moteurEnService(etat.EtatJob) && !force {
		return &ClusterErreur{Code: "moteur_en_service", Message: "le cahier défend de libérer tout seul un moteur encore utilisé : la libération contrôlée se demande avec forcer", Recu: etat.EtatJob, Attendu: cleForcer + "=1", Champ: cleForcer, Remediable: true}
	}
	if e := effaceLaReservation(reservationID); e != nil {
		return e
	}
	if etat.JobExiste && etat.EtatJob == jobReserve {
		if e := transitionDuJob(jobReserve, jobEnFile, evenementEnFile); e != nil {
			return e
		}
		j, _ := jobDuMagasin(r.JobID)
		j.Etat = jobEnFile
		if e := ecrireLeJob(j); e != nil {
			return e
		}
		if e := enregistrerLEvenement(JobEvent{
			SchemaVersion: schemaVersion,
			JobID:         r.JobID,
			Type:          evenementEnFile,
			Emetteur:      emetteurReconciliateur,
			Message:       motif,
			Donnees:       map[string]any{cleDonneeReservationID: reservationID, cleDonneeMotif: motif},
		}); e != nil {
			return e
		}
	}
	return nil
}

func ligneDeBilan(r ResourceReservation, raison string) map[string]any {
	return map[string]any{
		cleDonneeReservationID: r.ReservationID,
		"job_id":               r.JobID,
		"node_id":              r.NodeID,
		"raison":               raison,
	}
}

func reconcilieLesBaux() bilanBaux {
	bilan := bilanBaux{
		Purges:    []map[string]any{},
		Expiries:  []map[string]any{},
		Perdus:    []map[string]any{},
		EnService: []map[string]any{},
		Inconnus:  []map[string]any{},
	}
	for _, r := range listeDesBaux() {
		bilan.Total++
		etat := etatDuBail(r)
		switch {
		case !etat.EcheanceRelue:
			bilan.Inconnus = append(bilan.Inconnus, ligneDeBilan(r, "l'échéance ne se relit pas : le balayage ne touche pas, il signale"))
		case !etat.JobExiste:
			if e := effaceLaReservation(r.ReservationID); e == nil {
				bilan.Purges = append(bilan.Purges, ligneDeBilan(r, "le job n'est plus dans le magasin"))
			}
		case estUnJobTermine(etat.EtatJob):
			if e := effaceLaReservation(r.ReservationID); e == nil {
				bilan.Purges = append(bilan.Purges, ligneDeBilan(r, "le job est "+etat.EtatJob))
			}
		case etat.VieNoeud == vieRegistreSansVie || etat.VieNoeud == vieRegistreRevoque:
			if e := transitionDuJob(etat.EtatJob, jobPerdu, evenementPerdu); e == nil {
				j, _ := jobDuMagasin(r.JobID)
				j.Etat = jobPerdu
				if ecrireLeJob(j) == nil && effaceLaReservation(r.ReservationID) == nil {
					_ = enregistrerLEvenement(JobEvent{
						SchemaVersion: schemaVersion,
						JobID:         r.JobID,
						Type:          evenementPerdu,
						Emetteur:      emetteurReconciliateur,
						Message:       "le nœud " + r.NodeID + " est " + etat.VieNoeud + " : sa réservation meurt avec lui",
						Donnees:       map[string]any{cleDonneeReservationID: r.ReservationID, cleDonneeNoeud: r.NodeID},
					})
					bilan.Perdus = append(bilan.Perdus, ligneDeBilan(r, "agent perdu, le nœud est "+etat.VieNoeud))
				}
			}
		case etat.Expire && etat.EtatJob == jobReserve:
			if e := transitionDuJob(jobReserve, jobEnFile, evenementEnFile); e == nil {
				j, _ := jobDuMagasin(r.JobID)
				j.Etat = jobEnFile
				if ecrireLeJob(j) == nil && effaceLaReservation(r.ReservationID) == nil {
					_ = enregistrerLEvenement(JobEvent{
						SchemaVersion: schemaVersion,
						JobID:         r.JobID,
						Type:          evenementEnFile,
						Emetteur:      emetteurReconciliateur,
						Message:       "le bail a expiré avant le démarrage : le job retourne en file, rien ne tournait",
						Donnees:       map[string]any{cleDonneeReservationID: r.ReservationID},
					})
					bilan.Expiries = append(bilan.Expiries, ligneDeBilan(r, "bail expiré avant l'exécution : retour en file"))
				}
			}
		case etat.Expire && moteurEnService(etat.EtatJob):
			bilan.EnService = append(bilan.EnService, ligneDeBilan(r, "le bail a expiré mais le job court encore : le cahier défend de libérer tout seul"))
		}
	}
	return bilan
}

func carteDesBaux(bilan bilanBaux) map[string]any {
	return clusterSansSecrets(map[string]any{
		"baux_total":       bilan.Total,
		"purges":           bilan.Purges,
		"expiries":         bilan.Expiries,
		"perdus":           bilan.Perdus,
		"en_service":       bilan.EnService,
		"inconnus":         bilan.Inconnus,
		"emetteur":         emetteurReconciliateur,
		"horodatage":       heureDuJob(),
		"nombre_purges":    len(bilan.Purges),
		cleVeilleRepasseur: carteVeilleDuRepasseur(),
	})
}
