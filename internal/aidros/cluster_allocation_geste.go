package aidros

import (
	"strings"
	"time"
)

const (
	bkReservations         = "cluster_reservations"
	cleReservation         = "reservation"
	politiqueReservation   = "reserver_avant_execution"
	plancherDureeResaSec   = 60
	emetteurRepasseur      = "hub-repasseur"
	cleDonneeReservationID = "reservation_id"
	cleDonneeDureeBail     = "duree_du_bail"
	cleDonneeCarte         = "carte"
	cleDonneeNoeud         = "node_id"
)

type resultatPlacement struct {
	Reservation ResourceReservation
	Decision    decisionAllocation
}

func cleDeLaReservation(reservationID string) string {
	return cleReservation + cleSeparateur + reservationID
}

func consigneLaReservation(r ResourceReservation) *ClusterErreur {
	if strings.TrimSpace(r.ReservationID) == "" {
		return &ClusterErreur{Code: "reservation_sans_identifiant", Message: "le magasin refuse une réservation sans identifiant : elle n'aurait pas de clé", Champ: "reservation_id", Remediable: false}
	}
	if e := clusterReservationValide(r); e != nil {
		return e
	}
	if r.SchemaVersion == 0 {
		r.SchemaVersion = schemaVersion
	}
	if err := putJSON(bkReservations, cleDeLaReservation(r.ReservationID), r); err != nil {
		return &ClusterErreur{Code: "reservation_non_enregistree", Message: "le magasin des réservations n'a pas accepté l'écriture", Recu: r.ReservationID, Attendu: "aucune erreur du magasin", Champ: "reservation_id", Remediable: true}
	}
	return nil
}

func reservationConservee(reservationID string) (ResourceReservation, bool) {
	var r ResourceReservation
	if strings.TrimSpace(reservationID) == "" {
		return r, false
	}
	if !getJSON(bkReservations, cleDeLaReservation(reservationID), &r) {
		return r, false
	}
	return r, true
}

func candidatsDuRegistre() []NodeHeartbeat {
	entrees := noeudsDuRegistre()
	candidats := make([]NodeHeartbeat, 0, len(entrees))
	for _, n := range entrees {
		if vieDuNoeud(n) != vieRegistreVivant {
			continue
		}
		if hb, vu := battementConserve(n.NodeID); vu {
			candidats = append(candidats, hb)
		}
	}
	return candidats
}

func dureeReservationDuJob(j ClusterJob) (int, string) {
	regime := regimeDuJob(j)
	if regime == "" {
		return borneLaDuree(j.TimeoutS), annonceDeLaDuree(borneLaDuree(j.TimeoutS), "le job ne nomme pas son régime : la durée vient de son timeout")
	}
	if duree, connu := dureeDuRegime(regime); connu {
		if j.TimeoutS > 0 {
			return borneLaDuree(j.TimeoutS), annonceDeLaDuree(borneLaDuree(j.TimeoutS), "le régime "+regime+" s'efface devant le timeout nommé par le job")
		}
		return duree, annonceDeLaDuree(duree, "le régime "+regime+" commande la durée")
	}
	return borneLaDuree(j.TimeoutS), annonceDeLaDuree(borneLaDuree(j.TimeoutS), "le régime "+regime+" n'est pas du protocole : la durée vient du timeout")
}

func placeLeJob(jobID string) (resultatPlacement, *ClusterErreur) {
	if registreEteint() {
		return resultatPlacement{}, &ClusterErreur{Code: "registre_eteint", Message: "le registre du Hub est éteint : il n'a aucune mesure à comparer, donc il ne place rien", Champ: "registre", Remediable: true}
	}

	j, vu := jobDuMagasin(jobID)
	if !vu {
		return resultatPlacement{}, &ClusterErreur{Code: "job_inconnu", Message: "le job à placer n'est pas dans le magasin", Recu: jobID, Attendu: "un job déjà accepté puis mis en file", Champ: "job_id", Remediable: true}
	}
	if j.Etat != jobEnFile {
		return resultatPlacement{}, &ClusterErreur{Code: "job_pas_en_file", Message: "on ne place que ce qui est en file ; la transition en-file → réservé est la seule autorisée", Recu: j.Etat, Attendu: jobEnFile, Champ: "etat", Remediable: true}
	}
	if e := validationDuJob(j); e != nil {
		return resultatPlacement{}, e
	}

	decision := decideAllocationDepuisLeMagasin(j, candidatsDuRegistre())
	if !allocationAcceptee(decision) {
		return resultatPlacement{}, &ClusterErreur{Code: decision.Refus, Message: decision.AvisRefus, Champ: "candidats", Remediable: true}
	}

	maintenant := heureDuJob()
	dureeBail, annonceBail := dureeReservationDuJob(j)
	expiration := time.Now().UTC().Add(time.Duration(dureeBail) * time.Second).Format(time.RFC3339)
	reservation := ResourceReservation{
		SchemaVersion:   schemaVersion,
		ReservationID:   identifiantDuJob("resa"),
		NodeID:          decision.Noeud,
		GpuID:           decision.Carte,
		JobID:           j.JobID,
		Politique:       politiqueReservation,
		VramReserveeMiB: decision.VramReservee,
		RamReserveeMiB:  decision.RamReservee,
		AccordeeLe:      maintenant,
		ExpireLe:        expiration,
	}
	if e := consigneLaReservation(reservation); e != nil {
		return resultatPlacement{}, e
	}

	if e := transitionDuJob(j.Etat, jobReserve, evenementReserve); e != nil {
		return resultatPlacement{}, e
	}
	j.Etat = jobReserve
	if e := ecrireLeJob(j); e != nil {
		return resultatPlacement{}, e
	}
	if e := enregistrerLEvenement(JobEvent{
		SchemaVersion: schemaVersion,
		JobID:         j.JobID,
		Type:          evenementReserve,
		Emetteur:      emetteurRepasseur,
		Message:       decision.Motif,
		Donnees: map[string]any{
			cleDonneeReservationID: reservation.ReservationID,
			cleDonneeNoeud:         reservation.NodeID,
			cleDonneeCarte:         reservation.GpuID,
			cleDonneeDureeBail:     annonceBail,
		},
	}); e != nil {
		return resultatPlacement{}, e
	}

	return resultatPlacement{Reservation: reservation, Decision: decision}, nil
}
