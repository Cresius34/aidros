package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// noeudInscritPuisVieilli : inscrit au registre, puis re-écrit avec un silence
// de `secondes` — c'est ainsi que les filets du registre fabriquent un sans-vie.
func noeudInscritPuisVieilli(t *testing.T, id string, secondes int) {
	t.Helper()
	n, e := enregistreNoeudDuRegistre(noeudDeTest(id, roleAgent))
	if e != nil {
		t.Fatalf("inscrire %s : %s", id, e.Code)
	}
	n.DerniereVue = time.Now().UTC().Add(-time.Duration(secondes) * time.Second).Format(time.RFC3339)
	if err := putJSON(bkNoeuds, cleNoeud+":"+n.NodeID, n); err != nil {
		t.Fatalf("dater %s : %v", id, err)
	}
}

// reservationPosee : une réservation écrite au magasin, avec une échéance dans
// `secondes` (négatif = déjà expirée), rattachée à un job à l'état demandé.
func reservationPosee(t *testing.T, jobID, noeud, carte string, etatJob string, echeanceDans int) string {
	t.Helper()
	if etatJob != "" {
		j, vu := jobDuMagasin(jobID)
		if !vu {
			t.Fatalf("job %s absent du magasin", jobID)
		}
		j.Etat = etatJob
		if e := ecrireLeJob(j); e != nil {
			t.Fatalf("dater l'état du job : %s", e.Code)
		}
	}
	r := ResourceReservation{
		SchemaVersion:   schemaVersion,
		ReservationID:   identifiantDuJob("resa"),
		NodeID:          noeud,
		GpuID:           carte,
		JobID:           jobID,
		Politique:       politiqueReservation,
		VramReserveeMiB: 4096,
		AccordeeLe:      heureDuJob(),
		ExpireLe:        time.Now().UTC().Add(time.Duration(echeanceDans) * time.Second).Format(time.RFC3339),
	}
	if e := consigneLaReservation(r); e != nil {
		t.Fatalf("poser la réservation : %s", e.Code)
	}
	return r.ReservationID
}

// horlogeAvancee : le temps s'écoule sur un bail NÉ VALIDE. Le contrat refuse
// d'écrire une réservation déjà morte (échéance avant l'accord) — mesuré. Donc
// « expiré » ne s'écrit pas, il se laisse advenir : on re-date l'échéance au
// magasin, comme le ferait l'horloge.
func horlogeAvancee(t *testing.T, reservationID string, secondes int) {
	t.Helper()
	r, vu := reservationConservee(reservationID)
	if !vu {
		t.Fatalf("bail %s introuvable", reservationID)
	}
	r.ExpireLe = time.Now().UTC().Add(time.Duration(secondes) * time.Second).Format(time.RFC3339)
	if err := putJSON(bkReservations, cleDeLaReservation(reservationID), r); err != nil {
		t.Fatalf("avancer l'horloge : %v", err)
	}
}

// TestRenouvellementProlongeLeBail : le contrat portait RenouveleeLe et personne
// ne l'écrivait. Un bail vivant se prolonge, et le renouvellement est daté.
func TestRenouvellementProlongeLeBail(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobReserve, 300)

	avant, _ := reservationConservee(rid)
	apres, e := renouvelleLaReservation(rid, 900)
	if e != nil {
		t.Fatalf("renouveler un bail vivant : %s — %s", e.Code, e.Message)
	}
	if apres.RenouveleeLe == "" {
		t.Error("le renouvellement ne date pas RenouveleeLe, que le contrat attendait")
	}
	expire, err := time.Parse(time.RFC3339, apres.ExpireLe)
	if err != nil {
		t.Fatalf("la nouvelle échéance ne se relit pas : %v", err)
	}
	if duree := time.Until(expire).Seconds(); duree < 898 || duree > 902 {
		t.Errorf("nouvelle échéance dans %.0f s, attendu ~900 s", duree)
	}
	if apres.ExpireLe == avant.ExpireLe {
		t.Error("l'échéance n'a pas bougé : le renouvellement n'a rien fait")
	}
	if apres.VramReserveeMiB != avant.VramReserveeMiB || apres.NodeID != avant.NodeID {
		t.Error("le renouvellement a changé la réservation elle-même, pas seulement sa date")
	}

	relu, _ := reservationConservee(rid)
	if relu.ExpireLe != apres.ExpireLe {
		t.Error("le bail renouvelé ne se relit pas prolongé : l'écriture n'a pas porté")
	}
}

// TestBailExpireNeSeRanimePas : le cahier ne ranime pas un bail mort. Le job sera
// replacé ; la réservation d'avant ne revient pas à la vie.
func TestBailExpireNeSeRanimePas(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobReserve, 30)
	horlogeAvancee(t, rid, -30)

	_, e := renouvelleLaReservation(rid, 900)
	if e == nil || e.Code != "bail_expire" {
		t.Errorf("bail expiré renouvelé : %+v, attendu bail_expire", e)
	}
}

// TestOnNeRenouvellePasUnBailSurJobTermine : le job est réussi ; retenir sa carte
// serait une fuite. Le renouvellement le dit, le balayage la purgera.
func TestOnNeRenouvellePasUnBailSurJobTermine(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobReussi, 300)

	_, e := renouvelleLaReservation(rid, 900)
	if e == nil || e.Code != "bail_sur_job_termine" {
		t.Errorf("bail sur job réussi : %+v, attendu bail_sur_job_termine", e)
	}
}

// TestBailInconnu : on ne renouvelle ni ne libère une réservation jamais accordée.
func TestBailInconnu(t *testing.T) {
	testHome(t)
	if _, e := renouvelleLaReservation("jamais-accordee", 900); e == nil || e.Code != "bail_inconnu" {
		t.Errorf("renouveler un bail inconnu : %+v, attendu bail_inconnu", e)
	}
	if e := libereLaReservation("jamais-accordee", false, ""); e == nil || e.Code != "bail_inconnu" {
		t.Errorf("libérer un bail inconnu : %+v, attendu bail_inconnu", e)
	}
}

// TestDureeDeRenouvellementGardee : un renouvellement d'un jour n'est plus un
// renouvellement ; et zéro tombe sur le plancher, pas sur une échéance morte.
func TestDureeDeRenouvellementGardee(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobReserve, 300)

	if _, e := renouvelleLaReservation(rid, plafondDureeRenouvellementSec+1); e == nil || e.Code != "duree_renouvellement_trop_longue" {
		t.Errorf("renouvellement d'un jour et un : %+v, attendu la garde de durée", e)
	}

	r, e := renouvelleLaReservation(rid, 0)
	if e != nil {
		t.Fatalf("renouvellement à zéro : %s", e.Code)
	}
	expire, _ := time.Parse(time.RFC3339, r.ExpireLe)
	if duree := time.Until(expire).Seconds(); duree < 59 || duree > 61 {
		t.Errorf("renouvellement à zéro = %.0f s, attendu le plancher ~60 s", duree)
	}
}

// TestLiberationControleeDunBailVivant : libérer un bail dont le job attend rend
// le job à la file et fait mourir la réservation.
func TestLiberationControleeDunBailVivant(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobReserve, 300)

	if e := libereLaReservation(rid, false, "l'humain a tout arrêté"); e != nil {
		t.Fatalf("libérer un bail d'attente : %s — %s", e.Code, e.Message)
	}
	if _, vu := reservationConservee(rid); vu {
		t.Error("la réservation libérée se relit encore : elle retient toujours la carte")
	}
	j, _ := jobDuMagasin(jobID)
	if j.Etat != jobEnFile {
		t.Errorf("le job reste à %q, attendu %q : libérer sans moteur ne doit pas perdre le job", j.Etat, jobEnFile)
	}
	trouve := false
	for _, ev := range evenementsDuJob(jobID) {
		if ev.Type == evenementEnFile {
			trouve = true
		}
	}
	if !trouve {
		t.Error("aucun événement job.queued : l'historique ne dit pas pourquoi le job est revenu en file")
	}
}

// TestLeCahierGardeLeMoteurEnService : « ne libère jamais automatiquement un
// moteur encore utilisé sans procédure contrôlée ». Sans forcer, le refus vient.
func TestLeCahierGardeLeMoteurEnService(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobEnCours, 300)

	e := libereLaReservation(rid, false, "")
	if e == nil || e.Code != "moteur_en_service" {
		t.Fatalf("libérer un moteur qui court : %+v, attendu moteur_en_service", e)
	}
	if _, vu := reservationConservee(rid); !vu {
		t.Error("la réservation a sauté alors que la libération était refusée")
	}

	if e := libereLaReservation(rid, true, "redémarrage demandé par l'humain"); e != nil {
		t.Fatalf("la libération contrôlée (forcer) est refusée : %s — %s", e.Code, e.Message)
	}
	if _, vu := reservationConservee(rid); vu {
		t.Error("le forcer n'a pas libéré la réservation")
	}
	j, _ := jobDuMagasin(jobID)
	if j.Etat != jobEnCours {
		t.Errorf("le forcer a changé le job à %q : libérer la carte ne doit pas écrire l'état d'un job qui court", j.Etat)
	}
}

// TestLeBalayagePurgeUnJobTermine : la réservation d'un job réussi ne fuit pas.
func TestLeBalayagePurgeUnJobTermine(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobReussi, 3600)

	bilan := reconcilieLesBaux()
	if len(bilan.Purges) != 1 {
		t.Fatalf("%d purge(s), attendu 1 : %+v", len(bilan.Purges), bilan.Purges)
	}
	if _, vu := reservationConservee(rid); vu {
		t.Error("la réservation d'un job réussi survit au balayage : c'est la fuite")
	}
}

// TestLeBalayagePurgeUnJobAbsent : le job n'est plus dans le magasin.
func TestLeBalayagePurgeUnJobAbsent(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	rid := reservationPosee(t, "job-efface-d-avant", "riche", "carte-0", "", 3600)

	bilan := reconcilieLesBaux()
	if len(bilan.Purges) != 1 {
		t.Fatalf("%d purge(s), attendu 1", len(bilan.Purges))
	}
	if _, vu := reservationConservee(rid); vu {
		t.Error("la réservation d'un job disparu survit au balayage")
	}
}

// TestLeBalayagePerdUnAgentMuet : le nœud ne bat plus → le job est perdu, la
// réservation meurt avec lui. Le contrat interdit « perdu → en-cours », pas ceci.
func TestLeBalayagePerdUnAgentMuet(t *testing.T) {
	testHome(t)
	noeudInscritPuisVieilli(t, "muet", 90)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "muet", "carte-0", jobEnCours, 3600)

	bilan := reconcilieLesBaux()
	if len(bilan.Perdus) != 1 {
		t.Fatalf("%d perdu(s), attendu 1 : %+v", len(bilan.Perdus), bilan.Perdus)
	}
	j, _ := jobDuMagasin(jobID)
	if j.Etat != jobPerdu {
		t.Errorf("le job reste à %q, attendu %q après la perte de son agent", j.Etat, jobPerdu)
	}
	if _, vu := reservationConservee(rid); vu {
		t.Error("la réservation d'un agent muet retient encore une carte")
	}
}

// TestLeBalayageExpireUnBailSansExecution : bail expiré, le job attendait : rien
// ne tournait, donc il retourne en file. C'est le cas sans risque pour le cahier.
func TestLeBalayageExpireUnBailSansExecution(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobReserve, 30)
	horlogeAvancee(t, rid, -10)

	bilan := reconcilieLesBaux()
	if len(bilan.Expiries) != 1 {
		t.Fatalf("%d expiré(s), attendu 1 : %+v", len(bilan.Expiries), bilan.Expiries)
	}
	j, _ := jobDuMagasin(jobID)
	if j.Etat != jobEnFile {
		t.Errorf("le job reste à %q, attendu %q : un bail expiré sans exécution rend le job", j.Etat, jobEnFile)
	}
	if _, vu := reservationConservee(rid); vu {
		t.Error("la réservation expirée survit encore")
	}
}

// TestLeBalayageNeTouchePasAuMoteurEnService : bail expiré MAIS le job court.
// Le balayage ne libère pas tout seul — la phrase du cahier, dans le balayage.
func TestLeBalayageNeTouchePasAuMoteurEnService(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobEnCours, 30)
	horlogeAvancee(t, rid, -10)

	bilan := reconcilieLesBaux()
	if len(bilan.EnService) != 1 {
		t.Fatalf("%d signalé en service, attendu 1 : %+v", len(bilan.EnService), bilan.EnService)
	}
	if _, vu := reservationConservee(rid); !vu {
		t.Error("le balayage a libéré un moteur qui tournait : ce que le cahier défend")
	}
	j, _ := jobDuMagasin(jobID)
	if j.Etat != jobEnCours {
		t.Errorf("le job court est passé à %q : le balayage n'a rien à y faire", j.Etat)
	}
}

// TestLeBalayageSignaleUneEcheanceIllisible : une échéance qu'on ne relit pas
// n'est pas une échéance passée. Le balayage ne détruit pas sur une lecture ratée.
func TestLeBalayageSignaleUneEcheanceIllisible(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	j, _ := jobDuMagasin(jobID)
	j.Etat = jobReserve
	if e := ecrireLeJob(j); e != nil {
		t.Fatal(e.Code)
	}
	r := ResourceReservation{
		SchemaVersion:   schemaVersion,
		ReservationID:   identifiantDuJob("resa"),
		NodeID:          "riche",
		GpuID:           "carte-0",
		JobID:           jobID,
		Politique:       politiqueReservation,
		VramReserveeMiB: 4096,
		AccordeeLe:      heureDuJob(),
		ExpireLe:        "mardi vers 17h",
	}
	if e := consigneLaReservation(r); e != nil {
		t.Fatalf("poser une réservation à échéance illisible : %s", e.Code)
	}

	bilan := reconcilieLesBaux()
	if len(bilan.Inconnus) != 1 {
		t.Fatalf("%d signalé illisible, attendu 1 : %+v", len(bilan.Inconnus), bilan.Inconnus)
	}
	if len(bilan.Purges)+len(bilan.Expiries)+len(bilan.Perdus) != 0 {
		t.Error("le balayage a détruit sur une échéance qu'il ne savait pas lire")
	}
}

// TestLaCarteDesBauxSeLit : la vue du cahier a besoin de lire les réservations.
func TestLaCarteDesBauxSeLit(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	reservationPosee(t, jobID, "riche", "carte-0", jobReserve, 300)

	bilan := reconcilieLesBaux()
	carte := carteDesBaux(bilan)
	if carte["baux_total"] != 1 {
		t.Errorf("baux_total = %v, attendu 1", carte["baux_total"])
	}
	if carte["emetteur"] != emetteurReconciliateur {
		t.Errorf("la carte ne nomme pas son émetteur : %v", carte["emetteur"])
	}
	if h, _ := carte["horodatage"].(string); h == "" {
		t.Error("la carte des baux ne se date pas")
	}
}

// --- la route des baux : preuve par la route, comme les unités 1a et 1c ---

func appeleLaRouteDesBaux(t *testing.T, methode, url string) *httptest.ResponseRecorder {
	t.Helper()
	requete := httptest.NewRequest(methode, url, strings.NewReader("{}"))
	requete.Header.Set("Content-Type", "application/json")
	rendu := httptest.NewRecorder()
	handleClusterBaux(rendu, requete)
	return rendu
}

// TestLaRouteListeLesBaux : la vue « réservations » du cahier se lit par la route.
func TestLaRouteListeLesBaux(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobReserve, 300)

	requete := httptest.NewRequest(http.MethodGet, "/api/cluster/leases", nil)
	rendu := httptest.NewRecorder()
	handleClusterBaux(rendu, requete)
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET baux : %d : %s", rendu.Code, rendu.Body.String())
	}
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep["baux_total"] != float64(1) {
		t.Fatalf("baux_total = %v, attendu 1 : %v", rep["baux_total"], rep)
	}
	lignes, _ := rep["baux"].([]any)
	if len(lignes) != 1 {
		t.Fatalf("%d lignes de bail rendues, attendu 1", len(lignes))
	}
	ligne, _ := lignes[0].(map[string]any)
	if ligne[cleDonneeReservationID] != rid {
		t.Errorf("la ligne ne nomme pas le bail : %v", ligne)
	}
	if ligne["etat_du_job"] != jobReserve || ligne["vie"] != vieRegistreVivant {
		t.Errorf("la ligne du bail est incomplète : %v", ligne)
	}
}

// TestLaRouteRenouvelleLeBail : POST ?renouveler=1&duree=900 prolonge le bail.
func TestLaRouteRenouvelleLeBail(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobReserve, 300)

	rendu := appeleLaRouteDesBaux(t, http.MethodPost, "/api/cluster/leases?reservation_id="+rid+"&renouveler=1&duree=900")
	if rendu.Code != http.StatusOK {
		t.Fatalf("POST renouveler : %d : %s", rendu.Code, rendu.Body.String())
	}
	relu, _ := reservationConservee(rid)
	if relu.RenouveleeLe == "" {
		t.Error("la route a renouvelé sans dater RenouveleeLe")
	}
}

// TestLaRouteRefuseDeLibererUnMoteurQuiCourt : le cahier, par la route.
func TestLaRouteRefuseDeLibererUnMoteurQuiCourt(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "riche", "carte-0", jobEnCours, 300)

	rendu := appeleLaRouteDesBaux(t, http.MethodPost, "/api/cluster/leases?reservation_id="+rid+"&liberer=1")
	if rendu.Code != http.StatusUnprocessableEntity {
		t.Fatalf("libérer un moteur qui court : %d, attendu 422 : %s", rendu.Code, rendu.Body.String())
	}
	var e ClusterErreur
	if err := json.Unmarshal(rendu.Body.Bytes(), &e); err != nil {
		t.Fatal(err)
	}
	if e.Code != "moteur_en_service" {
		t.Errorf("code rendu %q, attendu moteur_en_service", e.Code)
	}
	if _, vu := reservationConservee(rid); !vu {
		t.Error("le refus a quand même libéré la réservation")
	}
}

// TestLaRouteReconcilieEnPost : POST ?reconcilier=1 rend le bilan du balayage.
func TestLaRouteReconcilieEnPost(t *testing.T) {
	testHome(t)
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	reservationPosee(t, jobID, "riche", "carte-0", jobReussi, 3600)

	rendu := appeleLaRouteDesBaux(t, http.MethodPost, "/api/cluster/leases?reconcilier=1")
	if rendu.Code != http.StatusOK {
		t.Fatalf("POST reconcilier : %d : %s", rendu.Code, rendu.Body.String())
	}
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep["nombre_purges"] != float64(1) {
		t.Errorf("nombre_purges = %v, attendu 1 : %v", rep["nombre_purges"], rep)
	}
}

// TestLaRouteDuBailExigeUnIdentifiant : POST sans bail nommé → 422, pas 500.
func TestLaRouteDuBailExigeUnIdentifiant(t *testing.T) {
	testHome(t)
	rendu := appeleLaRouteDesBaux(t, http.MethodPost, "/api/cluster/leases?renouveler=1")
	if rendu.Code != http.StatusUnprocessableEntity {
		t.Errorf("POST sans bail : %d, attendu 422", rendu.Code)
	}
}
