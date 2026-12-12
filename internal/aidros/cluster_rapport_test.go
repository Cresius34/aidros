package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// cluster_rapport_geste.go — MISSION 06, unité « suivre / récupérer ». Le cahier,
// l.587-588 : « suivre leur exécution ; récupérer les résultats ». Mesuré le 12/12 :
// job.started, job.progress, job.completed étaient déclarés et mappés mais appelés
// par les seuls tests, et ecrireLExecution n'avait AUCUN appelant hors tests — le
// magasin ne pouvait donc rien savoir de ce qui tournait. Ces filets jouent la porte.

const cheminDuRapportDuCluster = "/api/cluster/rapport"

func posteLeRapport(t *testing.T, corps map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	brut, err := json.Marshal(corps)
	if err != nil {
		t.Fatal(err)
	}
	rendu := httptest.NewRecorder()
	requete := httptest.NewRequest(http.MethodPost, cheminDuRapportDuCluster, strings.NewReader(string(brut)))
	requete.Header.Set("Content-Type", "application/json")
	handleClusterRapport(rendu, requete)
	return rendu
}

// jobPlaceAuMagasin : la voie réelle jusqu'à « réservé ». La table du contrat
// (TransitionsInterdites) ferme en_file → en_cours, donc un compte rendu d'exécution
// ne peut arriver que sur un job que le répasseur a bel et bien placé.
func jobPlaceAuMagasin(t *testing.T) (string, string) {
	t.Helper()
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "atelier-riche", []*int{intPtr(12000)}, intPtr(5))
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	res, e := placeLeJob(jobID)
	if e != nil {
		t.Fatalf("placer le job : %s — %s", e.Code, e.Message)
	}
	return jobID, res.Reservation.ReservationID
}

func executionRelue(t *testing.T, jobID, executionID string) JobExecution {
	t.Helper()
	for _, ex := range executionsDuJob(jobID) {
		if ex.ExecutionID == executionID {
			return ex
		}
	}
	t.Fatalf("l'exécution %s ne se relit pas pour %s", executionID, jobID)
	return JobExecution{}
}

func jobRelu(t *testing.T, jobID string) ClusterJob {
	t.Helper()
	j, vu := jobDuMagasin(jobID)
	if !vu {
		t.Fatalf("le job %s ne se relit pas", jobID)
	}
	return j
}

// TestLaRouteDuRapportEstDeclareeEtGardee : sans ligne de routage, le geste est du
// code mort. Le filet relit la table, il ne suppose pas que api() a été appelé.
func TestLaRouteDuRapportEstDeclareeEtGardee(t *testing.T) {
	source, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("la table de routage est illisible : %v", err)
	}
	for _, l := range strings.Split(string(source), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "//") {
			continue
		}
		if strings.Contains(l, `api("/api/cluster/rapport"`) {
			if !strings.Contains(l, "handleClusterRapport") {
				t.Errorf("la route /api/cluster/rapport ne pointe pas sur handleClusterRapport : %s", strings.TrimSpace(l))
			}
			return
		}
	}
	t.Fatal(`/api/cluster/rapport n'est pas déclarée par api() : suivre et récupérer serait du code mort`)
}

// TestLeGesteADUnAppelantDeProduction : la leçon du 8/12 et du 12/12 — quatre
// écriveurs et aucun poseur laissaient le magasin vide. Même garde pour rapporteLeJob.
func TestLeGesteADUnAppelantDeProduction(t *testing.T) {
	source, err := os.ReadFile("cluster_rapport_route.go")
	if err != nil {
		t.Fatalf("la porte du compte rendu est illisible : %v", err)
	}
	if !strings.Contains(string(source), "rapporteLeJob(") {
		t.Fatal("la route n'appelle pas rapporteLeJob : l'exécution resterait sans histoire")
	}
}

// TestLeRapportDemarreOuvreUneExecution : le premier maillon. job.started pose une
// exécution OUVERTE (pas de fin), au nœud du BAIL, avec la réservation du bail, et
// le job passe à « en cours » sous l'émetteur de l'agent.
func TestLeRapportDemarreOuvreUneExecution(t *testing.T) {
	testHome(t)
	jobID, resaID := jobPlaceAuMagasin(t)

	rendu := posteLeRapport(t, map[string]any{
		"job_id":  jobID,
		"type":    evenementDemarre,
		"node_id": "un-nome-qui-ment",
		"message": "l'agent a chargé les poids",
	})
	if rendu.Code != http.StatusOK {
		t.Fatalf("POST rapport : %d, attendu 200 — %s", rendu.Code, rendu.Body.String())
	}
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	executionID, _ := rep["execution_id"].(string)
	if strings.TrimSpace(executionID) == "" {
		t.Fatalf("aucune exécution annoncée : %v", rep)
	}
	if rep[cleRenduEtat] != jobEnCours {
		t.Errorf("etat = %v, attendu %q", rep[cleRenduEtat], jobEnCours)
	}

	ex := executionRelue(t, jobID, executionID)
	if ex.Fin != "" {
		t.Errorf("l'exécution porte une fin %q : elle serait close avant d'avoir commencé", ex.Fin)
	}
	// Le nœud vient du BAIL, pas de ce que l'agent a écrit : c'est la source du dépôt.
	if ex.NodeID != "atelier-riche" {
		t.Errorf("node_id = %q, attendu le nœud du bail %q", ex.NodeID, "atelier-riche")
	}
	if ex.ReservationID != resaID {
		t.Errorf("reservation_id = %q, attendu celle du bail %q", ex.ReservationID, resaID)
	}
	if ex.Tentative != 1 {
		t.Errorf("tentative = %d, attendu 1", ex.Tentative)
	}

	if relu := jobRelu(t, jobID); relu.Etat != jobEnCours {
		t.Errorf("le magasin dit %q, attendu %q", relu.Etat, jobEnCours)
	}

	ev, avis := evenementDuJobLePlusRecent(t, jobID, evenementDemarre)
	if !avis {
		t.Fatal("aucun événement job.started écrit : la transition ne serait pas historisée (cahier l.601)")
	}
	if ev.Emetteur != emetteurAgent {
		t.Errorf("émetteur %q, attendu %q", ev.Emetteur, emetteurAgent)
	}
	if ev.ExecutionID != executionID {
		t.Errorf("l'événement nomme l'exécution %q, attendu %q", ev.ExecutionID, executionID)
	}
}

func evenementDuJobLePlusRecent(t *testing.T, jobID, typeEvenement string) (JobEvent, bool) {
	t.Helper()
	var trouve JobEvent
	for _, ev := range evenementsDuJob(jobID) {
		if ev.Type != typeEvenement {
			continue
		}
		if ev.Date >= trouve.Date {
			trouve = ev
		}
	}
	return trouve, trouve.EventID != ""
}

// TestLaProgressionSeGardeEtSeRedit : job.progress monte la progression de
// l'exécution ouverte. Et un rapport qui ne porte AUCUN pourcentage ne doit pas
// effacer celui déjà connu — un rapport muet n'est pas une remise à zéro.
func TestLaProgressionSeGardeEtSeRedit(t *testing.T) {
	testHome(t)
	jobID, _ := jobPlaceAuMagasin(t)
	executionID := posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementDemarre})

	var rep map[string]any
	if err := json.Unmarshal(executionID.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	eid, _ := rep["execution_id"].(string)

	quarante := 40
	if rendu := posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementProgres, "progression_pct": quarante}); rendu.Code != http.StatusOK {
		t.Fatalf("progression 40 : %d — %s", rendu.Code, rendu.Body.String())
	}
	if ex := executionRelue(t, jobID, eid); ex.ProgressionPct == nil || *ex.ProgressionPct != 40 {
		t.Fatalf("progression = %v, attendu 40", ex.ProgressionPct)
	}

	if rendu := posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementProgres}); rendu.Code != http.StatusOK {
		t.Fatalf("progression muette : %d — %s", rendu.Code, rendu.Body.String())
	}
	if ex := executionRelue(t, jobID, eid); ex.ProgressionPct == nil || *ex.ProgressionPct != 40 {
		t.Errorf("le rapport muet a effacé la progression : %v, attendu 40", ex.ProgressionPct)
	}
	if ex := executionRelue(t, jobID, eid); ex.Fin != "" {
		t.Errorf("job.progress a clos l'exécution (fin %q) : la progression n'est pas une fin", ex.Fin)
	}
}

// TestLeCompletedRendLeResultatEtFerme : « récupérer les résultats » (l.588). Le
// résultat arrive, la fin se pose, l'ARTÉFACT se grave, et l'ERREUR reste absente :
// le contrat les sépare, une réussite qui déclare une erreur se contredit.
func TestLeCompletedRendLeResultatEtFerme(t *testing.T) {
	testHome(t)
	jobID, _ := jobPlaceAuMagasin(t)
	rendu := posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementDemarre})
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	eid, _ := rep["execution_id"].(string)

	cent := 100
	ferme := posteLeRapport(t, map[string]any{
		"job_id":          jobID,
		"type":            evenementAcheve,
		"progression_pct": cent,
		"resultat":        map[string]any{"chemin": "sortie/glb/renard.glb"},
		"artifact_ids":    []string{"art-1", "  ", "art-2"},
	})
	if ferme.Code != http.StatusOK {
		t.Fatalf("job.completed : %d — %s", ferme.Code, ferme.Body.String())
	}
	var rep2 map[string]any
	if err := json.Unmarshal(ferme.Body.Bytes(), &rep2); err != nil {
		t.Fatal(err)
	}
	if rep2[cleRenduEtat] != jobReussi {
		t.Errorf("etat = %v, attendu %q", rep2[cleRenduEtat], jobReussi)
	}
	if rep2[cleRenduRapportFermee] != true {
		t.Errorf("execution_fermee = %v, attendu true", rep2[cleRenduRapportFermee])
	}

	ex := executionRelue(t, jobID, eid)
	if ex.Fin == "" {
		t.Error("l'exécution réussie ne porte aucune fin : elle resterait ouverte pour toujours")
	}
	if ex.Resultat == nil {
		t.Error("le résultat de l'exécution est perdu")
	}
	if ex.Erreur != nil {
		t.Errorf("une exécution réussie porte une erreur %q : le contrat les sépare", ex.Erreur.Code)
	}

	j := jobRelu(t, jobID)
	if j.Etat != jobReussi {
		t.Errorf("le magasin dit %q, attendu %q", j.Etat, jobReussi)
	}
	if j.Resultat == nil {
		t.Error("le job ne porte pas son résultat : « récupérer les résultats » ne serait pas joué")
	}
	if j.Erreur != nil {
		t.Errorf("le job réussi porte une erreur %q", j.Erreur.Code)
	}
	if len(j.ArtifactIDs) != 2 || j.ArtifactIDs[0] != "art-1" || j.ArtifactIDs[1] != "art-2" {
		t.Errorf("artefacts = %v, attendu [art-1 art-2] (les vides triés)", j.ArtifactIDs)
	}
}

// TestLEchecGardeLErreurPasLeResultat : l'autre moitié de la séparation.
func TestLEchecGardeLErreurPasLeResultat(t *testing.T) {
	testHome(t)
	jobID, _ := jobPlaceAuMagasin(t)
	rendu := posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementDemarre})
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	eid, _ := rep["execution_id"].(string)

	echoue := posteLeRapport(t, map[string]any{
		"job_id":   jobID,
		"type":     evenementEchec,
		"resultat": map[string]any{"miettes": "ce qui a été écrit avant la panne"},
		"erreur":   map[string]any{"code": "moteur_sans_reponse", "message": "le moteur n'a rien rendu"},
	})
	if echoue.Code != http.StatusOK {
		t.Fatalf("job.failed : %d — %s", echoue.Code, echoue.Body.String())
	}
	if ex := executionRelue(t, jobID, eid); ex.Erreur == nil || ex.Erreur.Code != "moteur_sans_reponse" {
		t.Errorf("l'erreur de l'exécution est perdue : %v", ex.Erreur)
	} else if ex.Resultat != nil {
		t.Errorf("un échec grave un résultat %v : le contrat les sépare", ex.Resultat)
	}

	j := jobRelu(t, jobID)
	if j.Etat != jobEchoue {
		t.Errorf("le magasin dit %q, attendu %q", j.Etat, jobEchoue)
	}
	if j.Erreur == nil {
		t.Error("le job échoué ne porte aucune erreur : « gérer les erreurs » (l.589) ne serait pas joué")
	}
}

// TestLeRapportRefuseUnEvenementDuHub : job.accepted / job.queued / job.reserved /
// job.lost ne sont pas des comptes rendus d'exécution. Les émettre deux fois
// écraserait l'histoire écrite par le Hub ou le réconciliateur.
func TestLeRapportRefuseUnEvenementDuHub(t *testing.T) {
	testHome(t)
	jobID, _ := jobPlaceAuMagasin(t)

	for _, evenement := range []string{evenementAccepte, evenementEnFile, evenementReserve, evenementPerdu, evenementAnnule} {
		rendu := posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenement})
		if rendu.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s : %d, attendu 422 — %s", evenement, rendu.Code, rendu.Body.String())
			continue
		}
		var refus ClusterErreur
		if err := json.Unmarshal(rendu.Body.Bytes(), &refus); err != nil {
			t.Fatal(err)
		}
		if refus.Code != codeRapportEvenementRef {
			t.Errorf("%s : code %q, attendu %q", evenement, refus.Code, codeRapportEvenementRef)
		}
	}
	if relu := jobRelu(t, jobID); relu.Etat != jobReserve {
		t.Errorf("un événement refusé a bougé le job : %q, attendu %q", relu.Etat, jobReserve)
	}
}

// TestLeRapportRefuseUnEvenementQuiNExistePas : distinct du précédent — le
// protocole ne le connaît pas du tout.
func TestLeRapportRefuseUnEvenementQuiNExistePas(t *testing.T) {
	testHome(t)
	jobID, _ := jobPlaceAuMagasin(t)
	rendu := posteLeRapport(t, map[string]any{"job_id": jobID, "type": "job.saute"})
	if rendu.Code != http.StatusUnprocessableEntity {
		t.Fatalf("%d, attendu 422 — %s", rendu.Code, rendu.Body.String())
	}
	var refus ClusterErreur
	if err := json.Unmarshal(rendu.Body.Bytes(), &refus); err != nil {
		t.Fatal(err)
	}
	if refus.Code != codeJobEvenementInco {
		t.Errorf("code %q, attendu %q", refus.Code, codeJobEvenementInco)
	}
}

// TestLeRapportRefuseSansExecutionOuverte : progresser ou clore sans ouverture est
// un rapport qui ne dit rien de ce qui tourne. Deux motifs, et c'est la table du
// contrat qui tranche la première : réservé → en_cours est autorisé (donc progress
// et failed arrivent jusqu'à MA garde), réservé → réussi est fermé par
// TransitionsInterdites (donc completed se refuse pour transition_interdite).
func TestLeRapportRefuseSansExecutionOuverte(t *testing.T) {
	testHome(t)
	jobID, _ := jobPlaceAuMagasin(t)
	cent := 60

	for _, attendu := range []struct {
		evenement string
		code      string
	}{
		{evenementProgres, codeRapportSansOuverture},
		{evenementEchec, codeRapportSansOuverture},
		{evenementAcheve, codeJobTransitionRef},
	} {
		rendu := posteLeRapport(t, map[string]any{"job_id": jobID, "type": attendu.evenement, "progression_pct": cent})
		if rendu.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s sans ouverture : %d, attendu 422 — %s", attendu.evenement, rendu.Code, rendu.Body.String())
			continue
		}
		var refus ClusterErreur
		if err := json.Unmarshal(rendu.Body.Bytes(), &refus); err != nil {
			t.Fatal(err)
		}
		if refus.Code != attendu.code {
			t.Errorf("%s : code %q, attendu %q", attendu.evenement, refus.Code, attendu.code)
		}
	}
	if relu := jobRelu(t, jobID); relu.Etat != jobReserve {
		t.Errorf("le refus a bougé le job : %q", relu.Etat)
	}
	if n := len(executionsDuJob(jobID)); n != 0 {
		t.Errorf("le refus a écrit %d exécution(s) : rien ne devait être posé", n)
	}
}

// TestLaProgressionHorsEchelleEstRefusee : 140 % ne se range nulle part. Et le refus
// se prononce AVANT toute écriture — ni exécution, ni événement, ni état.
func TestLaProgressionHorsEchelleEstRefusee(t *testing.T) {
	testHome(t)
	jobID, _ := jobPlaceAuMagasin(t)
	posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementDemarre})

	for _, brute := range []int{-1, 101, 4000} {
		rendu := posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementProgres, "progression_pct": brute})
		if rendu.Code != http.StatusUnprocessableEntity {
			t.Errorf("progression %d : %d, attendu 422 — %s", brute, rendu.Code, rendu.Body.String())
			continue
		}
		var refus ClusterErreur
		if err := json.Unmarshal(rendu.Body.Bytes(), &refus); err != nil {
			t.Fatal(err)
		}
		if refus.Code != codeRapportProgressionRef {
			t.Errorf("progression %d : code %q, attendu %q", brute, refus.Code, codeRapportProgressionRef)
		}
		if refus.Champ != "progression_pct" {
			t.Errorf("progression %d : le refus nomme le champ %q, attendu progression_pct", brute, refus.Champ)
		}
	}
	if relu := jobRelu(t, jobID); relu.Etat != jobEnCours {
		t.Errorf("le job a bougé sur un refus : %q, attendu %q", relu.Etat, jobEnCours)
	}
	for _, ex := range executionsDuJob(jobID) {
		if ex.ProgressionPct != nil {
			t.Errorf("une progression refusée s'est gravée : %v", *ex.ProgressionPct)
		}
	}
}

// TestLeStartedRejoueNeDeuxiemePas : cahier l.617 « duplication de requêtes ». Deux
// job.started laissent UNE exécution, au même identifiant, sans second événement.
func TestLeStartedRejoueNeDeuxiemePas(t *testing.T) {
	testHome(t)
	jobID, _ := jobPlaceAuMagasin(t)

	premier := posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementDemarre})
	var rep1 map[string]any
	if err := json.Unmarshal(premier.Body.Bytes(), &rep1); err != nil {
		t.Fatal(err)
	}
	eid, _ := rep1["execution_id"].(string)

	second := posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementDemarre})
	if second.Code != http.StatusOK {
		t.Fatalf("le deuxième job.started est refusé (%d) : un agent qui répète sa propre annonce serait puni — %s", second.Code, second.Body.String())
	}
	var rep2 map[string]any
	if err := json.Unmarshal(second.Body.Bytes(), &rep2); err != nil {
		t.Fatal(err)
	}
	if rep2["execution_id"] != eid {
		t.Errorf("le deuxième started annonce %v, attendu la même exécution %q", rep2["execution_id"], eid)
	}
	if n := len(executionsDuJob(jobID)); n != 1 {
		t.Errorf("%d exécutions après deux job.started, attendu 1 : l'ouverture n'est pas idempotente", n)
	}
	nb := 0
	for _, ev := range evenementsDuJob(jobID) {
		if ev.Type == evenementDemarre {
			nb++
		}
	}
	if nb != 1 {
		t.Errorf("%d événements job.started écrits, attendu 1 : l'historique se dupliquerait", nb)
	}
}

// TestLeResultatRecuDeuxFoisEstRefuse : cahier l.622. La table du contrat ferme
// réussi → tout ; un second completed ne réécrit donc pas le résultat.
func TestLeResultatRecuDeuxFoisEstRefuse(t *testing.T) {
	testHome(t)
	jobID, _ := jobPlaceAuMagasin(t)
	posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementDemarre})
	premier := posteLeRapport(t, map[string]any{
		"job_id":   jobID,
		"type":     evenementAcheve,
		"resultat": map[string]any{"version": "le premier rendu"},
	})
	if premier.Code != http.StatusOK {
		t.Fatalf("job.completed : %d — %s", premier.Code, premier.Body.String())
	}

	second := posteLeRapport(t, map[string]any{
		"job_id":   jobID,
		"type":     evenementAcheve,
		"resultat": map[string]any{"version": "le second rendu"},
	})
	if second.Code != http.StatusUnprocessableEntity {
		t.Fatalf("second completed : %d, attendu 422 — %s", second.Code, second.Body.String())
	}
	var refus ClusterErreur
	if err := json.Unmarshal(second.Body.Bytes(), &refus); err != nil {
		t.Fatal(err)
	}
	if refus.Code != codeJobTransitionRef {
		t.Errorf("code %q, attendu %q", refus.Code, codeJobTransitionRef)
	}
	j := jobRelu(t, jobID)
	if j.Resultat == nil {
		t.Fatal("le refus a effacé le résultat du premier rendu")
	}
	if relu, _ := j.Resultat["version"].(string); relu != "le premier rendu" {
		t.Errorf("le résultat est %q : un rendu reçu deux fois l'a écrasé", relu)
	}
}

// TestLaRelanceSeJugeSelonLaNature : cahier l.625, « ne relance pas aveuglément une
// tâche dont le résultat est incertain ». Un échec QUI NOMME son erreur a un résultat
// connu : le plafond d'essais tranche seul. Un échec MUET est incertain : pour un
// travail à effets, la relance est refusée, et le motif se lit.
func TestLaRelanceSeJugeSelonLaNature(t *testing.T) {
	t.Run("echec_nomme_relativise_l_incertitude", func(t *testing.T) {
		testHome(t)
		jobID, _ := jobPlaceAuMagasin(t)
		posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementDemarre})
		rendu := posteLeRapport(t, map[string]any{
			"job_id": jobID,
			"type":   evenementEchec,
			"erreur": map[string]any{"code": "carte_sans_place", "message": "la carte était pleine"},
		})
		if rendu.Code != http.StatusOK {
			t.Fatalf("job.failed : %d — %s", rendu.Code, rendu.Body.String())
		}
		var rep map[string]any
		if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
			t.Fatal(err)
		}
		if rep[cleRenduRapportIncertain] != false {
			t.Errorf("resultat_incertain = %v, attendu false : l'erreur est nommée, le résultat est connu", rep[cleRenduRapportIncertain])
		}
		if rep[cleRenduRapportRelance] != true {
			t.Errorf("relance_autorisee = %v, attendu true : nature effets, tentative 1, plafond 1", rep[cleRenduRapportRelance])
		}
	})

	t.Run("echec_muet_refuse_la_relance_d_un_travail_a_effets", func(t *testing.T) {
		testHome(t)
		jobID, _ := jobPlaceAuMagasin(t)
		posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementDemarre})
		rendu := posteLeRapport(t, map[string]any{"job_id": jobID, "type": evenementEchec})
		if rendu.Code != http.StatusOK {
			t.Fatalf("job.failed muet : %d — %s", rendu.Code, rendu.Body.String())
		}
		var rep map[string]any
		if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
			t.Fatal(err)
		}
		if rep[cleRenduRapportIncertain] != true {
			t.Errorf("resultat_incertain = %v, attendu true", rep[cleRenduRapportIncertain])
		}
		if rep[cleRenduRapportRelance] != false {
			t.Errorf("relance_autorisee = %v, attendu false", rep[cleRenduRapportRelance])
		}
		motif, _ := rep[cleRenduMotif].(string)
		if !strings.Contains(motif, natureEffets) {
			t.Errorf("le motif ne nomme pas la nature du travail : %q", motif)
		}
	})
}

// TestLeJobInconnuRend404 : la route ne peut pas inventer un job.
func TestLeJobInconnuRend404(t *testing.T) {
	testHome(t)
	rendu := posteLeRapport(t, map[string]any{"job_id": "job-qui-n-existe-pas", "type": evenementDemarre})
	if rendu.Code != http.StatusNotFound {
		t.Fatalf("%d, attendu 404 — %s", rendu.Code, rendu.Body.String())
	}
	var refus ClusterErreur
	if err := json.Unmarshal(rendu.Body.Bytes(), &refus); err != nil {
		t.Fatal(err)
	}
	if refus.Code != cleRefusJobInconnu {
		t.Errorf("code %q, attendu %q", refus.Code, cleRefusJobInconnu)
	}
}

// TestLaMethodeRefuseeRend405 : un compte rendu se dépose, il ne se lit pas par POST.
func TestLaMethodeRefuseeRend405(t *testing.T) {
	testHome(t)
	rendu := httptest.NewRecorder()
	requete := httptest.NewRequest(http.MethodGet, cheminDuRapportDuCluster, nil)
	handleClusterRapport(rendu, requete)
	if rendu.Code != http.StatusMethodNotAllowed {
		t.Fatalf("%d, attendu 405", rendu.Code)
	}
}

// TestLeCorpsIllisibleRend400 : la porte ne dévore pas n'importe quoi.
func TestLeCorpsIllisibleRend400(t *testing.T) {
	testHome(t)
	rendu := httptest.NewRecorder()
	requete := httptest.NewRequest(http.MethodPost, cheminDuRapportDuCluster, strings.NewReader("{ pas du json"))
	requete.Header.Set("Content-Type", "application/json")
	handleClusterRapport(rendu, requete)
	if rendu.Code != http.StatusBadRequest {
		t.Fatalf("%d, attendu 400 — %s", rendu.Code, rendu.Body.String())
	}
	var refus ClusterErreur
	if err := json.Unmarshal(rendu.Body.Bytes(), &refus); err != nil {
		t.Fatal(err)
	}
	if refus.Code != cleRefusCorpsIllisible {
		t.Errorf("code %q, attendu %q", refus.Code, cleRefusCorpsIllisible)
	}
}

// TestLaRouteDuRapportNeFuitPas : le compte rendu passe par clusterSansSecrets comme
// les autres cartes du cluster.
func TestLaRouteDuRapportNeFuitPas(t *testing.T) {
	testHome(t)
	jobID, _ := jobPlaceAuMagasin(t)
	rendu := posteLeRapport(t, map[string]any{
		"job_id":   jobID,
		"type":     evenementDemarre,
		"message":  "la clé sk-ajean-0123456789abcdef0123456789abcdef n'a rien à faire ici",
		"resultat": map[string]any{"cle_api": "sk-ajean-fedcba9876543210fedcba9876543210"},
	})
	if rendu.Code != http.StatusOK {
		t.Fatalf("%d — %s", rendu.Code, rendu.Body.String())
	}
	if n := strings.Count(rendu.Body.String(), "sk-"); n != 0 {
		t.Errorf("%d fois « sk- » dans la réponse, attendu 0 : %s", n, rendu.Body.String())
	}
}

// TestLesQuatreEvenementsDuRapportSontCeuxDuCahier : la liste du geste se confronte
// au contrat (l.607-610), pas à mon souvenir.
func TestLesQuatreEvenementsDuRapportSontCeuxDuCahier(t *testing.T) {
	attendus := []string{evenementDemarre, evenementProgres, evenementAcheve, evenementEchec}
	if len(evenementsDuRapport) != len(attendus) {
		t.Fatalf("%d événements acceptés, attendu %d", len(evenementsDuRapport), len(attendus))
	}
	for _, attendu := range attendus {
		if !evenementDuRapportAccepte(attendu) {
			t.Errorf("%q n'est pas accepté, attendu qu'il le soit", attendu)
		}
	}
}
