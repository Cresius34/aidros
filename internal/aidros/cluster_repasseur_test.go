package aidros

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// Le répasseur est la voie d'affectation du cahier (MISSION 06, « les affecter »,
// l.586). Sa matière et ses gardes viennent du dépôt : placeLeJob pour poser,
// trierLesJobsPourLaVue pour l'ordre, relanceAutorisee pour la prudence du l.625,
// reconcilieLesBaux pour la politique de récupération du l.627.

// jobEnFileAvecPriorite : un job en file dont la priorité ET l'identifiant sont
// nommés. L'identifiant est la pièce qui rend la garde de l'ordre jouable : sans
// lui, l'ordre de repli est celui des clés du magasin (tri par JobID,
// cluster_vue_materielle.go:68) et dépend d'un suffixe aléatoire — une contre-
// épreuve de l'ordre serait verte par hasard, la leçon du 11/12.
func jobEnFileAvecPriorite(t *testing.T, id string, priorite, vramDemandee int) string {
	t.Helper()
	j := jobNeuf("tester", "demande-repasseur", "idem-repasseur")
	j.JobID = id
	j.Priorite = priorite
	j.TimeoutS = 600
	if vramDemandee > 0 {
		j.Requirements = map[string]int{cleExigenceVramMib: vramDemandee}
	}
	j.Etat = jobEnFile
	if e := ecrireLeJob(j); e != nil {
		t.Fatalf("écrire le job en file : %s", e.Code)
	}
	return j.JobID
}

// TestLeRepasseurPlaceLePremierDeLaFile : la passe complète. C'est l'appelant que
// la route HTTP n'était pas : mesure du 15/12, neuf jobs dormaient en file depuis
// le 13/12 parce qu'aucun programme n'appelait placeLeJob.
func TestLeRepasseurPlaceLePremierDeLaFile(t *testing.T) {
	testHome(t)
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	noeudVivantEtBattu(t, "repasseur-riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAvecPriorite(t, "aaa-un-seul", 0, 4096)

	geste := passeDuRepasseur()
	if geste.JobID != jobID {
		t.Errorf("le répasseur a porté %q, attendu %q", geste.JobID, jobID)
	}
	if !geste.Place {
		t.Fatalf("le répasseur n'a pas placé : %s", geste.Motif)
	}

	j, vu := jobDuMagasin(jobID)
	if !vu {
		t.Fatal("le job n'est plus dans le magasin")
	}
	if j.Etat != jobReserve {
		t.Errorf("etat = %q, attendu %q : la passe n'a pas atteint le magasin", j.Etat, jobReserve)
	}
	if essaisDuJob(jobID) != 1 {
		t.Errorf("essaisDuJob = %d, attendu 1 : un placement écrit un job.reserved, deux en écrirait deux", essaisDuJob(jobID))
	}
	if geste.Essais != 1 {
		t.Errorf("geste.Essais = %d, attendu 1 : la passe doit nommer la tentative qu'elle ouvre", geste.Essais)
	}
	if geste.Motif == "" {
		t.Error("le placement ne nomme pas son motif : le répasseur choisirait sans dire pourquoi")
	}
}

func TestLeRepasseurPasseAuJobSuivantSansVRAM(t *testing.T) {
	testHome(t)
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	noeudVivantEtBattu(t, "repasseur-riche", []*int{intPtr(2224)}, nil)
	tete := jobEnFileAvecPriorite(t, "aaa-tete", 9, 2048)
	suivant := jobEnFileAvecPriorite(t, "bbb-suivant", 0, 1024)

	geste := passeDuRepasseur()
	if !geste.Place || geste.JobID != suivant {
		t.Fatalf("geste = %+v, attendu le job suivant %q", geste, suivant)
	}
	if j, _ := jobDuMagasin(tete); j.Etat != jobEnFile {
		t.Errorf("etat de la tete = %q, attendu %q", j.Etat, jobEnFile)
	}
	if j, _ := jobDuMagasin(suivant); j.Etat != jobReserve {
		t.Errorf("etat du suivant = %q, attendu %q", j.Etat, jobReserve)
	}
	if n := len(listeDesBaux()); n != 1 {
		t.Errorf("baux = %d, attendu 1", n)
	}
}

// TestUnJobDejaReserveNeRecoitPasDeSecondeReservation : la passe ne doit pas
// empiler une réservation sur un job qui en a déjà une vivante.
//
// DEUX MATIERES, DEUX GARDES. Un job passé à « réservé » est écarté par l'état :
// retirer le filtre des réservations ne le fait pas rougir (mesuré, la casse C14
// du 15/12 rendait VERT). Ici le job reste EN FILE sous une réservation vivante —
// le cas où le balayage n'a pas purgé (effaceLaReservation, cluster_bail.go:217),
// ou où le Hub a rendu le job à la file sans libérer sa carte. Le filtre est seul
// à agir, donc c'est lui qui est jugé.
func TestUnJobDejaReserveNeRecoitPasDeSecondeReservation(t *testing.T) {
	testHome(t)
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	noeudVivantEtBattu(t, "repasseur-riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAvecPriorite(t, "aaa-un-seul", 0, 4096)
	// etatJob vide : la réservation est posée, le job reste en file.
	reservationPosee(t, jobID, "repasseur-riche", "carte-0", "", 300)

	geste := passeDuRepasseur()
	if geste.JobID != "" {
		t.Errorf("la passe a porté %q : le job porte déjà une réservation vivante, sa carte est retenue (%+v)", geste.JobID, geste)
	}
	if n := len(listeDesBaux()); n != 1 {
		t.Errorf("%d baux au magasin, attendu 1 : la passe a doublé la réservation sur la même carte", n)
	}
	if n := essaisDuJob(jobID); n != 0 {
		t.Errorf("essaisDuJob = %d, attendu 0 : le refus a quand même écrit un job.reserved", n)
	}
	if j, _ := jobDuMagasin(jobID); j.Etat != jobEnFile {
		t.Errorf("etat = %q, attendu %q : le refus doit laisser le job où il était", j.Etat, jobEnFile)
	}

	// La matière d'avant : un job passé à « réservé » ne repasse pas.
	if g := passeDuRepasseur(); g.JobID != "" {
		t.Errorf("la passe suivante a porté %q", g.JobID)
	}
}

// TestUnSeulPlacementParPasse : le plafond de la passe. La VRAM du battement se
// déduit désormais des réservations en cours (memoireRetenueParmiLesBaux,
// cluster_allocation.go), donc deux placements d'une même passe ne se partagent
// plus la même mémoire. Le plafond tient pour une autre raison, celle du débit :
// une passe pose UN job, la file avance à son tour suivant, et le nombre de
// tentatives d'un job reste borné par la politique de relance du cahier (l.625).
func TestUnSeulPlacementParPasse(t *testing.T) {
	testHome(t)
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	noeudVivantEtBattu(t, "repasseur-riche", []*int{intPtr(12000)}, nil)
	for _, id := range []string{"aaa-premier", "bbb-deuxieme", "ccc-troisieme"} {
		jobEnFileAvecPriorite(t, id, 0, 1024)
	}

	geste := passeDuRepasseur()
	if !geste.Place {
		t.Fatalf("la passe n'a rien placé : %s", geste.Motif)
	}
	if n := len(listeDesBaux()); n != 1 {
		t.Errorf("%d baux après UNE passe, attendu 1 : la passe est bornée à un placement par tour", n)
	}
	if n := len(jobsEnFileSansReservation()); n != 2 {
		t.Errorf("%d jobs plaçables restent en file, attendu 2 : la passe en a vidé %d", n, 3-n)
	}
}

// TestLaPrioriteCommandeLordreDuRepasseur : le rang vient du dépôt, pas du hasard.
// Sans cette garde, le premier plaçable dépend de l'ordre des clés bbolt.
func TestLaPrioriteCommandeLordreDuRepasseur(t *testing.T) {
	testHome(t)
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	noeudVivantEtBattu(t, "repasseur-riche", []*int{intPtr(12000)}, nil)
	derriere := jobEnFileAvecPriorite(t, "aaa-derriere", 0, 1024)
	devant := jobEnFileAvecPriorite(t, "zzz-devant", 5, 1024)

	geste := passeDuRepasseur()
	if geste.JobID != devant {
		t.Errorf("le répasseur a porté %q, attendu %q (priorité 5) : l'ordre de la file n'est pas celui de la vue du cahier", geste.JobID, devant)
	}
	if j, _ := jobDuMagasin(derriere); j.Etat != jobEnFile {
		t.Errorf("le job de priorité 0 est à %q, attendu %q : la passe a dépassé son plafond", j.Etat, jobEnFile)
	}
}

// TestLeRepasseurNeRelancePasAveuglement : le cahier (l.625) défend de relancer
// une tâche au résultat incertain. La relanceAutorisee du dépôt tranche selon la
// nature ; jobNeuf pose « effets » par défaut (cluster_job_magasin.go:235), dont
// le plafond est un essai (defautEssaisEffets, :42). Un second placement donc se refuse.
//
// LA MATIÈRE A CHANGE DE SENS LE 15/12, et c'est le défaut des neuf jobs qui l'a
// montré : une réservation seule ne prouvait plus rien (voir
// TestUneReservationSansDemarrageNeConsumePasSaRelance). Cette page garde donc le
// cas où l'essai A COURU — l'exécution porte un « debut », posé par la voie du
// rapport, pas par ma main.
//
// ⚠ LE JOB EST REMIS EN FILE À LA MAIN, fait mesuré et non négociable : AUCUNE
// voie du dépôt ne rend à la file un job passé à « en cours ». Le réconciliateur
// (cluster_bail.go:214) et la libération (:143) ne repartent que de « réservé », et
// un bail expiré sur un job qui court est épargné (« le cahier défend de libérer
// tout seul », :230). Ce couple — en file SOUS une exécution démarrée — naîtra du
// geste qui rendra un travail interrompu à la file ; en l'attendant, c'est lui qui
// juge le décompte, et il rougit si on l'efface.
func TestLeRepasseurNeRelancePasAveuglement(t *testing.T) {
	testHome(t)
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	noeudVivantEtBattu(t, "repasseur-riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAvecPriorite(t, "aaa-un-seul", 0, 4096)

	// LA PASSE FAIT LE GESTE D'UN TOUR : elle place, et l'ouvrier démarre.
	if g := passeDuRepasseur(); !g.Place {
		t.Fatalf("première passe : %s", g.Motif)
	}
	if _, e := rapporteLeJob(jobID, evenementDemarre, "repasseur-riche", "l'ouvrier a démarré", nil, nil, nil, nil); e != nil {
		t.Fatalf("démarrer l'exécution : %s — %s", e.Code, e.Message)
	}
	if n := tentativesDejaCourues(jobID); n != 1 {
		t.Fatalf("tentativesDejaCourues = %d, attendu 1 : la voie du rapport n'a pas posé de début", n)
	}
	for _, r := range listeDesBaux() {
		horlogeAvancee(t, r.ReservationID, -1)
	}
	j, _ := jobDuMagasin(jobID)
	j.Etat = jobEnFile
	if e := ecrireLeJob(j); e != nil {
		t.Fatalf("rendre le job à la file : %s", e.Code)
	}

	geste := passeDuRepasseur()
	if geste.Place {
		t.Errorf("le répasseur a replacé un travail d'effets déjà tenté une fois : %s", geste.Motif)
	}
	if geste.JobID != jobID {
		t.Errorf("le refus nomme %q, attendu %q : il doit dire QUEL job il retient", geste.JobID, jobID)
	}
	if !strings.Contains(geste.Motif, "plafond") {
		t.Errorf("le refus ne nomme pas le plafond : %q", geste.Motif)
	}
	if n := essaisDuJob(jobID); n != 1 {
		t.Errorf("essaisDuJob = %d, attendu 1 : le refus a quand même réservé", n)
	}
}

// TestUneReservationSansDemarrageNeConsumePasSaRelance : LE DÉFAUT DES NEUF JOBS
// DU 15/12, mesuré sur le service. Un job réservé qu'aucun ouvrier n'a réclamé
// n'a produit AUCUN effet et rendu AUCUN résultat : son bail expire, le
// réconciliateur le rend à la file (« rien ne tournait »), et la passe d'avant le
// refusait pour « tentative 2 dépasse le plafond de 1 essais pour un travail de
// nature effets » — 1 100 refus en 1 102 tours, le job immobile à jamais.
// Compter la réservation comme une tentative confondait « le Hub a choisi » et
// « quelqu'un a travaillé ». Ici la seconde passe doit replacer.
func TestUneReservationSansDemarrageNeConsumePasSaRelance(t *testing.T) {
	testHome(t)
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	noeudVivantEtBattu(t, "repasseur-riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAvecPriorite(t, "aaa-sans-ouvrier", 0, 4096)

	if g := passeDuRepasseur(); !g.Place {
		t.Fatalf("première passe : %s", g.Motif)
	}
	for _, r := range listeDesBaux() {
		horlogeAvancee(t, r.ReservationID, -1)
	}

	geste := passeDuRepasseur()
	if !geste.Place {
		t.Errorf("la seconde passe refuse un job qu'aucun ouvrier n'a jamais fait démarrer : %s", geste.Motif)
	}
	if strings.Contains(geste.Motif, "plafond") {
		t.Errorf("le refus invoque le plafond des essais sur une tentative jamais courue : %q", geste.Motif)
	}
	if j, _ := jobDuMagasin(jobID); j.Etat != jobReserve {
		t.Errorf("etat = %q, attendu %q : la relance n'a pas atteint le magasin", j.Etat, jobReserve)
	}
	if n := tentativesDejaCourues(jobID); n != 0 {
		t.Errorf("tentativesDejaCourues = %d, attendu 0 : aucune exécution n'a de début sur ce job", n)
	}
	// Le voisin reste vrai : les réservations, elles, bien comptées. Le diagnostic
	// de la carte ne doit pas se vider pendant que la relance s'ouvre.
	if n := essaisDuJob(jobID); n != 2 {
		t.Errorf("essaisDuJob = %d, attendu 2 : deux réservations ont été écrites, la carte doit les compter", n)
	}
}

// TestLaCarteDistingueReservationEtEssaiCouru : la carte est la seule façon de
// voir, sur le service, si le répasseur relance ou s'il se retient. Elle doit donc
// DIRE la différence entre « réservé, personne n'a travaillé » et « un essai a
// couru ». Le geste est joué par LA VEILLE (veilleDuRepasseurUneFois), ce qui tourne
// en production — passeDuRepasseur seul ne remplit pas la carte, fait mesuré.
//
// LE VOISIN EST ASSERTÉ EN LITTÉRAL : le 13/12, un filet qui nommait la constante Go
// laissait vert un renommage de sa valeur, et c'est le littéral JSON que le JS lit.
func TestLaCarteDistingueReservationEtEssaiCouru(t *testing.T) {
	testHome(t)
	reposeLaVeilleDuRepasseur()
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	noeudVivantEtBattu(t, "repasseur-riche", []*int{intPtr(12000)}, nil)
	jobID := jobEnFileAvecPriorite(t, "aaa-carte", 0, 4096)

	if _, d := veilleDuRepasseurUneFois(); d <= 0 {
		t.Fatal("le tour de veille n'a rien placé")
	}
	carte := carteVeilleDuRepasseur()
	if n, estEntier := carte["tentatives_courues"].(int); !estEntier || n != 0 {
		t.Errorf("tentatives_courues = %v, attendu l'entier 0 : une réservation sans démarrage n'a couru aucune exécution", carte["tentatives_courues"])
	}
	if n, estEntier := carte["essais"].(int); !estEntier || n != 1 {
		t.Errorf("essais = %v, attendu l'entier 1 : la carte doit compter les réservations posées", carte["essais"])
	}
	if carte["voie"] != voieRepasseurPlace {
		t.Errorf("voie = %v, attendu %q", carte["voie"], voieRepasseurPlace)
	}

	// Le bail meurt sans que personne ait travaillé : le tour de veille suivant DOIT
	// replacer, et la carte doit le dire — deux réservations, aucune exécution courue.
	for _, r := range listeDesBaux() {
		horlogeAvancee(t, r.ReservationID, -1)
	}
	// La garde de fraîcheur de la VEILLE (un placement vient de dater) est un autre
	// juge, vérifié par son propre filet. Ici on veut attraper le second tour, donc
	// on rend son repos à l'horloge — reposeLaVeilleDuRepasseur remet « dernier » à
	// zéro, c'est son usage (l'état est global, une goroutine par test).
	reposeLaVeilleDuRepasseur()
	// ⚠ FAIT MESURÉ, et il concerne la mission : le tour de veille qui ne voit
	// AUCUN job plaçable ne réconcilie PAS. decideRepasseur (:33) compte les jobs
	// AVANT la passe, rend « rien », et passeDuRepasseur — qui porte
	// reconcilieLesBaux — n'est jamais appelé. Un bail expiré ne rend donc son job
	// à la file que par la route des baux (celle que battement et ouvrier frappent).
	// C'est elle que joue ce filet, comme sur le service.
	reconcilieLesBaux()
	if _, d := veilleDuRepasseurUneFois(); d <= 0 {
		t.Fatal("le second tour de veille n'a rien placé")
	}
	carte = carteVeilleDuRepasseur()
	if n, estEntier := carte["tentatives_courues"].(int); !estEntier || n != 0 {
		t.Errorf("tentatives_courues = %v, attendu l'entier 0 après la relance", carte["tentatives_courues"])
	}
	if n, estEntier := carte["essais"].(int); !estEntier || n != 2 {
		t.Errorf("essais = %v, attendu l'entier 2 après la relance", carte["essais"])
	}
	if carte["voie"] != voieRepasseurPlace {
		t.Errorf("voie = %v, attendu %q après la relance : la carte doit dire que le job est reparti", carte["voie"], voieRepasseurPlace)
	}
	if carte["dernier_job"] != jobID {
		t.Errorf("dernier_job = %v, attendu %q", carte["dernier_job"], jobID)
	}

	// TROISIEME FACE, la seule où « tentatives_courues » vaut autre chose que zéro :
	// l'ouvrier a DÉMARRÉ, le job est rendu à la file, et le tour de veille se
	// retient sur le plafond. La carte doit alors dire les deux à la fois : deux
	// réservations posées, UNE tentative courue. Sans ce cas, la clé neuve ne se
	// voit jamais non nulle et une casse qui l'efface passe inaperçue.
	if _, e := rapporteLeJob(jobID, evenementDemarre, "repasseur-riche", "l'ouvrier a démarré", nil, nil, nil, nil); e != nil {
		t.Fatalf("démarrer l'exécution : %s — %s", e.Code, e.Message)
	}
	for _, r := range listeDesBaux() {
		horlogeAvancee(t, r.ReservationID, -1)
	}
	// Le job est passé à « en cours » par le rapport : AUCUNE voie du dépôt ne le
	// rend à la file (cluster_bail.go:230 épargne un job qui court), donc la file se
	// pose à la main — même matière que TestLeRepasseurNeRelancePasAveuglement.
	j, _ := jobDuMagasin(jobID)
	j.Etat = jobEnFile
	if e := ecrireLeJob(j); e != nil {
		t.Fatalf("rendre le job à la file : %s", e.Code)
	}
	reposeLaVeilleDuRepasseur()
	veilleDuRepasseurUneFois()
	carte = carteVeilleDuRepasseur()
	if n, estEntier := carte["tentatives_courues"].(int); !estEntier || n != 1 {
		t.Errorf("tentatives_courues = %v, attendu l'entier 1 : l'exécution a un début, la carte doit le dire", carte["tentatives_courues"])
	}
	if n, estEntier := carte["essais"].(int); !estEntier || n != 2 {
		t.Errorf("essais = %v, attendu l'entier 2 : deux réservations ont été posées, le refus n'en ajoute aucune", carte["essais"])
	}
	if carte["voie"] != voieRepasseurRefuse {
		t.Errorf("voie = %v, attendu %q : un travail d'effets dont l'essai a couru se retient", carte["voie"], voieRepasseurRefuse)
	}
}

// TestLeRegistreEteintArreteLeRepasseur : le refus vient du juge du dépôt, pas
// d'une invention du répasseur.
func TestLeRegistreEteintArreteLeRepasseur(t *testing.T) {
	testHome(t)
	if err := activeRegistre(false); err != nil {
		t.Fatalf("éteindre le registre : %v", err)
	}
	decide := decideRepasseur(false, false, 4)
	if decide.Jouer {
		t.Errorf("le répasseur veut jouer registre éteint : %+v", decide)
	}
	if decide.Voie != voieRepasseurAucune {
		t.Errorf("voie = %q, attendu %q", decide.Voie, voieRepasseurAucune)
	}
	if !strings.Contains(decide.Avis, "registre") {
		t.Errorf("l'avis ne nomme pas le registre : %q", decide.Avis)
	}

	avis, dormir := veilleDuRepasseurUneFois()
	if !strings.Contains(avis, "registre") {
		t.Errorf("la veille rend %q, attendu un avis qui nomme le registre", avis)
	}
	if dormir <= 0 {
		t.Errorf("dormir = %v, attendu une attente : une veille qui refuse ne tourne pas à vide", dormir)
	}
}

// TestLeRepasseurSansJobEnFileLeDit : la file vide est un état, pas un silence.
func TestLeRepasseurSansJobEnFileLeDit(t *testing.T) {
	testHome(t)
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	decide := decideRepasseur(true, false, 0)
	if decide.Jouer {
		t.Errorf("le répasseur veut jouer sans job en file : %+v", decide)
	}
	if decide.Voie != voieRepasseurRien {
		t.Errorf("voie = %q, attendu %q", decide.Voie, voieRepasseurRien)
	}
	geste := passeDuRepasseur()
	if geste.Place || geste.JobID != "" {
		t.Errorf("la passe invente un placement sur file vide : %+v", geste)
	}
}

// TestLaGardeDePlafondSeProuveParSoustraction : la constante du plafond commande
// le geste. Sa valeur est le seul endroit qui borne la passe — retirer la borne
// laisse la passe placer toute la file d'un coup.
func TestLaGardeDePlafondSeProuveParSoustraction(t *testing.T) {
	testHome(t)
	if repasseurPlafondParPasse != 1 {
		t.Errorf("repasseurPlafondParPasse = %d, attendu 1 : une passe pose un job, la file avance à son tour suivant", repasseurPlafondParPasse)
	}
	if repasseurVeillePas <= 0 || repasseurReveilPlancher <= 0 {
		t.Errorf("les durées de la veille ne sont pas positives : pas %v, plancher %v", repasseurVeillePas, repasseurReveilPlancher)
	}
	if repasseurReveilPlancher > repasseurVeillePas {
		t.Error("le plancher de réveil dépasse le pas de veille : le plancher ne pourrait jamais se vérifier")
	}
	dormir := dormirDuRepasseur(decisionRepasseur{Dormir: 0})
	if dormir != repasseurVeillePas {
		t.Errorf("dormir = %v sur une décision sans durée, attendu le pas %v", dormir, repasseurVeillePas)
	}
	if got := dormirDuRepasseur(decisionRepasseur{Dormir: repasseurVeillePas * 4}); got != repasseurVeillePas {
		t.Errorf("dormir = %v, attendu le pas %v : la veille ne doit jamais dormir plus que son pas", got, repasseurVeillePas)
	}
	if got := dormirDuRepasseur(decisionRepasseur{Dormir: 1}); got != repasseurReveilPlancher {
		t.Errorf("dormir = %v, attendu le plancher %v : une veille sans sommeil ne doit pas tourner à vide", got, repasseurReveilPlancher)
	}
}

// reposeLaVeilleDuRepasseur : l'état de la veille est global (une goroutine par
// process), donc un test qui le lit au repos doit d'abord le reposer. La voie du
// battement fait de même (reposeLaVeille, cluster_battement_test.go:282).
func reposeLaVeilleDuRepasseur() {
	v := veilleRepasseur
	neuve := nouvelEtatVeilleDuRepasseur()
	v.verrou.Lock()
	defer v.verrou.Unlock()
	v.enCours, v.dernier, v.avis = false, time.Time{}, ""
	v.voie = neuve.voie
	v.placements, v.refus, v.tours = 0, 0, 0
	v.dernierJob, v.derniersEssais, v.derniersCourues = "", 0, 0
}

// TestLaCarteDuRepasseurSeLit : la carte rend ses compteurs, et ne date pas une
// horloge jamais partie.
func TestLaCarteDuRepasseurSeLit(t *testing.T) {
	testHome(t)
	reposeLaVeilleDuRepasseur()
	carte := carteVeilleDuRepasseur()
	brut, err := json.Marshal(carte)
	if err != nil {
		t.Fatalf("la carte du répasseur ne se marshall pas : %v", err)
	}
	for _, cle := range []string{"veille_en_marche", "voie", "dernier_placement", "dernier_job", cleEssaisDuRepasseur, cleCouruesRepasseur, "dernier_avis", "placements", "refus", "tours", "pas_de_la_veille", "plafond_par_passe"} {
		if _, present := carte[cle]; !present {
			t.Errorf("la carte ne rend pas %s : %s", cle, string(brut))
		}
	}
	if _, estBooleen := carte["veille_en_marche"].(bool); !estBooleen {
		t.Errorf("veille_en_marche = %v, attendu un booléen", carte["veille_en_marche"])
	}
	if carte["voie"] != voieRepasseurAucune {
		t.Errorf("voie au repos = %v, attendu %q", carte["voie"], voieRepasseurAucune)
	}
	if d, _ := carte["dernier_placement"].(string); d != "" {
		t.Errorf("dernier_placement = %q au repos, attendu une chaîne vide : formatée telle quelle, une horloge jamais partie afficherait « 01/01/0001 »", d)
	}
	if n, estEntier := carte["placements"].(int); !estEntier || n != 0 {
		t.Errorf("placements = %v au repos, attendu l'entier 0", carte["placements"])
	}
}

// TestLaCarteDuRepasseurAtteintLaRoute : la carte ne suffit pas, il faut la voie.
// Le GET des baux rend déjà le bilan du réconciliateur ; le répasseur s'y publie,
// sans clé nouvelle sur les clés existantes.
// TestLaCarteDuRepasseurAtteintLaRoute : la carte ne suffit pas, il faut la voie.
// La voie est le POST ?reconcilier=1, celui qui rend déjà le bilan du réconciliateur
// (cluster_bail_route.go:61-62) — le GET, lui, ne rend que la liste des baux.
// Les clés sont nommées en LITTÉRAUX JSON : le 13/12, un filet qui nommait la
// constante Go laissait vert un renommage de sa valeur, et le JS lit le littéral.
func TestLaCarteDuRepasseurAtteintLaRoute(t *testing.T) {
	testHome(t)
	reposeLaVeilleDuRepasseur()
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	rendu := appeleLaRouteDesBaux(t, http.MethodPost, "/api/cluster/leases?reconcilier=1")
	if rendu.Code != http.StatusOK {
		t.Fatalf("POST reconcilier : %d : %s", rendu.Code, rendu.Body.String())
	}
	var corps map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &corps); err != nil {
		t.Fatalf("relire la réponse : %v", err)
	}
	carte, estObjet := corps["repasseur"].(map[string]any)
	if !estObjet {
		t.Fatalf("la voie du réconciliateur ne rend pas « repasseur » en objet : %s", rendu.Body.String())
	}
	if carte["voie"] != voieRepasseurAucune {
		t.Errorf("voie rendue par la route = %v, attendu %q au repos", carte["voie"], voieRepasseurAucune)
	}
	for _, cle := range []string{"veille_en_marche", "dernier_placement", "dernier_job", "essais", "tentatives_courues", "placements", "refus", "tours", "pas_de_la_veille", "plafond_par_passe"} {
		if _, presente := carte[cle]; !presente {
			t.Errorf("la carte du répasseur publiée par la route ne rend pas %s : %s", cle, rendu.Body.String())
		}
	}
	// Les clés d'avant ne bougent pas : le répasseur s'ajoute, il ne déplace rien.
	for _, cle := range []string{"baux_total", "emetteur", "horodatage", "nombre_purges"} {
		if _, presente := corps[cle]; !presente {
			t.Errorf("la clé %s a disparu de la voie du réconciliateur", cle)
		}
	}
}

// TestLeRepasseurNeContournePasLaValidation : le répasseur passe par placeLeJob,
// donc par validationDuJob. Un job en file mal formé se refuse, et le code du
// dépôt remonte dans l'avis — le répasseur ne s'invente pas ses propres règles.
func TestLeRepasseurNeContournePasLaValidation(t *testing.T) {
	testHome(t)
	if err := activeRegistre(true); err != nil {
		t.Fatalf("allumer le registre : %v", err)
	}
	noeudVivantEtBattu(t, "repasseur-riche", []*int{intPtr(12000)}, nil)
	j := jobNeuf("tester", "demande-repasseur", "idem-repasseur")
	j.JobID = identifiantDuJob("job")
	j.TimeoutS = 600
	j.Target = nil
	j.Etat = jobEnFile
	if e := ecrireLeJob(j); e != nil {
		t.Fatalf("écrire le job sans opération : %s", e.Code)
	}

	geste := passeDuRepasseur()
	if geste.Place {
		t.Fatalf("le répasseur a placé un job sans opération")
	}
	if !strings.Contains(geste.Motif, codeJobSansOperation) {
		t.Errorf("l'avis du refus ne nomme pas le code du magasin (%q) : %q", codeJobSansOperation, geste.Motif)
	}
	if n := len(listeDesBaux()); n != 0 {
		t.Errorf("%d baux écrits pour un job refusé, attendu 0", n)
	}
}

// TestLaVeilleDuRepasseurEstBrancheeAuLancement : sans appelant, tout
// cluster_repasseur.go est du code mort — exactement le défaut qu'il répare.
func TestLaVeilleDuRepasseurEstBrancheeAuLancement(t *testing.T) {
	// Le 16/12, l'appel a déménagé dans armerLesVeillesDuCluster (cluster_battement.go),
	// l'enveloppe que les trois voies armées appellent. Le filet juge toujours la
	// même chose : la boucle est appelée UNE fois, sync.Once n'est pas contourné.
	brut, err := os.ReadFile("cluster_battement.go")
	if err != nil {
		t.Fatalf("relire cluster_battement.go : %v", err)
	}
	appels := 0
	for _, ligne := range strings.Split(string(brut), "\n") {
		if appeleeHorsCommentaire(ligne, "demarrerVeilleDuRepasseur()") {
			appels++
		}
	}
	if appels != 1 {
		t.Errorf("l'horloge du répasseur est appelée %d fois hors commentaires, attendu 1 : à zéro, le magasin des jobs ne répasse jamais (le défaut des neuf jobs en file du 15/12) ; à deux, sync.Once est contourné", appels)
	}
}

// TestLeRouteurDuRepasseurEstNomme : le geste passe par le répasseur du dépôt
// (emetteurRepasseur), pas par un émetteur inventé. Le littéral est nommé SANS
// son espacement : un réalignement gofmt ne doit pas faire rougir ce filet.
func TestLeRouteurDuRepasseurEstNomme(t *testing.T) {
	brut, err := os.ReadFile("cluster_allocation_geste.go")
	if err != nil {
		t.Fatalf("relire cluster_allocation_geste.go : %v", err)
	}
	if !strings.Contains(string(brut), `emetteurRepasseur`) || !strings.Contains(string(brut), `"hub-repasseur"`) {
		t.Error("l'émetteur « hub-repasseur » n'est plus nommé dans le geste d'allocation : ce nom attendait son appelant depuis le dépôt, le répasseur doit l'employer")
	}
	source, err := os.ReadFile("cluster_repasseur.go")
	if err != nil {
		t.Fatalf("relire cluster_repasseur.go : %v", err)
	}
	for _, attendu := range []string{"placeLeJob(", "reconcilieLesBaux()", "trierLesJobsPourLaVue(", "relanceAutorisee(", "listeDesBaux()", "registreEteint()"} {
		if !strings.Contains(string(source), attendu) {
			t.Errorf("le répasseur ne réutilise pas %s : il se donnerait ses propres règles et contredirait le magasin", attendu)
		}
	}
}
