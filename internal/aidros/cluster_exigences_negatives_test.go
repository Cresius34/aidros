package aidros

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestLesExigencesNegativesSontRefuseesParLeMagasin(t *testing.T) {
	for _, cle := range clesExigenceConnues() {
		job := jobDeTest("job-exigence-negative-"+cle, "agent.relever_ressources")
		job.Requirements = map[string]int{cle: -1}
		e := validationDuJob(job)
		if e == nil || e.Code != codeJobReglageRefuse {
			t.Errorf("%s : refus = %+v, attendu %s", cle, e, codeJobReglageRefuse)
			continue
		}
		if e.Champ != "requirements."+cle || e.Recu != "-1" || !e.Remediable {
			t.Errorf("%s : refus incomplet : %+v", cle, e)
		}
		job.Requirements = map[string]int{cle: 0}
		if e := validationDuJob(job); e != nil {
			t.Errorf("%s à zéro doit rester valide : %+v", cle, e)
		}
	}
}

func TestLaRouteRefuseUneExigenceNegativeSansEcrire(t *testing.T) {
	testHome(t)
	rendu := posteLaDemande(t, `{"operation":"tester","requirements":{"vram_reservee_mib":-1}}`)
	if rendu.Code != http.StatusUnprocessableEntity {
		t.Fatalf("exigence négative : %d, attendu 422 — %s", rendu.Code, rendu.Body.String())
	}
	var e ClusterErreur
	if err := json.Unmarshal(rendu.Body.Bytes(), &e); err != nil {
		t.Fatal(err)
	}
	if e.Code != codeJobReglageRefuse || e.Champ != "requirements.vram_reservee_mib" {
		t.Errorf("refus de route = %+v", e)
	}
	if total := len(listeDesJobsDuMagasin()); total != 0 {
		t.Errorf("%d jobs écrits malgré le refus, attendu 0", total)
	}
}

func TestLAllocationRefuseUneExigenceNegative(t *testing.T) {
	hb := noeuudAvecVRAM("n", []*int{intPtr(12000)}, nil)
	hb.RamLibreMiB = intPtr(8192)
	for _, requirements := range []map[string]int{
		{cleExigenceVramMib: -1},
		{cleExigenceRamMib: -1},
	} {
		job := ClusterJob{JobID: "job-allocation-negative", Etat: jobEnFile, Requirements: requirements}
		d := decideAllocation(job, []NodeHeartbeat{hb}, aucuneMemoireRetenue())
		if allocationAcceptee(d) || d.Refus != "exigence_negative" {
			t.Errorf("requirements %v : décision = %+v, attendu exigence_negative", requirements, d)
		}
	}
}

func TestLesReservationsNegativesSontRefusees(t *testing.T) {
	base := ResourceReservation{
		ReservationID:   "resa-negative",
		AccordeeLe:      "2026-12-05T08:00:00Z",
		ExpireLe:        "2026-12-05T09:00:00Z",
		VramReserveeMiB: 4096,
		RamReserveeMiB:  8192,
	}
	for _, cas := range []struct {
		champ string
		vram  int
		ram   int
	}{
		{champ: "vram_reservee_mib", vram: -1, ram: 8192},
		{champ: "ram_reservee_mib", vram: 4096, ram: -1},
	} {
		r := base
		r.VramReserveeMiB = cas.vram
		r.RamReserveeMiB = cas.ram
		e := clusterReservationValide(r)
		if e == nil || e.Code != "reservation_negative" || e.Champ != cas.champ || e.Recu != "-1" || !e.Remediable {
			t.Errorf("%s : refus = %+v", cas.champ, e)
		}
	}
	base.VramReserveeMiB = 0
	base.RamReserveeMiB = 0
	if e := clusterReservationValide(base); e != nil {
		t.Errorf("réservations à zéro doivent rester valides : %+v", e)
	}
}

func TestLaReservationNegativeNEstPasEcrite(t *testing.T) {
	testHome(t)
	r := ResourceReservation{
		ReservationID:   "resa-negative-ecriture",
		AccordeeLe:      "2026-12-05T08:00:00Z",
		ExpireLe:        "2026-12-05T09:00:00Z",
		VramReserveeMiB: -1,
	}
	if e := consigneLaReservation(r); e == nil || e.Code != "reservation_negative" {
		t.Fatalf("écriture d'une réservation négative : %+v", e)
	}
	if _, vu := reservationConservee(r.ReservationID); vu {
		t.Error("la réservation négative a été écrite malgré le refus")
	}
}

func TestLesRefusDeValidationSontEn422(t *testing.T) {
	for _, code := range []string{codeJobReglageRefuse, codeJobExigenceInconnue, "exigence_negative", "reservation_negative"} {
		if got := codeHTTPDuRefus(&ClusterErreur{Code: code}); got != http.StatusUnprocessableEntity {
			t.Errorf("codeHTTPDuRefus(%s) = %d, attendu 422", code, got)
		}
	}
	if got := codeHTTPDuRefusDuBail(&ClusterErreur{Code: "reservation_negative"}); got != http.StatusUnprocessableEntity {
		t.Errorf("codeHTTPDuRefusDuBail(reservation_negative) = %d, attendu 422", got)
	}
}
