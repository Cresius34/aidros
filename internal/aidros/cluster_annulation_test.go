package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// cluster_annulation_geste.go — MISSION 06, l'événement que rien n'émettait. Le
// cahier, l.611, écrit « job.cancelled » parmi les neuf à historiser, et l.586
// « les affecter ». Mesuré le 12/12 : jobAnnule et evenementAnnule étaient
// déclarés, mappés, listés — et appelés par les seuls tests. Aucun geste
// d'annulation n'existait : un job lancé ne pouvait ni s'arrêter, ni rendre son
// bail. Ces filets jouent l'arrêt. La table d'URL est celle du dépôt, déjà nommée
// par cluster_job_route_test.go — je la réutilise, je ne la redéclare pas.

func annoneLeJob(t *testing.T, jobID string) {
	t.Helper()
	if e := ecrireLeJob(jobDeTest(jobID, "ranger")); e != nil {
		t.Fatalf("annoncer %s : %s", jobID, e.Code)
	}
	if e := enregistrerLEvenement(JobEvent{
		SchemaVersion: schemaVersion,
		JobID:         jobID,
		Type:          evenementAccepte,
		Emetteur:      emetteurReception,
	}); e != nil {
		t.Fatalf("historiser l'annonce : %s", e.Code)
	}
	if e := enregistrerLEvenement(JobEvent{
		SchemaVersion: schemaVersion,
		JobID:         jobID,
		Type:          evenementEnFile,
		Emetteur:      emetteurReception,
	}); e != nil {
		t.Fatalf("historiser la mise en file : %s", e.Code)
	}
}

func annuleParLaRoute(t *testing.T, query string) *httptest.ResponseRecorder {
	t.Helper()
	rendu := httptest.NewRecorder()
	requete := httptest.NewRequest(http.MethodPost, cheminDesJobsDuCluster+query, nil)
	handleClusterJobs(rendu, requete)
	return rendu
}

func renduJSON(t *testing.T, rendu *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var carte map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &carte); err != nil {
		t.Fatalf("la route ne rend pas du JSON : %v — %s", err, rendu.Body.String())
	}
	return carte
}

func evenementsRelus(t *testing.T, jobID string) []JobEvent {
	t.Helper()
	return evenementsDuJob(jobID)
}

func compteLesEvenements(t *testing.T, jobID, typeCherche string) int {
	t.Helper()
	n := 0
	for _, ev := range evenementsRelus(t, jobID) {
		if ev.Type == typeCherche {
			n++
		}
	}
	return n
}

// consigneLExecutionDuRapport : l'exécution s'ouvre par la porte réelle, un
// job.started annoncé par l'agent. Je ne pose pas l'objet au magasin à la main :
// la voie qui rend est le geste du rapport.
func consigneLExecutionDuRapport(jobID, noeud, reservationID string) (JobExecution, *ClusterErreur) {
	brut, err := json.Marshal(map[string]any{
		"job_id":  jobID,
		"type":    evenementDemarre,
		"node_id": noeud,
		"message": "l agent a demarre",
	})
	if err != nil {
		return JobExecution{}, &ClusterErreur{Code: "corps_illisible", Recu: err.Error(), Remediable: false}
	}
	rendu := httptest.NewRecorder()
	requete := httptest.NewRequest(http.MethodPost, cheminDuRapportDuCluster, strings.NewReader(string(brut)))
	requete.Header.Set("Content-Type", "application/json")
	handleClusterRapport(rendu, requete)
	if rendu.Code != http.StatusOK {
		return JobExecution{}, &ClusterErreur{Code: "rapport_refuse", Recu: rendu.Body.String(), Attendu: "200", Remediable: true}
	}
	var carte map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &carte); err != nil {
		return JobExecution{}, &ClusterErreur{Code: "corps_illisible", Recu: rendu.Body.String(), Remediable: false}
	}
	brutRelu, err := json.Marshal(carte["execution"])
	if err != nil {
		return JobExecution{}, &ClusterErreur{Code: "corps_illisible", Recu: err.Error(), Remediable: false}
	}
	var ex JobExecution
	if err := json.Unmarshal(brutRelu, &ex); err != nil {
		return JobExecution{}, &ClusterErreur{Code: "corps_illisible", Recu: string(brutRelu), Remediable: false}
	}
	return ex, nil
}

// posteLeRapportDuJob : la progression et la clôture passent aussi par la porte
// réelle, pour qu'un filet ne se construise pas un état que la route refuserait.
func posteLeRapportDuJob(t *testing.T, jobID, typeEvenement string, progression int) (map[string]any, *ClusterErreur) {
	t.Helper()
	corps := map[string]any{
		"job_id":          jobID,
		"type":            typeEvenement,
		"progression_pct": progression,
		"message":         "l agent rend son du",
	}
	rendu := posteLeRapport(t, corps)
	if rendu.Code != http.StatusOK {
		return nil, &ClusterErreur{Code: "rapport_refuse", Recu: rendu.Body.String(), Attendu: "200", Remediable: true}
	}
	var carte map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &carte); err != nil {
		return nil, &ClusterErreur{Code: "corps_illisible", Recu: rendu.Body.String(), Remediable: false}
	}
	return carte, nil
}

func TestLAnnulationEteintUnJobEnFile(t *testing.T) {
	testHome(t)
	annoneLeJob(t, "job-eteint")

	resultat, e := annulerLeJob("job-eteint", "julien a changé d'avis")
	if e != nil {
		t.Fatalf("annuler un job en file : %s — %s", e.Code, e.Message)
	}
	if resultat.Job.Etat != jobAnnule {
		t.Errorf("le job ressort %q, attendu %q", resultat.Job.Etat, jobAnnule)
	}
	if relu := jobRelu(t, "job-eteint"); relu.Etat != jobAnnule {
		t.Errorf("relu au magasin il est %q, attendu %q : l'arrêt n'est pas gravé", relu.Etat, jobAnnule)
	}
	if relu := jobRelu(t, "job-eteint"); relu.MisAJourLe == "" {
		t.Error("l'arrêt ne date pas le job : rien ne dit quand il est mort")
	}

	ecrites := compteLesEvenements(t, "job-eteint", evenementAnnule)
	if ecrites != 1 {
		t.Fatalf("%d événements %q dans l'historique, attendu 1 (cahier l.601 : chaque transition est historisée)", ecrites, evenementAnnule)
	}
	for _, ev := range evenementsRelus(t, "job-eteint") {
		if ev.Type != evenementAnnule {
			continue
		}
		if ev.Emetteur != emetteurAnnulation {
			t.Errorf("l'arrêt vient de %q, attendu %q", ev.Emetteur, emetteurAnnulation)
		}
		if ev.Message != "julien a changé d'avis" {
			t.Errorf("le motif ne traverse pas l'historique : %q", ev.Message)
		}
	}
}

func TestLAnnulationFermeLExecutionOuverte(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "atelier-riche", []*int{intPtr(12000)}, intPtr(5))
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	res, e := placeLeJob(jobID)
	if e != nil {
		t.Fatalf("placer le job : %s", e.Code)
	}

	ouverte, e := consigneLExecutionDuRapport(jobID, res.Reservation.NodeID, res.Reservation.ReservationID)
	if e != nil {
		t.Fatalf("ouvrir l'exécution : %s", e.Code)
	}

	resultat, e := annulerLeJob(jobID, "la carte me manquait")
	if e != nil {
		t.Fatalf("annuler un job qui court : %s — %s", e.Code, e.Message)
	}
	if !resultat.ExecutionClose {
		t.Error("l'exécution ouverte n'est pas fermée : elle resterait « en cours » sur un job mort")
	}

	ex := executionRelue(t, jobID, ouverte.ExecutionID)
	if ex.Etat != jobAnnule {
		t.Errorf("l'exécution est %q, attendu %q", ex.Etat, jobAnnule)
	}
	if ex.Fin == "" {
		t.Error("l'exécution fermée ne porte pas son heure de fin")
	}
	if ex.Erreur == nil {
		t.Fatal("l'exécution annulée ne dit pas pourquoi : un échec muet ne se relance pas à l'aveugle")
	}
	if ex.Erreur.Code != cleCodeJobAnnule {
		t.Errorf("l'exécution annulée rend %q, attendu %q", ex.Erreur.Code, cleCodeJobAnnule)
	}
	if ex.Erreur.Message != "la carte me manquait" {
		t.Errorf("le motif ne descend pas jusqu'à l'exécution : %q", ex.Erreur.Message)
	}
	if ex.Resultat != nil {
		t.Error("une exécution annulée rend un résultat : elle ne l'a pas produit")
	}
}

func TestLAnnulationLeveLeBailDuJob(t *testing.T) {
	testHome(t)
	annoneLeJob(t, "job-a-bail")
	rid := reservationPosee(t, "job-a-bail", "riche", "carte-0", jobReserve, 300)

	resultat, e := annulerLeJob("job-a-bail", "")
	if e != nil {
		t.Fatalf("annuler un job réservé : %s — %s", e.Code, e.Message)
	}
	if !resultat.BailLeve {
		t.Fatal("le bail n'est pas levé : la VRAM resterait réservée sur un job mort")
	}
	if resultat.ReservationID != rid {
		t.Errorf("l'arrêt nomme le bail %q, attendu %q", resultat.ReservationID, rid)
	}
	if _, vu := reservationConservee(rid); vu {
		t.Error("le bail se relit encore au magasin après l'arrêt")
	}

	for _, ev := range evenementsRelus(t, "job-a-bail") {
		if ev.Type != evenementAnnule {
			continue
		}
		if ev.Donnees[cleDonneeReservationID] != rid {
			t.Errorf("l'historique de l'arrêt ne nomme pas le bail levé : %v", ev.Donnees)
		}
	}
}

func TestUnJobTermineNePeutPasEtreAnnule(t *testing.T) {
	testHome(t)
	for _, etat := range []string{jobReussi, jobEchoue, jobAnnule, jobPerdu} {
		jobID := "job-fini-" + etat
		j := jobDeTest(jobID, "ranger")
		j.Etat = etat
		if e := ecrireLeJob(j); e != nil {
			t.Fatalf("poser %s : %s", jobID, e.Code)
		}

		_, e := annulerLeJob(jobID, "trop tard")
		if e == nil {
			t.Errorf("annuler un job %s est passé : il ne reste rien à arrêter", etat)
			continue
		}
		if e.Code != cleRefusJobDejaTermine {
			t.Errorf("annuler un job %s refusé sous %q, attendu %q", etat, e.Code, cleRefusJobDejaTermine)
		}
		if e.Champ != "etat" {
			t.Errorf("le refus ne nomme pas son champ : %q", e.Champ)
		}
		if codeHTTPDuRefusDuJob(e) != http.StatusUnprocessableEntity {
			t.Errorf("un job %s rendu en %d, attendu 422", etat, codeHTTPDuRefusDuJob(e))
		}
		if relu := jobRelu(t, jobID); relu.Etat != etat {
			t.Errorf("le refus a bougé le job : %q, attendu %q", relu.Etat, etat)
		}
		if n := compteLesEvenements(t, jobID, evenementAnnule); n != 0 {
			t.Errorf("un job %s refusé a tout de même écrit %d événement(s) %q", etat, n, evenementAnnule)
		}
	}
}

func TestLAnnulationNEcritRienSurUnJobInconnu(t *testing.T) {
	testHome(t)
	annoneLeJob(t, "job-voisin")

	_, e := annulerLeJob("job-qui-nexiste-pas", "")
	if e == nil {
		t.Fatal("annuler un job absent du magasin est passé")
	}
	if e.Code != cleRefusJobInconnu {
		t.Errorf("refusé sous %q, attendu %q", e.Code, cleRefusJobInconnu)
	}
	if codeHTTPDuRefusDuJob(e) != http.StatusNotFound {
		t.Errorf("un job inconnu rendu en %d, attendu 404", codeHTTPDuRefusDuJob(e))
	}
	if n := compteLesEvenements(t, "job-voisin", evenementAnnule); n != 0 {
		t.Errorf("l'arrêt d'un absent a écrit %d événement(s) sur un autre job", n)
	}
}

func TestAnnulerDeuxFoisNeLaisseQuUnSeulArret(t *testing.T) {
	testHome(t)
	annoneLeJob(t, "job-reannule")

	if _, e := annulerLeJob("job-reannule", "une première fois"); e != nil {
		t.Fatalf("première annulation : %s", e.Code)
	}
	_, e := annulerLeJob("job-reannule", "une seconde fois")
	if e == nil {
		t.Fatal("la seconde annulation est passée : le cahier l.622 veut un résultat reçu deux fois reconnu, pas doublé")
	}
	if e.Code != cleRefusJobDejaTermine {
		t.Errorf("seconde annulation sous %q, attendu %q", e.Code, cleRefusJobDejaTermine)
	}
	if n := compteLesEvenements(t, "job-reannule", evenementAnnule); n != 1 {
		t.Errorf("%d événements %q dans l'historique, attendu 1", n, evenementAnnule)
	}
	if n := compteLesEvenements(t, "job-reannule", evenementEnFile); n != 1 {
		t.Errorf("la seconde annulation a déplacé l'histoire : %d événements %q, attendu 1", n, evenementEnFile)
	}
}

func TestLArretNEffacePasCEtaitDejaEcrit(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "atelier-riche", []*int{intPtr(12000)}, intPtr(5))
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	res, e := placeLeJob(jobID)
	if e != nil {
		t.Fatalf("placer le job : %s", e.Code)
	}
	ouverte, e := consigneLExecutionDuRapport(jobID, res.Reservation.NodeID, res.Reservation.ReservationID)
	if e != nil {
		t.Fatalf("ouvrir l'exécution : %s", e.Code)
	}
	if _, e := posteLeRapportDuJob(t, jobID, evenementProgres, 40); e != nil {
		t.Fatalf("faire progresser : %s", e.Code)
	}

	if _, e := annulerLeJob(jobID, ""); e != nil {
		t.Fatalf("annuler : %s", e.Code)
	}

	ex := executionRelue(t, jobID, ouverte.ExecutionID)
	if ex.ProgressionPct == nil || *ex.ProgressionPct != 40 {
		t.Errorf("l'arrêt a effacé la progression connue : %v, attendu 40", ex.ProgressionPct)
	}
	if ex.Tentative == 0 {
		t.Error("l'arrêt a perdu le numéro de tentative")
	}
	if ex.NodeID != res.Reservation.NodeID {
		t.Errorf("l'arrêt a perdu la machine : %q", ex.NodeID)
	}
}

func TestLaRouteDesJobsGardeLArret(t *testing.T) {
	testHome(t)
	annoneLeJob(t, "job-route")

	rendu := annuleParLaRoute(t, "?annuler=job-route")
	if rendu.Code != http.StatusOK {
		t.Fatalf("la route a rendu %d : %s", rendu.Code, rendu.Body.String())
	}
	carte := renduJSON(t, rendu)
	if carte[cleRenduAnnule] != true {
		t.Errorf("la route ne confirme pas l'arrêt : %v", carte[cleRenduAnnule])
	}
	if relu := jobRelu(t, "job-route"); relu.Etat != jobAnnule {
		t.Errorf("après la route le job est %q, attendu %q", relu.Etat, jobAnnule)
	}
	if n := compteLesEvenements(t, "job-route", evenementAnnule); n != 1 {
		t.Errorf("%d événements %q écrits par la route, attendu 1", n, evenementAnnule)
	}
}

func TestLArretParLaRouteNommeSonMotif(t *testing.T) {
	testHome(t)
	annoneLeJob(t, "job-motif")

	rendu := annuleParLaRoute(t, "?annuler=job-motif&motif=j%27ai%20chang%C3%A9%20d%27avis")
	if rendu.Code != http.StatusOK {
		t.Fatalf("la route a rendu %d : %s", rendu.Code, rendu.Body.String())
	}
	for _, ev := range evenementsRelus(t, "job-motif") {
		if ev.Type != evenementAnnule {
			continue
		}
		if ev.Message != "j'ai changé d'avis" {
			t.Errorf("le motif n'arrive pas jusqu'à l'historique : %q", ev.Message)
		}
	}
}

func TestLArretRefuseUnJobInconnuParLaRoute(t *testing.T) {
	testHome(t)
	annoneLeJob(t, "job-present")

	rendu := annuleParLaRoute(t, "?annuler=job-absent")
	if rendu.Code != http.StatusNotFound {
		t.Fatalf("un arrêt sur un absent rendu %d, attendu 404 : %s", rendu.Code, rendu.Body.String())
	}
	if carte := renduJSON(t, rendu); carte["code"] != cleRefusJobInconnu {
		t.Errorf("le refus rend %v, attendu %q", carte["code"], cleRefusJobInconnu)
	}
	if n := compteLesEvenements(t, "job-present", evenementAnnule); n != 0 {
		t.Errorf("l'arrêt d'un absent a écrit %d événement(s) sur un job voisin", n)
	}
}

func TestLArretNEstPasConfonduAvecLaReception(t *testing.T) {
	testHome(t)
	annoneLeJob(t, "job-deux-voies")

	rendu := annuleParLaRoute(t, "?annuler=job-deux-voies")
	if rendu.Code != http.StatusOK {
		t.Fatalf("l'arrêt a rendu %d : %s", rendu.Code, rendu.Body.String())
	}
	carteArret := renduJSON(t, rendu)
	if carteArret[cleRenduAnnule] != true {
		t.Errorf("l'arrêt rend %v, attendu vrai", carteArret[cleRenduAnnule])
	}
	if carteArret["operation"] != nil {
		t.Error("l'arrêt se lit comme une réception : « operation » est la demande du job, pas l'ordre du Hub")
	}

	renduReception := annuleParLaRoute(t, "")
	if renduReception.Code != http.StatusBadRequest {
		t.Errorf("un POST sans corps rendu %d, attendu 400 : la réception veut un corps à lire", renduReception.Code)
	}
	if carte := renduJSON(t, renduReception); carte["code"] != cleRefusCorpsIllisible {
		t.Errorf("le refus rend %v, attendu %q : la réception exige une opération à lire", carte["code"], cleRefusCorpsIllisible)
	}
	if n := compteLesEvenements(t, "job-deux-voies", evenementAnnule); n != 1 {
		t.Errorf("%d arrêts après les deux voies, attendu 1", n)
	}
}

func TestLArretANomProduteurEtNonUnSeulTest(t *testing.T) {
	brut, err := os.ReadFile("cluster_job_route.go")
	if err != nil {
		t.Fatalf("la route des jobs est illisible : %v", err)
	}
	appels := 0
	for _, ligne := range strings.Split(string(brut), "\n") {
		ligne = strings.TrimSpace(strings.ReplaceAll(ligne, "\r", ""))
		if strings.HasPrefix(ligne, "//") {
			continue
		}
		if strings.Contains(ligne, "annulerLeJob(") {
			appels++
		}
	}
	if appels == 0 {
		t.Error("aucun appel de annulerLeJob dans cluster_job_route.go : l'arrêt est du code mort, le magasin ne peut rien annuler")
	}

	table, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("la table de routage est illisible : %v", err)
	}
	declare := false
	for _, ligne := range strings.Split(string(table), "\n") {
		ligne = strings.TrimSpace(strings.ReplaceAll(ligne, "\r", ""))
		if strings.HasPrefix(ligne, "//") {
			continue
		}
		if strings.Contains(ligne, `api("/api/cluster/jobs", handleClusterJobs)`) {
			declare = true
		}
	}
	if !declare {
		t.Error("la route des jobs n'est pas déclarée dans web_server.go : ni réception ni arrêt ne sont joignables")
	}
}
