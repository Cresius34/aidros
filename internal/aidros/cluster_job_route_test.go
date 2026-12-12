package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// cluster_job_route.go — MISSION 06, le premier maillon. Le cahier, l.582-585 :
// « recevoir les demandes ; les valider ; les enregistrer ; les mettre en file ».
// Avant cette tranche, le magasin avait quatre écriveurs et AUCUN poseur :
// jobNeuf n'était appelé par aucun fichier de production, d'où « baux_total: 0 »
// et « taches_du_magasin.total: 0 » mesurés sur le service.

// Les filets du magasin nomment l'URL de la route : un filet qui fabrique une
// requête sur un chemin deviné ne prouve rien. La table de routage, elle, est
// relue par TestLaRouteDesJobsEstDeclareeEtGardee.
const cheminDesJobsDuCluster = "/api/cluster/jobs"

func posteLaDemande(t *testing.T, corps string) *httptest.ResponseRecorder {
	t.Helper()
	rendu := httptest.NewRecorder()
	requete := httptest.NewRequest(http.MethodPost, cheminDesJobsDuCluster, strings.NewReader(corps))
	requete.Header.Set("Content-Type", "application/json")
	handleClusterJobs(rendu, requete)
	return rendu
}

// jobRecuParLaRoute : la voie réelle, un POST, et l'identifiant relu dans la
// réponse — pas un identifiant que la fixture s'invente.
func jobRecuParLaRoute(t *testing.T, operation, idempotence, requete string) string {
	t.Helper()
	corps, err := json.Marshal(map[string]any{
		cleCorpsOperation:   operation,
		cleCorpsIdempotence: idempotence,
		"request_id":        requete,
	})
	if err != nil {
		t.Fatal(err)
	}
	rendu := posteLaDemande(t, string(corps))
	if rendu.Code != http.StatusCreated {
		t.Fatalf("POST %s : %d, attendu 201 — %s", operation, rendu.Code, rendu.Body.String())
	}
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatalf("la réponse du POST est illisible : %v", err)
	}
	carte, estCarte := rep[cleRenduJob].(map[string]any)
	if !estCarte {
		t.Fatalf("le POST ne rend pas sa carte de job : %v", rep)
	}
	id, estChaine := carte["job_id"].(string)
	if !estChaine || strings.TrimSpace(id) == "" {
		t.Fatalf("le POST ne rend aucun job_id : %v", carte)
	}
	return id
}

// TestJobNeufAUnAppelantDeProduction ferme le trou mesuré le 8/12 et le 12/12 :
// le poseur de l'état neuf n'était appelé par aucune production, donc le magasin
// restait vide et le tri de la priorité n'avait rien à ranger.
func TestJobNeufAUnAppelantDeProduction(t *testing.T) {
	source, err := os.ReadFile("cluster_job_route.go")
	if err != nil {
		t.Fatalf("la porte d'entrée du magasin est illisible : %v", err)
	}
	if !strings.Contains(string(source), "jobNeuf(operation") {
		t.Fatal("la route du magasin n'appelle pas jobNeuf : l'état « accepté » n'arriverait jamais au magasin, et les quatre écriveurs ne mettraient à jour que du vent")
	}
}

func TestLaRouteDesJobsEstDeclareeEtGardee(t *testing.T) {
	source, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("la table de routage est illisible : %v", err)
	}
	trouvable := false
	for _, l := range strings.Split(string(source), "\n") {
		if strings.Contains(l, `api("/api/cluster/jobs"`) {
			trouvable = true
			if !strings.Contains(l, "handleClusterJobs") {
				t.Errorf("la route /api/cluster/jobs ne pointe pas sur handleClusterJobs : %s", strings.TrimSpace(l))
			}
		}
	}
	if !trouvable {
		t.Fatal(`/api/cluster/jobs n'est pas déclarée par api() : la réception des demandes serait du code mort`)
	}
}

// TestLeDepotDuneDemandeECritLesDeuxEvenements : le cahier, l.601 « chaque
// transition doit être historisée ». Déposer une demande est DEUX transitions
// (acceptée, puis mise en file) : deux événements, pas un.
func TestLeDepotDuneDemandeECritLesDeuxEvenements(t *testing.T) {
	testHome(t)
	id := jobRecuParLaRoute(t, "agent.relever_ressources", "idem-unique-1", "req-unique-1")

	j, vu := jobDuMagasin(id)
	if !vu {
		t.Fatal("le job que le POST vient d'accepter ne se relit pas au magasin")
	}
	if j.Etat != jobEnFile {
		t.Errorf("le job déposé reste à %q, attendu %q : sans ce passage, l'allocation le refuse (elle n'accepte que « en file »)", j.Etat, jobEnFile)
	}

	evenements := evenementsDuJob(id)
	if len(evenements) != 2 {
		t.Fatalf("%d événements écrits, attendu 2 : %v", len(evenements), evenements)
	}
	if evenements[0].Type != evenementAccepte || evenements[1].Type != evenementEnFile {
		t.Errorf("les événements sont %q puis %q, attendu %q puis %q", evenements[0].Type, evenements[1].Type, evenementAccepte, evenementEnFile)
	}
	for _, ev := range evenements {
		if ev.Emetteur != emetteurReception {
			t.Errorf("l'événement %q porte l'émetteur %q, attendu %q", ev.Type, ev.Emetteur, emetteurReception)
		}
	}
}

// nomsDesEvenements rend l'ordre constaté, lisible dans le message du filet :
// un ordre tiré ne se diagnostique pas avec un seul nom.
func nomsDesEvenements(evenements []JobEvent) []string {
	noms := make([]string, 0, len(evenements))
	for _, ev := range evenements {
		noms = append(noms, ev.Type)
	}
	return noms
}

// TestDeuxEvenementsDuneMemeSecondeSeRelisentDansLOrdreDuCahier : la cause, mesurée
// le 12/12 — « job.queued » puis « job.accepted », puis l'inverse, au gré des
// passes. Les deux événements tombaient dans la MÊME seconde (RFC3339, seconde
// près) et le départage se faisait sur l'EventID, qui porte six octets de HASARD :
// l'historique se relit donc dans un ordre tiré. Le rang vient de la liste du
// cahier (l.604-612), pas de l'horloge ni du tirage. Écrit dans le désordre.
func TestDeuxEvenementsDuneMemeSecondeSeRelisentDansLOrdreDuCahier(t *testing.T) {
	testHome(t)
	if e := enregistrerLEvenement(JobEvent{
		SchemaVersion: schemaVersion, JobID: "job-seconde", Type: evenementEnFile,
		Emetteur: emetteurReception, Date: "2026-12-12T03:00:00Z",
	}); e != nil {
		t.Fatal(e.Code)
	}
	if e := enregistrerLEvenement(JobEvent{
		SchemaVersion: schemaVersion, JobID: "job-seconde", Type: evenementAccepte,
		Emetteur: emetteurReception, Date: "2026-12-12T03:00:00Z",
	}); e != nil {
		t.Fatal(e.Code)
	}

	histoire := evenementsDuJob("job-seconde")
	if len(histoire) != 2 {
		t.Fatalf("%d événements, attendu 2", len(histoire))
	}
	attendu := []string{evenementAccepte, evenementEnFile}
	for i, nom := range attendu {
		if histoire[i].Type != nom {
			t.Errorf("événement %d : %q, attendu %q — l'historique d'une même seconde se relit dans un ordre tiré", i, histoire[i].Type, nom)
		}
	}
	if histoire[0].Date != histoire[1].Date {
		t.Errorf("les deux événements ne portent pas la même date : %q / %q", histoire[0].Date, histoire[1].Date)
	}

	// Un événement que la liste fermée n'admet pas ne doit pas se glisser devant
	// les autres au seul hasard de son nom : il se range après, toujours.
	if e := enregistrerLEvenement(JobEvent{
		SchemaVersion: schemaVersion, JobID: "job-hors-liste", Type: evenementAccepte,
		Emetteur: emetteurReception, Date: "2026-12-12T03:00:00Z",
	}); e != nil {
		t.Fatal(e.Code)
	}
	if e := putJSON(bkEvenements, cleDeLEvenement("zz-hors-liste"), JobEvent{
		SchemaVersion: schemaVersion, EventID: "zz-hors-liste", JobID: "job-hors-liste",
		Type: "job.saute", Emetteur: emetteurReception, Date: "2026-12-12T03:00:00Z",
	}); e != nil {
		t.Fatal(e)
	}
	horsListe := evenementsDuJob("job-hors-liste")
	if len(horsListe) != 2 {
		t.Fatalf("%d événements pour le job hors liste, attendu 2 : %v", len(horsListe), nomsDesEvenements(horsListe))
	}
	if horsListe[1].Type != "job.saute" {
		t.Errorf("un événement hors liste se range %v : le rang du cahier ne le tient pas après les autres", nomsDesEvenements(horsListe))
	}
}

// TestLeDepartageNEstPasLeHasardDeLIdentifiant : la même cause, jugée SANS
// hasard. Les deux événements portent la même date et des identifiants FIGÉS,
// posés dans l'ordre qui faisait mentir l'historique : « job.accepted » porte le
// plus grand, « job.queued » le plus petit. Un tri qui départage sur
// l'identifiant rend « queued » avant « accepted » — il rougit. Un tri qui suit le
// rang du cahier rend « accepted » d'abord — il verdit. Déterministe dans les
// deux états, contrairement au tirage réel ci-dessus.
func TestLeDepartageNEstPasLeHasardDeLIdentifiant(t *testing.T) {
	testHome(t)
	posezLEvenementBrut(t, "ev-zzz-accepte", "job-departage", evenementAccepte)
	posezLEvenementBrut(t, "ev-aaa-enfile", "job-departage", evenementEnFile)

	histoire := evenementsDuJob("job-departage")
	if len(histoire) != 2 {
		t.Fatalf("%d événements, attendu 2", len(histoire))
	}
	attendu := []string{evenementAccepte, evenementEnFile}
	for i, nom := range attendu {
		if histoire[i].Type != nom {
			t.Errorf("événement %d : %q, attendu %q — l'historique est rangé par le nom de l'identifiant, un tirage : %v", i, histoire[i].Type, nom, nomsDesEvenements(histoire))
		}
	}
}

func posezLEvenementBrut(t *testing.T, idEvenement, jobID, typeEvenement string) {
	t.Helper()
	if e := putJSON(bkEvenements, cleDeLEvenement(idEvenement), JobEvent{
		SchemaVersion: schemaVersion, EventID: idEvenement, JobID: jobID,
		Type: typeEvenement, Emetteur: emetteurReception, Date: "2026-12-12T03:00:00Z",
	}); e != nil {
		t.Fatal(e)
	}
}

// TestLeRangDesNeufEvenementsSuitLeCahier : la liste du cahier (l.604-612) est
// l'ordre du cycle de vie. Le rang qui départage l'historique doit être le sien,
// recopié ici à la main pour que le filet ne se valide pas en lisant le code.
func TestLeRangDesNeufEvenementsSuitLeCahier(t *testing.T) {
	ordreDuCahier := []string{
		"job.accepted", "job.queued", "job.reserved", "job.started", "job.progress",
		"job.completed", "job.failed", "job.cancelled", "job.lost",
	}
	for attendu, nom := range ordreDuCahier {
		if recu := rangDeLEvenement(nom); recu != attendu {
			t.Errorf("%q se range en %d, attendu %d : le rang suit l'ordre du cahier", nom, recu, attendu)
		}
	}
	if recu := rangDeLEvenement("job.de-reve"); recu != len(ordreDuCahier) {
		t.Errorf("un événement inconnu se range en %d, attendu %d", recu, len(ordreDuCahier))
	}
}

// TestLaDemandeRessembleCeQueLeRegistreAttend : le POST doit rendre un job que
// le geste d'allocation accepte. C'est la chaîne du cahier (recevoir → mettre en
// file → affecter) jugée d'un bout à l'autre, pas trois unités isolées.
func TestLaDemandeRessembleCeQueLeRegistreAttend(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "riche", []*int{intPtr(12000)}, nil)

	corps, err := json.Marshal(map[string]any{
		cleCorpsOperation: "tester",
		"requirements":    map[string]int{cleExigenceVramMib: 4096},
	})
	if err != nil {
		t.Fatal(err)
	}
	rendu := posteLaDemande(t, string(corps))
	if rendu.Code != http.StatusCreated {
		t.Fatalf("dépôt : %d, attendu 201 — %s", rendu.Code, rendu.Body.String())
	}
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	carte := rep[cleRenduJob].(map[string]any)
	id := carte["job_id"].(string)

	placement, e := placeLeJob(id)
	if e != nil {
		t.Fatalf("le job reçu n'est pas plaçable : %s — %s", e.Code, e.Message)
	}
	if placement.Reservation.VramReserveeMiB != 4096 {
		t.Errorf("la réservation porte %d Mio, attendu 4096 : l'exigence de la demande s'est perdue en route", placement.Reservation.VramReserveeMiB)
	}
}

// TestLaMemeDemandeNeRevientPasDeuxFoix : le cahier, l.617-618 « duplication de
// requêtes ; idempotence ». La deuxième arrivée doit dire « déjà connu » et ne
// rien ajouter au magasin — sinon une connexion perdue et rejouée double le travail.
func TestLaMemeDemandeNeRevientPasDeuxFoix(t *testing.T) {
	testHome(t)
	premier := jobRecuParLaRoute(t, "agent.relever_ressources", "idem-double", "req-double")

	second := posteLaDemande(t, `{"operation":"agent.relever_ressources","idempotency_key":"idem-double","request_id":"req-double"}`)
	if second.Code != http.StatusOK {
		t.Fatalf("le rejouement répond %d, attendu 200 : %s", second.Code, second.Body.String())
	}
	var rep map[string]any
	if err := json.Unmarshal(second.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if connu, _ := rep[cleRenduDejaConnu].(bool); !connu {
		t.Errorf("le rejouement ne se déclare pas « déjà connu » : %v", rep)
	}
	if carte, estCarte := rep[cleRenduJob].(map[string]any); !estCarte || carte["job_id"] != premier {
		t.Errorf("le rejouement rend un autre job : %v, attendu %s", rep[cleRenduJob], premier)
	}

	if total := len(listeDesJobsDuMagasin()); total != 1 {
		t.Errorf("%d jobs au magasin après deux dépôts de la même demande, attendu 1", total)
	}
}

// TestUneDemandeSansCleDidempotenceNEstPasFusionnee : deux demandes sans clé sont
// DEUX travaux. Le cahier (l.625) interdit de relancer à l'aveugle ; il interdit
// aussi de fondre deux demandes distinctes en une par une empreinte trop large.
func TestUneDemandeSansCleDidempotenceNEstPasFusionnee(t *testing.T) {
	testHome(t)
	premier := jobRecuParLaRoute(t, "agent.relever_ressources", "", "")
	second := jobRecuParLaRoute(t, "agent.relever_ressources", "", "")
	if premier == second {
		t.Fatal("deux demandes sans clé d'idempotence ont reçu le même identifiant : la deuxième est perdue")
	}
	if total := len(listeDesJobsDuMagasin()); total != 2 {
		t.Errorf("%d jobs, attendu 2", total)
	}
}

func TestLaRouteRefuseUneDemandeSansOperation(t *testing.T) {
	testHome(t)
	rendu := posteLaDemande(t, `{}`)
	if rendu.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST sans opération : %d, attendu 422 — %s", rendu.Code, rendu.Body.String())
	}
	var err ClusterErreur
	if e := json.Unmarshal(rendu.Body.Bytes(), &err); e != nil {
		t.Fatal(e)
	}
	if err.Code != cleRefusSansOperation {
		t.Errorf("code %q, attendu %q", err.Code, cleRefusSansOperation)
	}
	if !err.Remediable {
		t.Error("le refus n'est pas marqué remédiable : l'expéditeur ne saura pas qu'il peut corriger")
	}
}

func TestLaRouteRefuseUnCorpsIllisible(t *testing.T) {
	testHome(t)
	rendu := posteLaDemande(t, `ceci n'est pas du JSON`)
	if rendu.Code != http.StatusBadRequest {
		t.Errorf("corps illisible : %d, attendu 400", rendu.Code)
	}
}

func TestLaRouteRefuseUneMethodeQuiNeDeposeRien(t *testing.T) {
	testHome(t)
	rendu := httptest.NewRecorder()
	handleClusterJobs(rendu, httptest.NewRequest(http.MethodDelete, cheminDesJobsDuCluster, nil))
	if rendu.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE : %d, attendu 405", rendu.Code)
	}
}

// TestLaValidationDuMagasinJusquaLaRoute : un réglage refusé au magasin doit
// ressortir refusé à la route, dans le même code. Sans ce filet, la route
// pourrait accepter ce que le magasin interdit et écrire un job vicié.
func TestLaValidationDuMagasinJusquaLaRoute(t *testing.T) {
	testHome(t)
	rendu := posteLaDemande(t, `{"operation":"tester","priorite":-3}`)
	if rendu.Code != http.StatusUnprocessableEntity {
		t.Fatalf("priorité négative : %d, attendu 422 — %s", rendu.Code, rendu.Body.String())
	}
	var err ClusterErreur
	if e := json.Unmarshal(rendu.Body.Bytes(), &err); e != nil {
		t.Fatal(e)
	}
	if err.Code != codeJobReglageRefuse {
		t.Errorf("code %q, attendu %q", err.Code, codeJobReglageRefuse)
	}
	if total := len(listeDesJobsDuMagasin()); total != 0 {
		t.Errorf("%d jobs écrits malgré le refus, attendu 0", total)
	}
}

func TestLeRegimeInconnuRessortEn422ParLaRoute(t *testing.T) {
	testHome(t)
	rendu := posteLaDemande(t, `{"operation":"tester","target":{"regime":"regime-de-reve"}}`)
	if rendu.Code != http.StatusUnprocessableEntity {
		t.Fatalf("régime inconnu : %d, attendu 422 — %s", rendu.Code, rendu.Body.String())
	}
	var err ClusterErreur
	if e := json.Unmarshal(rendu.Body.Bytes(), &err); e != nil {
		t.Fatal(e)
	}
	if err.Code != codeRegimeInconnu {
		t.Errorf("code %q, attendu %q", err.Code, codeRegimeInconnu)
	}
}

// TestLaListeRangeLaPrioriteLaPlusHauteEnPremier : c'est le point que la mission
// 06 attendait. Le contrat de la mission 03 porte le champ « priorite » et le
// cahier (l.692) le met parmi les critères du Scheduler, mais AUCUN des deux
// n'écrit dans quel sens il se lit. Le sens est donc CHOISI ici — la plus haute
// valeur part en premier — et figé par ce filet, pour qu'il ne fluctue pas d'une
// lecture à l'autre.
func TestLaListeRangeLaPrioriteLaPlusHauteEnPremier(t *testing.T) {
	testHome(t)
	poseAuMagasin(t, "job-basse", 1, "2026-12-12T01:00:00Z")
	poseAuMagasin(t, "job-haute", 9, "2026-12-12T05:00:00Z")
	poseAuMagasin(t, "job-milieu", 5, "2026-12-12T03:00:00Z")

	rendu := httptest.NewRecorder()
	handleClusterJobs(rendu, httptest.NewRequest(http.MethodGet, cheminDesJobsDuCluster, nil))
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET liste : %d — %s", rendu.Code, rendu.Body.String())
	}
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	lignes, estListe := rep[cleRenduJobs].([]any)
	if !estListe || len(lignes) != 3 {
		t.Fatalf("la liste rend %v, attendu 3 lignes", rep[cleRenduJobs])
	}
	attendu := []string{"job-haute", "job-milieu", "job-basse"}
	for i, ligne := range lignes {
		carte, estCarte := ligne.(map[string]any)
		if !estCarte {
			t.Fatalf("la ligne %d n'est pas une carte : %v", i, ligne)
		}
		if carte["job_id"] != attendu[i] {
			t.Errorf("en %d : %v, attendu %s — la priorité ne range pas la liste", i, carte["job_id"], attendu[i])
		}
		if total, _ := carte[cleRenduPriorite].(float64); int(total) != 9-4*i {
			t.Errorf("en %d la priorité est %v, attendu %d", i, carte[cleRenduPriorite], 9-4*i)
		}
	}
	if n, _ := rep[cleRenduJobsTotal].(float64); int(n) != 3 {
		t.Errorf("jobs_total = %v, attendu 3", rep[cleRenduJobsTotal])
	}
}

// TestALegaliteDePrioriteLePlusAncienPasse : le dossier d'attente ne doit pas
// être un tirage au sort. À priorité égale, l'ordre d'arrivée décide.
func TestALegaliteDePrioriteLePlusAncienPasse(t *testing.T) {
	testHome(t)
	poseAuMagasin(t, "job-recent", 5, "2026-12-12T09:00:00Z")
	poseAuMagasin(t, "job-ancien", 5, "2026-12-12T02:00:00Z")

	rendu := httptest.NewRecorder()
	handleClusterJobs(rendu, httptest.NewRequest(http.MethodGet, cheminDesJobsDuCluster, nil))
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	lignes := rep[cleRenduJobs].([]any)
	if len(lignes) != 2 {
		t.Fatalf("%d lignes, attendu 2", len(lignes))
	}
	if premier := lignes[0].(map[string]any)["job_id"]; premier != "job-ancien" {
		t.Errorf("à priorité égale, %v passe en premier, attendu job-ancien", premier)
	}
}

// poseAuMagasin écrit un job daté à la main : le tri se juge sur des dates
// figées, pas sur l'horloge — deux exécutions doivent rendre le même ordre.
func poseAuMagasin(t *testing.T, id string, priorite int, creeLe string) {
	t.Helper()
	j := jobNeuf("tester", "req-"+id, "idem-"+id)
	j.JobID = id
	j.Priorite = priorite
	j.CreeLe = creeLe
	j.Etat = jobEnFile
	if e := ecrireLeJob(j); e != nil {
		t.Fatalf("poser %s : %s", id, e.Code)
	}
}

func TestLaListeCompteSesTachesCommeLaCarteDuHub(t *testing.T) {
	testHome(t)
	poseAuMagasin(t, "job-un", 1, "2026-12-12T01:00:00Z")
	poseAuMagasin(t, "job-deux", 2, "2026-12-12T02:00:00Z")

	rendu := httptest.NewRecorder()
	handleClusterJobs(rendu, httptest.NewRequest(http.MethodGet, cheminDesJobsDuCluster, nil))
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	taches, estCarte := rep[cleRenduTaches].(map[string]any)
	if !estCarte {
		t.Fatalf("la liste ne rend pas ses tâches par état : %v", rep[cleRenduTaches])
	}
	if n, _ := taches["total"].(float64); int(n) != 2 {
		t.Errorf("taches.total = %v, attendu 2", taches["total"])
	}
	parEtat, estCarte := taches[cleParEtat].(map[string]any)
	if !estCarte {
		t.Fatalf("pas de répartition par état : %v", taches)
	}
	if n, _ := parEtat[jobEnFile].(float64); int(n) != 2 {
		t.Errorf("%v jobs « en file », attendu 2", parEtat[jobEnFile])
	}
}

// TestLeDetailRendSonHistorique : le cahier, l.637 « détails d'exécution ».
func TestLeDetailRendSonHistorique(t *testing.T) {
	testHome(t)
	id := jobRecuParLaRoute(t, "agent.relever_ressources", "idem-detail", "req-detail")
	percent := 40
	if e := ecrireLExecution(JobExecution{
		SchemaVersion:  schemaVersion,
		ExecutionID:    identifiantDuJob("exec"),
		JobID:          id,
		Tentative:      1,
		NodeID:         "noeud-bleu",
		Etat:           jobEnCours,
		Debut:          heureDuJob(),
		ProgressionPct: &percent,
	}); e != nil {
		t.Fatalf("poser l'exécution : %s", e.Code)
	}

	rendu := httptest.NewRecorder()
	handleClusterJobs(rendu, httptest.NewRequest(http.MethodGet, cheminDesJobsDuCluster+"?job="+id, nil))
	if rendu.Code != http.StatusOK {
		t.Fatalf("GET détail : %d — %s", rendu.Code, rendu.Body.String())
	}
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	evenements, estListe := rep[cleRenduEvenements].([]any)
	if !estListe || len(evenements) != 2 {
		t.Fatalf("%v événements dans le détail, attendu 2", rep[cleRenduEvenements])
	}
	executions, estListe := rep[cleRenduExecutions].([]any)
	if !estListe || len(executions) != 1 {
		t.Fatalf("%v exécutions dans le détail, attendu 1", rep[cleRenduExecutions])
	}
	ex := executions[0].(map[string]any)
	if ex["node_id"] != "noeud-bleu" {
		t.Errorf("l'exécution rend le nœud %v, attendu noeud-bleu", ex["node_id"])
	}
	if n, _ := ex["progression_pct"].(float64); int(n) != 40 {
		t.Errorf("progression_pct = %v, attendu 40", ex["progression_pct"])
	}
}

func TestLeDetailDUnJobInconnuRend404(t *testing.T) {
	testHome(t)
	rendu := httptest.NewRecorder()
	handleClusterJobs(rendu, httptest.NewRequest(http.MethodGet, cheminDesJobsDuCluster+"?job=job-qui-nexiste-pas", nil))
	if rendu.Code != http.StatusNotFound {
		t.Fatalf("job inconnu : %d, attendu 404", rendu.Code)
	}
	var err ClusterErreur
	if e := json.Unmarshal(rendu.Body.Bytes(), &err); e != nil {
		t.Fatal(e)
	}
	if err.Code != cleRefusJobInconnu {
		t.Errorf("code %q, attendu %q", err.Code, cleRefusJobInconnu)
	}
}

// TestLaCarteDuJobNePortePasDeSecret : le réducteur du dépôt filtre par NOM de
// clé (sous-chaîne). Une carte qui nommerait une clé d'API « cle » ou « key » la
// perdrait ; une carte qui en nommerait une « jeton » aussi. Ce filet nomme les
// clés que la route promet de rendre, pour qu'aucun ajout ne les fasse disparaître.
func TestLaCarteDuJobNePortePasDeSecret(t *testing.T) {
	testHome(t)
	id := jobRecuParLaRoute(t, "agent.relever_ressources", "idem-secret", "req-secret")

	rendu := httptest.NewRecorder()
	handleClusterJobs(rendu, httptest.NewRequest(http.MethodGet, cheminDesJobsDuCluster+"?job="+id, nil))
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	carte, estCarte := rep[cleRenduJob].(map[string]any)
	if !estCarte {
		t.Fatal("le détail ne rend pas sa carte")
	}
	for _, cle := range []string{"job_id", "request_id", cleRenduEtat, cleRenduPriorite, cleRenduTimeout, cleCorpsIdempotence} {
		if _, ok := carte[cle]; !ok {
			t.Errorf("la clé %q a disparu de la carte : le réducteur l'a dévorée ou la route ne la rend plus", cle)
		}
	}
	if carte[cleCorpsIdempotence] != "idem-secret" {
		t.Errorf("la clé d'idempotence rend %v, attendu idem-secret", carte[cleCorpsIdempotence])
	}
}

// TestRecevoirNeDemandePasLeRegistreAllume : le registre mesure les nœuds pour le
// PLACEMENT. Le cahier (l.582-585) ne conditionne pas la réception à cette mesure.
// Un Hub qui reçoit avant d'avoir mesuré doit quand même enregistrer la demande.
func TestRecevoirNeDemandePasLeRegistreAllume(t *testing.T) {
	testHome(t)
	rendu := posteLaDemande(t, `{"operation":"agent.relever_ressources","idempotency_key":"idem-hors-registre"}`)
	if rendu.Code != http.StatusCreated {
		t.Errorf("dépôt registre éteint : %d, attendu 201 — %s", rendu.Code, rendu.Body.String())
	}
	if total := len(listeDesJobsDuMagasin()); total != 1 {
		t.Errorf("%d jobs avec le registre éteint, attendu 1", total)
	}
}

// TestLeDepotGardeLaPrioriteEtLeDelaiDemandes : deux réglages que l'expéditeur
// pose doivent ressortir relus, sinon la priorité du cahier (l.692) s'évapore
// entre la demande et le magasin.
func TestLeDepotGardeLaPrioriteEtLeDelaiDemandes(t *testing.T) {
	testHome(t)
	rendu := posteLaDemande(t, `{"operation":"tester","priorite":7,"timeout_s":90,"input":{"texte":"bonjour"}}`)
	if rendu.Code != http.StatusCreated {
		t.Fatalf("dépôt : %d, attendu 201 — %s", rendu.Code, rendu.Body.String())
	}
	var rep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	carte := rep[cleRenduJob].(map[string]any)
	id := carte["job_id"].(string)

	j, vu := jobDuMagasin(id)
	if !vu {
		t.Fatal("le job n'est pas au magasin")
	}
	if j.Priorite != 7 {
		t.Errorf("priorite = %d, attendu 7", j.Priorite)
	}
	if j.TimeoutS != 90 {
		t.Errorf("timeout_s = %d, attendu 90 : le délai demandé n'a pas survécu au dépôt", j.TimeoutS)
	}
	if j.Input["texte"] != "bonjour" {
		t.Errorf("l'entrée de la demande est perdue : %v", j.Input)
	}
	if carte[cleRenduPriorite] == nil {
		t.Error("la carte de la réponse ne rend pas la priorité")
	}
}

// TestLeDelaiAbsentGardeLeDelaiDuMagasin : un POST qui ne nomme pas timeout_s
// doit garder le délai par défaut du magasin, pas écrire zéro.
func TestLeDelaiAbsentGardeLeDelaiDuMagasin(t *testing.T) {
	testHome(t)
	id := jobRecuParLaRoute(t, "tester", "idem-delai", "req-delai")
	j, _ := jobDuMagasin(id)
	if j.TimeoutS != defautTimeoutDuJob {
		t.Errorf("timeout_s = %d, attendu %d : une demande muette aurait un délai nul", j.TimeoutS, defautTimeoutDuJob)
	}
}
