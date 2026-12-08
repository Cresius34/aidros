package aidros

import (
	"testing"
)

// Les neuf événements sont recopiés du cahier, à la main, pour que le filet ne
// puisse pas se valider tout seul en lisant la liste du code.
var evenementsDuCahier = []string{
	"job.accepted",
	"job.queued",
	"job.reserved",
	"job.started",
	"job.progress",
	"job.completed",
	"job.failed",
	"job.cancelled",
	"job.lost",
}

var transitionsInterditesDuCahier = [][2]string{
	{jobReussi, jobEnCours},
	{jobReussi, jobEnFile},
	{jobReussi, jobPerdu},
	{jobPerdu, jobEnCours},
	{jobEchoue, jobEnCours},
	{jobReserve, jobReussi},
	{jobEnFile, jobEnCours},
	{jobAccepte, jobReserve},
	{jobAnnule, jobEnFile},
	{jobAnnule, jobReussi},
}

func jobDeTest(id, operation string) ClusterJob {
	j := jobNeuf(operation, "req-"+id, "idem-"+id)
	j.JobID = id
	return j
}

func TestLesNeufEvenementsDuCahierSontNommes(t *testing.T) {
	if len(typesDEvenementsJob) != len(evenementsDuCahier) {
		t.Fatalf("%d événements dans le code, le cahier en écrit %d", len(typesDEvenementsJob), len(evenementsDuCahier))
	}
	for _, attendu := range evenementsDuCahier {
		trouve := false
		for _, nomme := range typesDEvenementsJob {
			if nomme == attendu {
				trouve = true
				break
			}
		}
		if !trouve {
			t.Errorf("l'événement %q du cahier n'est pas nommé : le cahier exige « chaque transition doit être historisée »", attendu)
		}
	}
	if liste := listeDesEvenementsJob(); liste == "" {
		t.Error("la liste admise est vide : un refus ne dirait rien de ce qu'il attend")
	}
}

func TestHuitEvenementsSurNeufMenentUnEtat(t *testing.T) {
	if len(etatSelonEvenement) != 8 {
		t.Errorf("%d événements mènent un état, attendu 8 : job.progress ne déplace pas l'état, il le mesure", len(etatSelonEvenement))
	}
	if _, bouge := etatSelonEvenement[evenementProgres]; bouge {
		t.Error("job.progress mène un état : une progression n'achève rien")
	}
	for evenement, attendu := range etatSelonEvenement {
		if !etatDuJobConnu(attendu) {
			t.Errorf("l'événement %q mène à %q, un état que le contrat de la mission 03 ne connaît pas", evenement, attendu)
		}
	}
}

func TestLeContratDeLaMission03InterditToutesCesTransitions(t *testing.T) {
	for _, passage := range transitionsInterditesDuCahier {
		e := transitionDuJob(passage[0], passage[1], "")
		if e == nil {
			t.Errorf("%s -> %s est passé : le contrat de la mission 03 interdit ce passage", passage[0], passage[1])
			continue
		}
		if e.Code != codeJobTransitionRef {
			t.Errorf("%s -> %s refusé sous %q, attendu %q", passage[0], passage[1], e.Code, codeJobTransitionRef)
		}
		if e.Recu != passage[0]+" -> "+passage[1] {
			t.Errorf("le refus de %s -> %s ne nomme pas les deux états : %q", passage[0], passage[1], e.Recu)
		}
	}

	for _, admis := range [][2]string{{jobAccepte, jobEnFile}, {jobEnFile, jobReserve}, {jobReserve, jobEnCours}, {jobEnCours, jobFinalise}, {jobFinalise, jobReussi}, {jobEnCours, jobPerdu}} {
		if e := transitionDuJob(admis[0], admis[1], ""); e != nil {
			t.Errorf("%s -> %s est refusé (%s) : la file du Job Manager ne peut plus avancer", admis[0], admis[1], e.Code)
		}
	}

	for _, etat := range []string{"fait", "", "en cours", "réussi "} {
		if e := transitionDuJob(etat, jobEnFile, ""); e == nil || e.Code != codeJobEtatInconnu {
			t.Errorf("l'état de départ %q est admis : la liste des états n'est pas fermée", etat)
		}
		if e := transitionDuJob(jobAccepte, etat, ""); e == nil || e.Code != codeJobEtatInconnu {
			t.Errorf("l'état d'arrivée %q est admis : la liste des états n'est pas fermée", etat)
		}
	}
}

func TestLEvenementAnnonceNeContreditPasLEtat(t *testing.T) {
	e := transitionDuJob(jobEnFile, jobReserve, evenementAcheve)
	if e == nil {
		t.Fatal("job.completed mène à réservé sans un mot : l'historique dirait « achevé » sur un job réservé")
	}
	if e.Code != codeJobEvenementInco {
		t.Errorf("refusé sous %q, attendu %q", e.Code, codeJobEvenementInco)
	}
	if e.Recu != evenementAcheve+" -> "+jobReserve || e.Attendu != evenementAcheve+" -> "+jobReussi {
		t.Errorf("le refus ne nomme ni la contradiction ni ce qu'il attend : reçu %q attendu %q", e.Recu, e.Attendu)
	}

	if e := transitionDuJob(jobEnCours, jobEnCours, evenementProgres); e != nil {
		t.Errorf("job.progress est refusé (%s) : une progression ne change pas l'état", e.Code)
	}
	if e := transitionDuJob(jobEnCours, jobReussi, evenementAcheve); e != nil {
		t.Errorf("l'événement d'achèvement est refusé sur sa propre transition (%s — %s)", e.Code, e.Message)
	}
	if e := transitionDuJob(jobAccepte, jobEnFile, "job.saut"); e == nil || e.Code != codeJobEvenementInco {
		t.Errorf("un événement inconnu laisse passer la transition sans le nommer : %+v", e)
	}
}

func TestLaRelanceNeRejouePasUnEffetPeutEtreDejaProduit(t *testing.T) {
	cahier := "le cahier : « ne relance pas aveuglément une tâche dont le résultat est incertain »"

	idempotent := jobDeTest("job-relance-idem", "agent.relever_ressources")
	idempotent.Retry = map[string]string{cleNature: natureIdempotente}
	if ok, motif := relanceAutorisee(idempotent, 2, true); !ok {
		t.Errorf("un travail idempotent n'est pas relancé sur un résultat incertain : %s — %s", motif, cahier)
	}

	avecEffets := jobDeTest("job-relance-effets", "agent.demarrer_moteur")
	avecEffets.Retry = map[string]string{cleNature: natureEffets}
	if ok, motif := relanceAutorisee(avecEffets, 1, true); ok {
		t.Errorf("un travail à effets est relancé sur un résultat incertain : %s", cahier)
	} else if motif == "" {
		t.Error("le refus de relancer ne dit pas pourquoi")
	}

	couteux := jobDeTest("job-relance-couteux", "agent.charger_modele")
	couteux.Retry = map[string]string{cleNature: natureCouteuse}
	if ok, _ := relanceAutorisee(couteux, 1, false); ok {
		t.Error("un travail coûteux est relancé une deuxième fois : son plafond d'office est zéro essai")
	}
	if ok, _ := relanceAutorisee(couteux, 0, false); !ok {
		t.Error("la première tentative d'un travail coûteux est refusée : rien ne tournerait jamais")
	}

	sansNature := jobDeTest("job-relance-sans-nature", "agent.lancer_operation")
	sansNature.Retry = nil
	if nature := natureDeRelanceDuJob(sansNature); nature != natureInconnue {
		t.Errorf("un job sans table de relance rend %q : la nature inconnue ne doit pas se lire comme idempotente", nature)
	}
	if ok, _ := relanceAutorisee(sansNature, 1, true); ok {
		t.Errorf("la nature inconnue autorise la relance sur un résultat incertain : %s", cahier)
	}

	plafond := jobDeTest("job-relance-plafond", "agent.relever_ressources")
	plafond.Retry = map[string]string{cleNature: natureIdempotente, cleEssais: "5"}
	if plafondEssaisDuJob(plafond) != 5 {
		t.Errorf("le plafond écrit « 5 » rend %d", plafondEssaisDuJob(plafond))
	}
	if ok, _ := relanceAutorisee(plafond, 5, false); !ok {
		t.Error("la tentative 5 est refusée sur un plafond de 5 : le plafond est un nombre d'essais, pas un rang")
	}
	if ok, _ := relanceAutorisee(plafond, 6, false); ok {
		t.Error("la tentative 6 passe sur un plafond de 5")
	}

	bidon := jobDeTest("job-relance-bidon", "agent.relever_ressources")
	bidon.Retry = map[string]string{cleNature: natureIdempotente, cleEssais: "trois"}
	if plafondEssaisDuJob(bidon) != defautEssaisIdempotente {
		t.Errorf("le plafond « trois » rend %d : un plafond qui n'est pas un nombre ne doit pas valoir zéro", plafondEssaisDuJob(bidon))
	}
}

func TestLesPlafondsParNatureSontCeuxDecides(t *testing.T) {
	if defautEssaisIdempotente != 3 || defautEssaisEffets != 1 || defautEssaisCouteuse != 0 {
		t.Errorf("les plafonds d'office ont bougé : idempotente %d, effets %d, coûteuse %d", defautEssaisIdempotente, defautEssaisEffets, defautEssaisCouteuse)
	}
	for _, nature := range []string{natureIdempotente, natureEffets, natureCouteuse} {
		if !natureDeRelanceConnue(nature) {
			t.Errorf("la nature %q n'est plus admise", nature)
		}
	}
	if natureDeRelanceConnue("peut-etre") {
		t.Error("une nature inconnue est admise : la relance se déciderait sur un mot")
	}
}

func TestLaValidationDuJobNommeLeChampRefuse(t *testing.T) {
	if e := validationDuJob(jobDeTest("job-valide", "agent.relever_ressources")); e != nil {
		t.Fatalf("le job neuf est refusé : %s — %s", e.Code, e.Message)
	}

	sansOperation := jobDeTest("job-sans-operation", "  ")
	if e := validationDuJob(sansOperation); e == nil || e.Code != codeJobSansOperation {
		t.Errorf("un job sans opération passe : %+v", e)
	} else if e.Champ != cleOperation {
		t.Errorf("le refus ne nomme pas le champ : %q", e.Champ)
	}

	delaiNegatif := jobDeTest("job-delai", "agent.relever_ressources")
	delaiNegatif.TimeoutS = -1
	if e := validationDuJob(delaiNegatif); e == nil || e.Code != codeJobReglageRefuse || e.Champ != "timeout_s" {
		t.Errorf("un délai de -1 s passe : %+v", e)
	}

	prioriteNegatif := jobDeTest("job-priorite", "agent.relever_ressources")
	prioriteNegatif.Priorite = -1
	if e := validationDuJob(prioriteNegatif); e == nil || e.Champ != "priorite" {
		t.Errorf("une priorité de -1 passe : %+v", e)
	}

	etatBidon := jobDeTest("job-etat", "agent.relever_ressources")
	etatBidon.Etat = "en-vol"
	if e := validationDuJob(etatBidon); e == nil || e.Code != codeJobEtatInconnu {
		t.Errorf("l'état « en-vol » passe : %+v", e)
	}

	natureBidon := jobDeTest("job-nature", "agent.relever_ressources")
	natureBidon.Retry = map[string]string{cleNature: "peut-etre"}
	if e := validationDuJob(natureBidon); e == nil || e.Code != codeJobNatureInconnue {
		t.Errorf("la nature « peut-etre » passe : %+v", e)
	}

	essaisBidon := jobDeTest("job-essais", "agent.relever_ressources")
	essaisBidon.Retry = map[string]string{cleNature: natureEffets, cleEssais: "abc"}
	if e := validationDuJob(essaisBidon); e == nil || e.Code != codeJobReglageRefuse {
		t.Errorf("le plafond « abc » passe : %+v", e)
	}
}

func TestLeJobEstRetrouveApresUnRedemarrageDuHub(t *testing.T) {
	testHome(t)

	neuf := jobDeTest("job-persiste", "agent.relever_ressources")
	neuf.CreeLe = "2026-12-08T04:00:00Z"
	if e := ecrireLeJob(neuf); e != nil {
		t.Fatalf("le magasin refuse le job : %s — %s", e.Code, e.Message)
	}

	var relu ClusterJob
	if !getJSON(bkJobs, cleDuJob("job-persiste"), &relu) {
		t.Fatal("le magasin n'a rien écrit : le cahier exige « retrouvés après un redémarrage du Hub »")
	}
	if relu.Etat != jobAccepte || relu.JobID != "job-persiste" {
		t.Errorf("le magasin rend %q / %q", relu.JobID, relu.Etat)
	}
	if relu.SchemaVersion != schemaVersion {
		t.Errorf("le job porte le schéma %d, attendu %d", relu.SchemaVersion, schemaVersion)
	}

	relu.Etat = jobEnFile
	if e := ecrireLeJob(relu); e != nil {
		t.Fatal(e.Code)
	}
	recommence, ok := jobDuMagasin("job-persiste")
	if !ok {
		t.Fatal("le job n'est plus là après redémarrage")
	}
	if recommence.Etat != jobEnFile {
		t.Errorf("l'état après redémarrage est %q", recommence.Etat)
	}
	if recommence.CreeLe != "2026-12-08T04:00:00Z" {
		t.Errorf("la date de création a bougé : %q — la création ne se réécrit pas", recommence.CreeLe)
	}
	if recommence.MisAJourLe == "" {
		t.Error("la date de mise à jour est vide")
	}

	for _, id := range []string{"", "job-qui-n-existe-pas"} {
		if _, ok := jobDuMagasin(id); ok {
			t.Errorf("jobDuMagasin(%q) trouve quelque chose", id)
		}
	}

	if e := ecrireLeJob(jobNeuf("agent.relever_ressources", "req", "idem")); e == nil || e.Code != codeJobSansIdentifiant {
		t.Errorf("un job sans identifiant est écrit : il n'aurait pas de clé (%+v)", e)
	}
}

func TestChaqueTransitionEstHistoriseeDansLordre(t *testing.T) {
	testHome(t)

	if e := ecrireLeJob(jobDeTest("job-histoire", "agent.demarrer_moteur")); e != nil {
		t.Fatal(e.Code)
	}

	if e := enregistrerLEvenement(JobEvent{JobID: "job-histoire", Type: evenementAccepte, Emetteur: "hub", Date: "2020-12-08T04:03:00Z"}); e != nil {
		t.Fatalf("le premier événement est refusé : %s — %s", e.Code, e.Message)
	}
	if e := enregistrerLEvenement(JobEvent{JobID: "job-histoire", Type: evenementDemarre, Emetteur: "agent", Date: "2020-12-08T04:01:00Z"}); e != nil {
		t.Fatal(e.Code)
	}
	if e := enregistrerLEvenement(JobEvent{JobID: "job-histoire", Type: evenementEnFile, Emetteur: "hub", Date: "2020-12-08T04:02:00Z"}); e != nil {
		t.Fatal(e.Code)
	}
	if e := enregistrerLEvenement(JobEvent{JobID: "job-autre", Type: evenementAccepte, Emetteur: "hub", Date: "2020-12-08T04:00:00Z"}); e != nil {
		t.Fatal(e.Code)
	}

	histoire := evenementsDuJob("job-histoire")
	if len(histoire) != 3 {
		t.Fatalf("%d événements pour ce job, attendu 3 : l'historique déborde d'un autre job ou en perd", len(histoire))
	}
	attendu := []string{evenementDemarre, evenementEnFile, evenementAccepte}
	for i, nom := range attendu {
		if histoire[i].Type != nom {
			t.Errorf("événement %d : %q, attendu %q — l'historique doit se relire dans l'ordre des dates", i, histoire[i].Type, nom)
		}
	}
	for _, ev := range histoire {
		if ev.SchemaVersion != schemaVersion {
			t.Errorf("l'événement %q porte le schéma %d", ev.Type, ev.SchemaVersion)
		}
		if ev.Date == "" || ev.EventID == "" {
			t.Errorf("l'événement %q n'est ni daté ni identifié : il ne se relirait pas", ev.Type)
		}
	}

	if e := enregistrerLEvenement(JobEvent{JobID: "job-histoire", Type: "job.saute", Emetteur: "hub"}); e == nil || e.Code != codeJobEvenementInco {
		t.Errorf("l'événement « job.saute » est historisé : la liste n'est pas fermée (%+v)", e)
	}
	if e := enregistrerLEvenement(JobEvent{JobID: "  ", Type: evenementAccepte, Emetteur: "hub"}); e == nil || e.Code != codeJobSansIdentifiant {
		t.Errorf("un événement sans job est historisé : il ne se relirait de rien (%+v)", e)
	}
	if histoire := evenementsDuJob(""); len(histoire) != 0 {
		t.Errorf("evenementsDuJob(\"\") rend %d événements", len(histoire))
	}
}

func TestLExecutionSeRelitParTentative(t *testing.T) {
	testHome(t)

	if e := ecrireLExecution(JobExecution{ExecutionID: "execution-a", JobID: "job-exec", Tentative: 2, NodeID: "noeud-un", Etat: jobEchoue, Debut: "2026-12-08T04:05:00Z"}); e != nil {
		t.Fatalf("la première exécution est refusée : %s — %s", e.Code, e.Message)
	}
	if e := ecrireLExecution(JobExecution{ExecutionID: "execution-b", JobID: "job-exec", Tentative: 1, NodeID: "noeud-un", Etat: jobPerdu, Debut: "2026-12-08T04:04:00Z"}); e != nil {
		t.Fatal(e.Code)
	}
	if e := ecrireLExecution(JobExecution{ExecutionID: "execution-c", JobID: "job-voisin", Tentative: 1, NodeID: "noeud-deux", Etat: jobEnCours, Debut: "2026-12-08T04:03:00Z"}); e != nil {
		t.Fatal(e.Code)
	}

	tentatives := executionsDuJob("job-exec")
	if len(tentatives) != 2 {
		t.Fatalf("%d exécutions pour ce job, attendu 2", len(tentatives))
	}
	if tentatives[0].ExecutionID != "execution-b" || tentatives[1].ExecutionID != "execution-a" {
		t.Errorf("les tentatives se lisent %q puis %q : le résultat reçu deux fois se juge sur l'ordre des dates, pas sur celui des clés", tentatives[0].ExecutionID, tentatives[1].ExecutionID)
	}
	if tentatives[0].SchemaVersion != schemaVersion {
		t.Errorf("l'exécution porte le schéma %d", tentatives[0].SchemaVersion)
	}

	if e := ecrireLExecution(JobExecution{JobID: "job-exec", Etat: jobEnCours}); e == nil || e.Code != codeJobSansIdentifiant {
		t.Errorf("une exécution sans identifiant est écrite (%+v)", e)
	}
}

func TestLaMemeDemandeNeProduitQuUnSeulJob(t *testing.T) {
	testHome(t)

	if e := ecrireLeJob(jobDeTest("job-idem", "agent.demarrer_moteur")); e != nil {
		t.Fatal(e.Code)
	}

	empreinte := empreinteDeLaDemande("agent.demarrer_moteur", "idem-job-idem", "req-job-idem")
	if empreinte == "" {
		t.Fatal("l'empreinte d'une demande qui porte sa clé est vide")
	}
	if e := attacherEmpreinte(empreinte, "job-idem"); e != nil {
		t.Fatalf("l'empreinte n'est pas retenue : %s — %s", e.Code, e.Message)
	}

	recoit, ok := jobParEmpreinte(empreinte)
	if !ok {
		t.Fatal("la demande rejouée n'est pas reconnue : le cahier exige de traiter la « duplication de requêtes »")
	}
	if recoit.JobID != "job-idem" {
		t.Errorf("la demande rejouée rend %q", recoit.JobID)
	}

	if autre := empreinteDeLaDemande("agent.arreter_moteur", "idem-job-idem", "req-job-idem"); autre == empreinte {
		t.Error("deux opérations différentes portent la même empreinte : la deuxième demande écraserait la première")
	}
	if _, ok := jobParEmpreinte(empreinteDeLaDemande("agent.arreter_moteur", "idem-job-idem", "req-job-idem")); ok {
		t.Error("une opération inconnue de l'empreinte trouve un job")
	}

	if vide := empreinteDeLaDemande("agent.demarrer_moteur", "", ""); vide != "" {
		t.Errorf("une demande sans clé ni identifiant porte l'empreinte %q : elle serait confondue avec ses voisines", vide)
	}
	if e := attacherEmpreinte("", "job-idem"); e == nil || e.Code != codeJobEmpreinteRien {
		t.Errorf("attacher une empreinte vide passe (%+v)", e)
	}
	if _, ok := jobParEmpreinte(""); ok {
		t.Error("jobParEmpreinte(\"\") trouve un job")
	}
}

// Les neuf états sont recopiés du contrat de la mission 03 à la main, pour que le
// filet ne se valide pas en relisant la table qu'il est censé juger.
var etatsDuContrat = []string{
	"accepté", "en-file", "réservé", "en-cours", "finalisation",
	"réussi", "échoué", "annulé", "perdu",
}

func TestLeJobManagerNommeCeQuIlRecoit(t *testing.T) {
	e := transitionDuJob(jobReussi, jobEnCours, evenementDemarre)
	if e == nil {
		t.Fatal("réussi -> en-cours est passé")
	}
	if e.Message == "" || e.Attendu == "" || !e.Remediable {
		t.Errorf("le refus ne se suffit pas à lui-même : %+v", e)
	}

	if len(etatsAutorisesDuJob) != len(etatsDuContrat) {
		t.Fatalf("%d états dans le code, le contrat de la mission 03 en écrit %d", len(etatsAutorisesDuJob), len(etatsDuContrat))
	}
	for _, etat := range etatsDuContrat {
		if !etatDuJobConnu(etat) {
			t.Errorf("l'état %q du contrat n'est pas reconnu par le Job Manager", etat)
		}
	}
	if liste := listeDesEtatsDuJob(); liste == "" {
		t.Error("la liste des états est vide : un refus ne dirait rien de ce qu'il attend")
	}
}
