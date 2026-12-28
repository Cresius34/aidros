package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"
)

// noeudVivantEtBattu : un nœud au registre, daté vivant par son inscription, et
// porteur d'un battement riche. C'est la matière que candidatsDuRegistre sait lire.
func noeudVivantEtBattu(t *testing.T, id string, vramLibres []*int, latence *int) {
	t.Helper()
	if _, e := enregistreNoeudDuRegistre(noeudDeTest(id, roleAgent)); e != nil {
		t.Fatalf("inscrire %s : %s", id, e.Code)
	}
	hb := battementDeTest(id, vramLibres)
	hb.LatenceMs = latence
	if e := consigneBattementDuNoeud(hb); e != nil {
		t.Fatalf("battre %s : %s", id, e.Code)
	}
}

// jobEnFileAuMagasin : un job accepté puis mis en file, écrit dans le magasin.
// La mise en file passe par la transition acceptée → en-file du contrat.
func jobEnFileAuMagasin(t *testing.T, vramDemandee, timeout int) string {
	t.Helper()
	j := jobNeuf("tester", "demande-1", "idem-1")
	j.JobID = identifiantDuJob("job")
	j.TimeoutS = timeout
	if vramDemandee > 0 {
		j.Requirements = map[string]int{cleExigenceVramMib: vramDemandee}
	}
	j.Etat = jobEnFile
	if e := ecrireLeJob(j); e != nil {
		t.Fatalf("écrire le job en file : %s", e.Code)
	}
	return j.JobID
}

// TestLeGestePoseLaReservationEtReserveLeJob : le geste complet, celui que la CI
// ne peut pas voir sans un appelant. Un job en file + un nœud riche → réservation
// conservée, job passé à « réservé » dans le magasin, événement job.reserved écrit.
func TestLeGestePoseLaReservationEtReserveLeJob(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, intPtr(5))
	jobID := jobEnFileAuMagasin(t, 4096, 600)

	res, e := placeLeJob(jobID)
	if e != nil {
		t.Fatalf("le geste refuse alors qu'un nœud est riche : %s — %s", e.Code, e.Message)
	}
	if res.Reservation.NodeID != "riche" {
		t.Errorf("réservation posée sur %q, attendu « riche »", res.Reservation.NodeID)
	}
	if res.Reservation.VramReserveeMiB != 4096 {
		t.Errorf("VRAM réservée = %d, attendu 4096", res.Reservation.VramReserveeMiB)
	}
	if res.Reservation.GpuID == "" {
		t.Error("la réservation ne nomme aucune carte : elle ne lie rien")
	}
	if res.Reservation.JobID != jobID {
		t.Errorf("la réservation porte le job %q, attendu %q", res.Reservation.JobID, jobID)
	}
	if res.Decision.Motif == "" {
		t.Error("le geste ne dit pas pourquoi ce nœud gagne")
	}

	// La réservation est conservée et se relit (c'est le début du bail, unité ②).
	relu, vu := reservationConservee(res.Reservation.ReservationID)
	if !vu {
		t.Fatal("la réservation posée ne se relit pas : elle serait évaporée")
	}
	if relu.NodeID != "riche" || relu.VramReserveeMiB != 4096 {
		t.Errorf("la réservation relue ne correspond pas : %+v", relu)
	}

	// Le job a bien changé d'état DANS LE MAGASIN (preuve de persistance, pas de retour).
	j, _ := jobDuMagasin(jobID)
	if j.Etat != jobReserve {
		t.Errorf("le job reste à %q, attendu %q : le geste n'a pas réservé", j.Etat, jobReserve)
	}

	// L'historique porte l'événement, avec la réservation rattachée.
	trouve := false
	for _, ev := range evenementsDuJob(jobID) {
		if ev.Type == evenementReserve {
			trouve = true
			if rid, _ := ev.Donnees[cleDonneeReservationID].(string); rid != res.Reservation.ReservationID {
				t.Errorf("l'événement réservé ne rattache pas la réservation : %v", ev.Donnees)
			}
		}
	}
	if !trouve {
		t.Error("aucun événement job.reserved écrit : l'historique ne raconte pas la réservation")
	}
}

// TestLaReservationEstValideEtASaEcheance : une réservation sans échéance fuit
// (ReservationValide). Le geste doit en poser une, après l'accord, dans la durée du job.
func TestLaReservationEstValideEtASaEcheance(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)

	res, e := placeLeJob(jobID)
	if e != nil {
		t.Fatal(e.Code)
	}
	if err := clusterReservationValide(res.Reservation); err != nil {
		t.Errorf("la réservation posée est refusée par le contrat : %s — %s", err.Code, err.Message)
	}
	if res.Reservation.Politique != politiqueReservation {
		t.Errorf("politique de réservation = %q, attendu %q", res.Reservation.Politique, politiqueReservation)
	}
	accorde, err1 := time.Parse(time.RFC3339, res.Reservation.AccordeeLe)
	expire, err2 := time.Parse(time.RFC3339, res.Reservation.ExpireLe)
	if err1 != nil || err2 != nil {
		t.Fatalf("les horodatages de la réservation ne se relisent pas : %v / %v", err1, err2)
	}
	duree := expire.Sub(accorde).Seconds()
	if duree < 599 || duree > 601 {
		t.Errorf("la réservation dure %.0f s, attendu ~600 s (le timeout du job)", duree)
	}
}

// TestPlancherDeDureeReservation : un job sans timeout ne doit pas donner une
// réservation qui meurt à l'instant ; le plancher la tient en vie.
func TestPlancherDeDureeReservation(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 0)

	res, e := placeLeJob(jobID)
	if e != nil {
		t.Fatal(e.Code)
	}
	accorde, _ := time.Parse(time.RFC3339, res.Reservation.AccordeeLe)
	expire, _ := time.Parse(time.RFC3339, res.Reservation.ExpireLe)
	if duree := expire.Sub(accorde).Seconds(); duree < 59 || duree > 61 {
		t.Errorf("réservation de %.0f s pour un job sans timeout, attendu le plancher ~60 s", duree)
	}
}

// TestLeRegistreEteintNePlaceRien : pas de registre, aucune mesure à comparer.
// Le geste le dit avant même de lire le job (comme la route du registre).
func TestLeRegistreEteintNePlaceRien(t *testing.T) {
	testHome(t)
	_, e := placeLeJob("importe-quoi")
	if e == nil || e.Code != "registre_eteint" {
		t.Errorf("registre éteint : %+v, attendu le refus registre_eteint", e)
	}
}

// TestLeJobInconnuEstRefuse : on ne place pas un job que le magasin ne connaît pas.
func TestLeJobInconnuEstRefuse(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	_, e := placeLeJob("fantome")
	if e == nil || e.Code != "job_inconnu" {
		t.Errorf("job inconnu : %+v, attendu job_inconnu", e)
	}
}

// TestLeJobPasEnFileEstRefuse : seul le passage en-file → réservé est autorisé.
// Un job déjà accepté ne se place pas directement en réservé.
func TestLeJobPasEnFileEstRefuse(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	j := jobNeuf("tester", "demande-1", "idem-1")
	j.JobID = identifiantDuJob("job")
	if e := ecrireLeJob(j); e != nil {
		t.Fatal(e.Code)
	}
	_, e := placeLeJob(j.JobID)
	if e == nil || e.Code != "job_pas_en_file" {
		t.Errorf("job accepté (pas en file) : %+v, attendu job_pas_en_file", e)
	}
}

// TestUnNudVivantSansMesureNeRecoitRien : un nœud vivant mais jamais battu n'est
// pas candidat — le geste ne place pas sur une machine sans mesure conservée.
func TestUnNudVivantSansMesureNeRecoitRien(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	if _, e := enregistreNoeudDuRegistre(noeudDeTest("non-battu", roleAgent)); e != nil {
		t.Fatal(e.Code)
	}
	jobID := jobEnFileAuMagasin(t, 4096, 600)

	_, e := placeLeJob(jobID)
	if e == nil {
		t.Fatal("placé sur un nœud vivant mais jamais battu : la mesure absente a compté")
	}
	if e.Code != "aucun_candidat" {
		t.Errorf("refus = %q, attendu aucun_candidat (le nœud sans battement n'est pas candidat)", e.Code)
	}
}

// TestLeGesteRespecteLaMarge : un nœud vivant et battu, mais trop juste après
// marge, ne reçoit pas le job. Le geste ne place pas en dessous de la marge.
func TestLeGesteRespecteLaMarge(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "juste", []*int{intPtr(5000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)

	_, e := placeLeJob(jobID)
	if e == nil {
		t.Fatal("placé alors qu'il reste 904 Mio sous la marge de 1 024")
	}
	if e.Code != "vram_insuffisante" {
		t.Errorf("refus = %q, attendu vram_insuffisante", e.Code)
	}
}

// TestLaRoutePlaceLeJobParLePost : preuve par la ROUTE, la même que la mission 07
// unité 1a. Un vrai POST sur /api/cluster/allocation → la réservation est conservée
// et le job passe à réservé. C'est le geste de l'appelant réel, pas un appel Go.
func TestLaRoutePlaceLeJobParLePost(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)

	corps, err := json.Marshal(map[string]string{cleCorpsJobID: jobID})
	if err != nil {
		t.Fatal(err)
	}
	requete := httptest.NewRequest(http.MethodPost, "/api/cluster/allocation", strings.NewReader(string(corps)))
	requete.Header.Set("Content-Type", "application/json")
	rendu := httptest.NewRecorder()
	handleClusterAllocation(rendu, requete)

	if rendu.Code != http.StatusOK {
		t.Fatalf("la route répond %d, attendu 200 : %s", rendu.Code, rendu.Body.String())
	}
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatalf("la réponse de la route est illisible : %v", err)
	}
	if place, _ := rep[cleRenduPlace].(bool); !place {
		t.Errorf("la route ne confirme pas avoir placé : %v", rep)
	}
	rid, _ := rep[cleRenduResaID].(string)
	if rid == "" {
		t.Fatal("la route ne rend aucun identifiant de réservation")
	}
	if _, vu := reservationConservee(rid); !vu {
		t.Fatal("la réservation annoncée par la route ne se relit pas : elle est évaporée")
	}

	j, _ := jobDuMagasin(jobID)
	if j.Etat != jobReserve {
		t.Errorf("après le POST, le job reste à %q, attendu %q", j.Etat, jobReserve)
	}
}

// TestLaRouteRefuseUnJobSansIdentifiant : un POST sans job nommé est refusé 422.
func TestLaRouteRefuseUnJobSansIdentifiant(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	requete := httptest.NewRequest(http.MethodPost, "/api/cluster/allocation", strings.NewReader(`{}`))
	rendu := httptest.NewRecorder()
	handleClusterAllocation(rendu, requete)
	if rendu.Code != http.StatusUnprocessableEntity {
		t.Errorf("POST sans job : %d, attendu 422", rendu.Code)
	}
}

// TestLaRouteRendLeRefusEn422 : un nœud trop juste ressort en 422, pas en 500.
// Le code HTTP suit le refus du moteur, il ne l'invente pas.
func TestLaRouteRendLeRefusEn422(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "juste", []*int{intPtr(5000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)

	corps, _ := json.Marshal(map[string]string{cleCorpsJobID: jobID})
	requete := httptest.NewRequest(http.MethodPost, "/api/cluster/allocation", strings.NewReader(string(corps)))
	rendu := httptest.NewRecorder()
	handleClusterAllocation(rendu, requete)

	if rendu.Code != http.StatusUnprocessableEntity {
		t.Fatalf("nœud trop juste : %d, attendu 422 : %s", rendu.Code, rendu.Body.String())
	}
	var err ClusterErreur
	if e := json.Unmarshal(rendu.Body.Bytes(), &err); e != nil {
		t.Fatal(e)
	}
	if err.Code != "vram_insuffisante" {
		t.Errorf("la route rend le code %q, attendu vram_insuffisante", err.Code)
	}
}

func conflitDeBucketPourPlacement(t *testing.T, bucket, key string) {
	t.Helper()
	if err := update(bucket, func(b *bolt.Bucket) error {
		if err := b.Delete([]byte(key)); err != nil {
			return err
		}
		_, err := b.CreateBucket([]byte(key))
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestLePlacementNeLaissePasDePartiesEcrites(t *testing.T) {
	cas := []struct {
		nom    string
		bucket string
		key    string
	}{
		{"reservation", bkReservations, cleDeLaReservation("resa-atomic")},
		{"job", bkJobs, cleDuJob("job-atomic")},
		{"evenement", bkEvenements, cleDeLEvenement("ev-atomic")},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			testHome(t)
			j := jobNeuf("tester", "demande-atomic", "idem-atomic")
			j.JobID = "job-atomic"
			j.Etat = jobEnFile
			if e := ecrireLeJob(j); e != nil {
				t.Fatal(e.Code)
			}
			maintenant := heureDuJob()
			r := ResourceReservation{
				SchemaVersion:   schemaVersion,
				ReservationID:   "resa-atomic",
				NodeID:          "riche",
				JobID:           j.JobID,
				Politique:       politiqueReservation,
				VramReserveeMiB: 4096,
				AccordeeLe:      maintenant,
				ExpireLe:        time.Now().UTC().Add(time.Minute).Format(time.RFC3339),
			}
			ev := JobEvent{SchemaVersion: schemaVersion, EventID: "ev-atomic", JobID: j.JobID, Type: evenementReserve}
			conflitDeBucketPourPlacement(t, c.bucket, c.key)
			j.Etat = jobReserve
			if e := ecrireLePlacement(j, r, ev); e == nil {
				t.Fatal("placement accepté malgré un conflit de bucket")
			}
			if _, vu := reservationConservee(r.ReservationID); vu {
				t.Error("réservation survivante")
			}
			relu, vu := jobDuMagasin(j.JobID)
			if c.bucket == bkJobs {
				if vu {
					t.Error("job remplacé par un bucket sans rollback")
				}
			} else if !vu || relu.Etat != jobEnFile {
				t.Errorf("job non restauré : vu=%v état=%q", vu, relu.Etat)
			}
			for _, event := range evenementsDuJob(j.JobID) {
				if event.EventID == ev.EventID {
					t.Error("événement survivant")
				}
			}
		})
	}
}
