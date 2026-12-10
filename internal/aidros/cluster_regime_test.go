package aidros

import (
	"strings"
	"testing"
	"time"
)

// jobAvecRegime : un job en mémoire, hors magasin, pour lire la durée qu'un
// régime commande sans passer par le geste.
func jobAvecRegime(regime string, timeout int) ClusterJob {
	j := jobNeuf("tester", "demande-pure", "idem-pure")
	j.JobID = identifiantDuJob("job")
	j.TimeoutS = timeout
	if regime != "" {
		j.Target[cleRegime] = regime
	}
	return j
}

// jobEnFileSousRegime : un job en file qui NOMME son régime — la seule manière
// pour lui de commander la durée du bail sans nommer de timeout.
func jobEnFileSousRegime(t *testing.T, regime string, timeout int) string {
	t.Helper()
	j := jobNeuf("tester", "demande-regime", "idem-regime")
	j.JobID = identifiantDuJob("job")
	j.TimeoutS = timeout
	j.Target[cleRegime] = regime
	j.Requirements = map[string]int{cleExigenceVramMib: 4096}
	j.Etat = jobEnFile
	if e := ecrireLeJob(j); e != nil {
		t.Fatalf("écrire le job en file : %s", e.Code)
	}
	return j.JobID
}

// TestLesQuatreRegimesDuCahierSontNommes : le cahier écrit quatre régimes. Un
// cinquième qui glisserait, ou l'un des quatre oublié, rougit ici.
func TestLesQuatreRegimesDuCahierSontNommes(t *testing.T) {
	attendus := []string{regimeInteractif, regimeNominal, regimeFond, regimeLot}
	liste := regimesAutorises()
	if len(liste) != 4 {
		t.Fatalf("%d régimes dans le code, le cahier en écrit 4 : %v", len(liste), liste)
	}
	for _, attendu := range attendus {
		if !regimeConnu(attendu) {
			t.Errorf("le régime %q du cahier n'est pas reconnu", attendu)
		}
	}
	if regimeConnu("temps reel") || regimeConnu("NORMAL") {
		t.Error("un régime non écrit par le cahier est reconnu")
	}
	if listeDesRegimes() == "" {
		t.Error("la liste des régimes rend vide : un refus ne nommerait aucune porte d'entrée")
	}
}

// TestLeRegimeCommandeLaDureeDuBail : un job qui ne nomme PAS de timeout — la
// durée vient du régime. Les quatre rendent des durées distinctes.
func TestLeRegimeCommandeLaDureeDuBail(t *testing.T) {
	attendues := map[string]int{
		regimeInteractif: dureeBailInteractifSec,
		regimeNominal:    plancherDureeResaSec,
		regimeFond:       dureeBailFondSec,
		regimeLot:        dureeBailLotSec,
	}
	vues := map[int]bool{}
	for regime, attendue := range attendues {
		duree, annonce := dureeReservationDuJob(jobAvecRegime(regime, 0))
		if duree != attendue {
			t.Errorf("régime %q : bail de %d s, attendu %d s", regime, duree, attendue)
		}
		if !strings.Contains(annonce, regime) {
			t.Errorf("régime %q : l'annonce ne nomme pas le régime qui commande : %q", regime, annonce)
		}
		if !strings.Contains(annonce, "commande") {
			t.Errorf("régime %q : l'annonce ne dit pas d'où vient la durée : %q", regime, annonce)
		}
		vues[duree] = true
	}
	if len(vues) != 4 {
		t.Errorf("%d durées distinctes sur quatre régimes, attendu 4 : un régime ne commande rien", len(vues))
	}
}

// TestLeTimeoutDuJobGagneSurLeRegime : le régime ne remplace pas ce que l'auteur
// du job a nommé. Un interactif avec un timeout de 900 s dure 900 s.
func TestLeTimeoutDuJobGagneSurLeRegime(t *testing.T) {
	duree, annonce := dureeReservationDuJob(jobAvecRegime(regimeInteractif, 900))
	if duree != 900 {
		t.Errorf("bail de %d s, attendu 900 s : le régime a écrasé le timeout nommé", duree)
	}
	if !strings.Contains(annonce, "s'efface") {
		t.Errorf("l'annonce ne dit pas que le régime s'efface devant le timeout : %q", annonce)
	}
}

// TestLeJobSansRegimeGardeLeComportementDavant : le cahier ajoute des régimes, il
// ne change pas ce qui se passait hier. Aucun régime nommé = le timeout borné.
func TestLeJobSansRegimeGardeLeComportementDavant(t *testing.T) {
	if duree, _ := dureeReservationDuJob(jobAvecRegime("", 600)); duree != 600 {
		t.Errorf("job sans régime, timeout 600 : bail de %d s, attendu 600 s", duree)
	}
	if duree, _ := dureeReservationDuJob(jobAvecRegime("", 0)); duree != plancherDureeResaSec {
		t.Errorf("job sans régime ni timeout : bail de %d s, attendu le plancher %d s", duree, plancherDureeResaSec)
	}
	if duree, _ := dureeReservationDuJob(jobAvecRegime("", 999999)); duree != plafondDureeBailSec {
		t.Errorf("job sans régime, timeout démesuré : bail de %d s, attendu le plafond %d s", duree, plafondDureeBailSec)
	}
}

// TestUnRegimeInconnuNeRanimeRienEnSecret : un régime hors protocole retombe sur
// le timeout, et l'annonce le DIT — le Hub ne fait pas semblant d'avoir compris.
func TestUnRegimeInconnuNeRanimeRienEnSecret(t *testing.T) {
	duree, annonce := dureeReservationDuJob(jobAvecRegime("turbo", 600))
	if duree != 600 {
		t.Errorf("régime inconnu : bail de %d s, attendu 600 s (le timeout)", duree)
	}
	if !strings.Contains(annonce, "turbo") || !strings.Contains(annonce, "pas du protocole") {
		t.Errorf("l'annonce cache le régime inconnu : %q", annonce)
	}
}

// TestLaDureeDuBailNaPasDeTrou : zéro et un négatif ne donnent pas une
// réservation morte à l'instant ; un jour est le plafond, pas au-delà.
func TestLaDureeDuBailNaPasDeTrou(t *testing.T) {
	if got := borneLaDuree(0); got != plancherDureeResaSec {
		t.Errorf("borneLaDuree(0) = %d, attendu le plancher %d", got, plancherDureeResaSec)
	}
	if got := borneLaDuree(-500); got != plancherDureeResaSec {
		t.Errorf("borneLaDuree(-500) = %d, attendu le plancher %d", got, plancherDureeResaSec)
	}
	if got := borneLaDuree(100000); got != plafondDureeBailSec {
		t.Errorf("borneLaDuree(100000) = %d, attendu le plafond %d", got, plafondDureeBailSec)
	}
	if got := borneLaDuree(4096); got != 4096 {
		t.Errorf("borneLaDuree(4096) = %d, attendu 4096 : la borne a mangé une valeur dans la plage", got)
	}
}

// TestLeGestePlaceSousLeRegime : preuve en réel, sur la voie vivante. Un job
// batch, aucun timeout → la réservation posée dure la durée du régime, et
// l'événement job.reserved le dit.
func TestLeGestePlaceSousLeRegime(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileSousRegime(t, regimeLot, 0)

	res, e := placeLeJob(jobID)
	if e != nil {
		t.Fatalf("placer un job batch : %s — %s", e.Code, e.Message)
	}
	accorde, err1 := time.Parse(time.RFC3339, res.Reservation.AccordeeLe)
	expire, err2 := time.Parse(time.RFC3339, res.Reservation.ExpireLe)
	if err1 != nil || err2 != nil {
		t.Fatalf("les horodatages de la réservation ne se relisent pas : %v / %v", err1, err2)
	}
	if duree := expire.Sub(accorde).Seconds(); duree < dureeBailLotSec-2 || duree > dureeBailLotSec+2 {
		t.Errorf("réservation de %.0f s pour un job batch, attendu ~%d s", duree, dureeBailLotSec)
	}

	trouve := false
	for _, ev := range evenementsDuJob(jobID) {
		if ev.Type != evenementReserve {
			continue
		}
		annonce, _ := ev.Donnees[cleDonneeDureeBail].(string)
		if !strings.Contains(annonce, regimeLot) {
			t.Errorf("l'événement réservé ne nomme pas le régime qui a commandé : %q", annonce)
		}
		trouve = true
	}
	if !trouve {
		t.Error("aucun événement job.reserved : le geste n'a rien annoncé à l'historique")
	}
}

// TestLaPorteDentreeRefuseUnRegimeHorsProtocole : le régime se nomme à l'entrée
// du magasin, comme l'état et la nature de relance.
func TestLaPorteDentreeRefuseUnRegimeHorsProtocole(t *testing.T) {
	j := jobDeTest("job-regime-bidon", "agent.relever_ressources")
	j.Target[cleRegime] = "turbo"
	e := validationDuJob(j)
	if e == nil || e.Code != codeRegimeInconnu {
		t.Fatalf("régime hors protocole accepté : %+v, attendu %s", e, codeRegimeInconnu)
	}
	if !strings.Contains(e.Attendu, regimeLot) {
		t.Errorf("le refus ne nomme pas la liste des régimes : %q", e.Attendu)
	}
	if e.Champ != "target."+cleRegime {
		t.Errorf("le refus nomme le champ %q, attendu target.%s", e.Champ, cleRegime)
	}

	for _, regime := range regimesAutorises() {
		ok := jobDeTest("job-regime-"+regime, "agent.relever_ressources")
		ok.Target[cleRegime] = regime
		if e := validationDuJob(ok); e != nil {
			t.Errorf("régime %q du cahier refusé à l'entrée : %s", regime, e.Code)
		}
	}

	sansRegime := jobDeTest("job-sans-regime", "agent.relever_ressources")
	if e := validationDuJob(sansRegime); e != nil {
		t.Errorf("un job qui ne nomme pas de régime est refusé : %s — le régime doit rester facultatif", e.Code)
	}
}
