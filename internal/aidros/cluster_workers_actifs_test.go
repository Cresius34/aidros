package aidros

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Filets de la rubrique ⑩ « workers actifs » de la MISSION 07 du cahier (l.666),
// jouée sur la détection : la liste des ressources nomme onze puces, dont
// « workers actifs » (l.666), tandis que la section INTERFACE (l.719-728) n'en
// énumère QUE SEPT et ne le nomme pas. Cette tranche juge donc la DONNÉE du
// magasin, rendue par la vue matérielle, et sa ligne d'écran.
//
// Le contrat portait le type depuis le dépôt du cluster : ClusterWorker
// (contracts.go:97). « git grep ClusterWorker » ne rendait QUE quatre lignes le
// 14/12 ~14h : sa définition, sa RÉEXPORTATION (cluster_contrats_reexport.go:54)
// et deux lignes de tests des contrats (cluster_contracts_test.go:19,114). Zéro
// emploi de production : le trou du 10/12 (pilote, architecture), du 11/12
// (modèles), du 13/12 au matin (stockage), du 13/12 après-midi (moteurs actifs)
// et du 14/12 midi (compte des tâches), joué une SIXIÈME fois — contrat conforme,
// donnée jamais née.
//
// ⭐ CEQU'UN WORKER EST ICI, lu avant d'écrire : une EXÉCUTION OUVERTE. Le geste
// du rapport l'écrit (cluster_rapport_geste.go:224-250) : NodeID, Debut, Etat
// « en-cours », et « Fin » vide ; la fermeture pose « Fin » (:256-257). Le dépôt
// sait déjà dire ce qui court — executionOuverteDuJob (:77-90) — et la voie est
// joignable : web_server.go:202 branche /api/cluster/rapport. Donc jobEnCours
// n'est pas une chaîne que le linker emporte sans l'atteindre (la nuance de la
// preuve par les octets, mission 04).
//
// CE QUE CETTE TRANCHE NE FAIT PAS, et pourquoi : elle ne construit PAS l'objet
// ClusterWorker. Deux de ses champs n'ont AUCUNE matière première dans le dépôt —
// WorkerID (rien n'identifie un exécutant, l'ExecutionID change à chaque
// tentative : identifiantDuJob:221-223) et Moteur (le bail porte un GpuID, pas un
// moteur). Or WorkerID est rendu SANS omitempty : le remplir aurait exigé
// d'INVENTER un identifiant, ce que la règle du 9/12 (« l'absence reste
// l'absence ») interdit. NodeHeartbeat (contracts.go:252-267) n'a aucune place
// pour des workers : les PUBPLIER serait changer le protocole, ce qui regarde
// Julien, pas une finition. La vue du Hub CALCULE donc depuis le magasin, comme
// taches_du_magasin le fait déjà (:218-225).
//
// ⚠ LES ATTENTES DE CETTE PAGE SONT DES ENSEMBLES, JAMAIS UN ORDRE. job_id et
// execution_id portent six octets de hasard (identifiantDuJob:221-223) : le 12/12
// a payé un tri assis sur un identifiant tiré, qui passait une fois et rougissait
// deux. Le tri posé ici s'ancre sur « depuis » puis « job_id » pour être
// stable à l'AFFICHAGE ; il n'est pas une garantie que deux jobs nés dans la
// même seconde se suivent dans un ordre connu.

// workerEnMarche : un job reçu PUIS fait courir par la voie de production, le
// geste du rapport. Écrire l'exécution à la main aurait jugé ma fixture, pas la
// voie (la leçon du 8/12) : ici l'exécution naît de rapporteLeJob, avec son nœud,
// sa tentative et son horodatage posés par le dépôt.
func workerEnMarche(t *testing.T, operation, noeud string) string {
	t.Helper()
	j := jobNeuf(operation, "demande-worker", "")
	j.JobID = identifiantDuJob("job")
	if e := ecrireLeJob(j); e != nil {
		t.Fatalf("écrire le job : %s — %s", e.Code, e.Message)
	}
	if _, e := rapporteLeJob(j.JobID, evenementDemarre, noeud, "la sonde démarre", nil, nil, nil, nil); e != nil {
		t.Fatalf("démarrer l'exécution de %s : %s — %s", j.JobID, e.Code, e.Message)
	}
	return j.JobID
}

// TestUneExecutionOuverteFaitUnWorkerActif : le critère de la rubrique. Ni le rôle
// du nœud, ni sa capacité, ni son bail : ce qui court.
func TestUneExecutionOuverteFaitUnWorkerActif(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	jobID := workerEnMarche(t, "sonde.executer", "poste-qui-travaille")

	lignes := workersDuMagasin()
	if len(lignes) != 1 {
		t.Fatalf("le magasin rend %d workers, attendu 1 : %v", len(lignes), lignes)
	}
	ligne := lignes[0]
	if nom, _ := ligne["node_id"].(string); nom != "poste-qui-travaille" {
		t.Errorf("le worker rend node_id %q, attendu le nœud du rapport : le nom vient d'ailleurs", nom)
	}
	if nom, _ := ligne["job_id"].(string); nom != jobID {
		t.Errorf("le worker rend job_id %q, attendu %q", nom, jobID)
	}
	if etat, _ := ligne["etat"].(string); etat != jobEnCours {
		t.Errorf("le worker rend etat %q, attendu %q", etat, jobEnCours)
	}
	if op, _ := ligne["operation"].(string); op != "sonde.executer" {
		t.Errorf("le worker rend operation %q : l'opération du job n'arrive pas jusqu'au worker", op)
	}
	if depuis, _ := ligne["depuis"].(string); strings.TrimSpace(depuis) == "" {
		t.Error("le worker ne rend pas « depuis » : la date du début est posée par le geste, son absence serait une perte en route")
	}
	if exec, _ := ligne["execution_id"].(string); strings.TrimSpace(exec) == "" {
		t.Error("le worker ne rend pas son execution_id : rien à retrouver depuis l'écran")
	}
}

// TestUnJobEnFileNeFaitAucunWorker : LE filet d'absence de la rubrique. Ce poste a
// neuf jobs en file dans son magasin : si « workers actifs » comptait les jobs, la
// rubrique afficherait neuf exécutants sur une machine qui n'en exécute aucun.
// Compter les jobs est exactement la faute que le filet du 5/12 nommait déjà pour
// la rubrique « tâches » (cluster_vue_materielle_test.go:333-341).
func TestUnJobEnFileNeFaitAucunWorker(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	jobsAuMagasin(t, 3)

	if n := len(workersDuMagasin()); n != 0 {
		t.Errorf("trois jobs en file font %d workers, attendu 0 : un job en file n'exécute encore rien", n)
	}
}

// TestUneExecutionFermeEteintLeWorker : la fin du travail doit se voir. Le geste
// pose « Fin » à l'achèvement (cluster_rapport_geste.go:256-257) ; un worker qui
// resterait affiché après son propre « completed » gonflerait la rubrique, et la
// mission 06 (relance) n'aurait plus de borne entre « fini » et « encore occupé ».
func TestUneExecutionFermeEteintLeWorker(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	jobID := workerEnMarche(t, "sonde.achever", "poste-qui-travaille")
	if n := len(workersDuMagasin()); n != 1 {
		t.Fatalf("avant la clôture : %d workers, attendu 1", n)
	}

	resultat := map[string]any{"ok": true}
	if _, e := rapporteLeJob(jobID, evenementAcheve, "poste-qui-travaille", "la sonde achève", nil, resultat, nil, nil); e != nil {
		t.Fatalf("achever %s : %s — %s", jobID, e.Code, e.Message)
	}
	if n := len(workersDuMagasin()); n != 0 {
		t.Errorf("après l'achèvement : %d workers, attendu 0 : l'exécution fermée compte encore comme un exécutant", n)
	}
}

// TestDeuxNoeudsRendentDeuxComptesSepares : ce poste ne PEUT pas montrer la
// séparation (Agent et Hub y partagent le magasin, la leçon du 14/12 midi) ; deux
// nœuds dans le magasin, si. Sans ce filet, la rubrique compterait des workers sans
// jamais dire SUR QUI ils travaillent.
func TestDeuxNoeudsRendentDeuxComptesSepares(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	workerEnMarche(t, "sonde.un", "poste-alpha")
	workerEnMarche(t, "sonde.deux", "poste-beta")

	lignes := workersDuMagasin()
	if len(lignes) != 2 {
		t.Fatalf("deux nœuds qui travaillent font %d workers, attendu 2", len(lignes))
	}
	noeuds := map[string]bool{}
	operations := map[string]bool{}
	for _, l := range lignes {
		if nom, _ := l["node_id"].(string); nom != "" {
			noeuds[nom] = true
		}
		if op, _ := l["operation"].(string); op != "" {
			operations[op] = true
		}
	}
	if len(noeuds) != 2 {
		t.Errorf("les workers nomment %d nœuds distincts, attendu 2 : %v", len(noeuds), noeuds)
	}
	if len(operations) != 2 {
		t.Errorf("les workers nomment %d opérations distinctes, attendu 2 : %v", len(operations), operations)
	}
}

// TestUneReouvertureNeDedoublePasLeWorker : ce que le dépôt FAIT vraiment à un
// second départ, lu avant d'écrire (cluster_rapport_geste.go:218-221) : si une
// exécution est déjà ouverte, le geste la RETOURNE et n'ouvre rien — pas de
// seconde tentative. `prochaineTentativeDuJob` (:92) ne préside donc une
// tentative que quand aucune exécution ne court : deux exécutions ouvertes d'un
// même job ne s'atteignent pas par la voie du rapport. Le filet juge la
// CONSÉQUENCE pour la rubrique : un job qui redémarre son compte rendu reste UN
// exécutant, et le worker garde la tentative posée par le premier départ.
func TestUneReouvertureNeDedoublePasLeWorker(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	j := jobNeuf("sonde.relancer", "demande-relance", "")
	j.JobID = identifiantDuJob("job")
	if e := ecrireLeJob(j); e != nil {
		t.Fatalf("écrire le job : %s", e.Code)
	}
	for _, message := range []string{"premier départ", "second départ"} {
		if _, e := rapporteLeJob(j.JobID, evenementDemarre, "poste-qui-travaille", message, nil, nil, nil, nil); e != nil {
			t.Fatalf("départ %q : %s — %s", message, e.Code, e.Message)
		}
	}

	lignes := workersDuMagasin()
	if len(lignes) != 1 {
		t.Fatalf("un job qui rouvre son compte rendu fait %d workers, attendu 1 : un job n'occupe pas deux exécutants", len(lignes))
	}
	if n, _ := lignes[0]["tentative"].(int); n != 1 {
		t.Errorf("le worker rend la tentative %d, attendu 1 : le geste retourne l'exécution ouverte, il n'en ouvre pas une seconde", n)
	}
}

// TestLesWorkersTraversentLaVueEnJson : la vue jugée en JSON REÇU, pas en table
// Go (la leçon du 31/10 : un test qui vérifie la table Go et non le JSON reçu ne
// teste rien — « fits: null » est mort exactement là). Et un ensemble vide doit
// rester un ENSEMBLE VIDE : « workers » est une liste, une nil devenirait null à
// l'écran, l'écart du 31/10 rejoué.
func TestLesWorkersTraversentLaVueEnJson(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	workerEnMarche(t, "sonde.vue", "poste-qui-travaille")

	brut, err := json.Marshal(materielDuCluster([]map[string]any{
		{cleMateriel: map[string]any{cleCartes: []map[string]any{{"gpu_id": "g1"}}}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var rendu map[string]any
	if err := json.Unmarshal(brut, &rendu); err != nil {
		t.Fatal(err)
	}
	// ⚠ Ces nombres se relisent en float64, JAMAIS par entierDeLaCle : un
	// aller-retour JSON rend un float64 (la leçon du 11/12, « cpu_coeurs_logiques =
	// 0 » sur une vue juste). entierDeLaCle refuse le float64 (vue:51) — il juge la
	// vue EN MÉMOIRE, là où la route la construit ; ici c'est le réseau qui parle.
	nombreDeLaCle := func(cle string) (int, bool) {
		v, presente := rendu[cle]
		n, nombre := v.(float64)
		return int(n), presente && nombre
	}
	liste, presente := rendu[cleWorkers]
	if !presente {
		t.Fatalf("la vue matérielle n'a pas de clé %q : %s", cleWorkers, brut)
	}
	ouvres, _ := liste.([]any)
	if len(ouvres) != 1 {
		t.Errorf("la vue rend %d workers en JSON, attendu 1 : %s", len(ouvres), brut)
	}
	if total, ok := nombreDeLaCle(cleWorkersTotal); !ok || total != 1 {
		t.Errorf("la vue rend %q = %v, attendu 1", cleWorkersTotal, rendu[cleWorkersTotal])
	}
	if n, _ := nombreDeLaCle(cleWorkersNoeuds); n != 1 {
		t.Errorf("la vue rend %q = %v, attendu 1 : le nombre de nœuds qui travaillent ne suit pas", cleWorkersNoeuds, rendu[cleWorkersNoeuds])
	}
	if ops, _ := rendu[cleWorkersOperations].([]any); len(ops) != 1 || ops[0] != "sonde.vue" {
		t.Errorf("la vue rend %q = %v, attendu [\"sonde.vue\"]", cleWorkersOperations, rendu[cleWorkersOperations])
	}
}

// TestUnMagasinSansWorkerRendUnEnsembleVide : l'absence d'un exécutant se peint
// « aucun », pas « rien à afficher ». Un nil devenu null à l'écran est l'écart du
// 31/10 ; et le contrat des contrats l'a écrit pour un type voisin
// (cluster_contracts_test.go:114-118), la vue lui doit la même tenue.
func TestUnMagasinSansWorkerRendUnEnsembleVide(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	jobsAuMagasin(t, 2)

	brut, err := json.Marshal(materielDuCluster([]map[string]any{{cleMateriel: map[string]any{}}}))
	if err != nil {
		t.Fatal(err)
	}
	var rendu map[string]json.RawMessage
	if err := json.Unmarshal(brut, &rendu); err != nil {
		t.Fatal(err)
	}
	objet, presente := rendu[cleWorkers]
	if !presente {
		t.Fatalf("la vue omet %q sur un magasin sans worker : %s", cleWorkers, brut)
	}
	if string(objet) != "[]" {
		t.Errorf("un magasin sans worker rend %q, attendu [] : une liste vide doit rester une liste vide", objet)
	}
}

// TestLaCleJSONDesWorkersEstNommeeEnLitteral : le trou du 13/12, joué d'avance.
// Les filets ci-dessus nomment la CONSTANTE Go (cleWorkers) : changer sa VALEUR —
// « workers » devenant « executants » — les laisserait verts, et le JS, qui lit le
// littéral, cesserait de rien afficher. Le 13/12 a payé ce trou pour
// « moteurs_actifs » ; le filet du 13/12 nomme le littéral, celui-ci aussi. La clé
// du RÉSEAU se juge par ce que le JSON rend, pas par le nom que le Go lui donne.
func TestLaCleJSONDesWorkersEstNommeeEnLitteral(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	workerEnMarche(t, "sonde.litteral", "poste-qui-travaille")

	brut, err := json.Marshal(materielDuCluster([]map[string]any{{cleMateriel: map[string]any{}}}))
	if err != nil {
		t.Fatal(err)
	}
	var rendu map[string]json.RawMessage
	if err := json.Unmarshal(brut, &rendu); err != nil {
		t.Fatal(err)
	}
	for _, cle := range []string{"workers", "workers_total", "workers_noeuds", "workers_operations"} {
		if _, presente := rendu[cle]; !presente {
			t.Errorf("le JSON de la vue n'a pas la clé %q : le JS la lit en littéral, un renommage de la constante Go le tairait — %s", cle, brut)
		}
	}
	// Les clés d'UNE LIGNE de worker, nommées en littéral pour la même raison. La
	// liste des cinq est celle que carteDuWorker pose SANS condition (:260-266) ;
	// « depuis », « operation » et « progression_pct » sont conditionnels et ne
	// sont pas comptés ici. ⚠ « worker_id » n'y est PAS, et c'est voulu : rien dans
	// le dépôt n'identifie un exécutant au-delà de son execution_id, et l'inventer
	// aurait enfreint la règle du 9/12. Mon premier jet l'assertait, écrit d'après
	// mon intention : le banc l'a dit, en rouge, dès la base.
	for _, cle := range []string{"node_id", "job_id", "etat", "execution_id", "tentative"} {
		if n := strings.Count(string(brut), `"`+cle+`"`); n != 1 {
			t.Errorf("la ligne d'un worker rend %q %d fois, attendu 1 — %s", cle, n, brut)
		}
	}
}

// TestLeCritiereDuDepotEstEmploye : le critère « ce qui court » est celui du
// dépôt, pas un critère inventé par la vue. executionOuverteDuJob nomme déjà la
// règle (Fin vide, tentative la plus haute) ; un second critère écrit à la main
// dans la vue divergerait du geste sans qu'aucun filet le voie (la règle du 22/11 :
// un symbole écrit et jamais appelé est du code mort, et ici l'inverse — deux
// voies qui jugent la même chose séparément).
func TestLeCritiereDuDepotEstEmploye(t *testing.T) {
	brut, err := os.ReadFile("cluster_vue_materielle.go")
	if err != nil {
		t.Fatalf("lire cluster_vue_materielle.go : %v", err)
	}
	corps := corpsFonction(t, string(brut), "func executionsOuvertesDuMagasin() map[string]JobExecution {")
	if !strings.Contains(corps, "executionOuverteDuJob(") {
		t.Error("la vue ne demande plus au dépôt quelle exécution court : elle aurait son propre critère, et les deux divergeraient")
	}
	if strings.Contains(corps, `ex.Fin`) {
		t.Error("la vue juge « Fin » elle-même au lieu d'appeler executionOuverteDuJob : le critère serait écrit deux fois")
	}
}

// TestLeServiceDesWorkersEstBrancheALaVue : le maillon du milieu. Sans ce filet,
// retirer l'appel de materielDuCluster aurait laissé la fabrique et le JS verts.
func TestLeServiceDesWorkersEstBrancheALaVue(t *testing.T) {
	brut, err := os.ReadFile("cluster_vue_materielle.go")
	if err != nil {
		t.Fatalf("lire cluster_vue_materielle.go : %v", err)
	}
	corps := corpsFonction(t, string(brut), "func materielDuCluster(lignes []map[string]any) map[string]any {")
	if !strings.Contains(corps, "workersDuMagasin()") {
		t.Error("materielDuCluster n'appelle plus la voie des workers : la donnée ne quitterait jamais le magasin")
	}
	if !strings.Contains(corps, "out[cleWorkers]") {
		t.Errorf("la vue ne range pas la liste sous %q", cleWorkers)
	}
	travail := corpsFonction(t, string(brut), "func workersDuMagasin() []map[string]any {")
	if !strings.Contains(travail, "moteurEnService(") {
		t.Error("workersDuMagasin ne demande plus au dépôt si le job occupe encore un moteur : un job clos compterait comme un exécutant")
	}
}

// TestLaVuePeintLesWorkers : l'écran. La ligne matérielle du cluster doit lire le
// compte des workers et l'appeler par sa clé ; et la garde « rien à peindre » doit
// compter les workers, sinon un poste qui n'a QUE des exécutants rendrait le
// message « aucune donnée matérielle » au-dessus de ses workers.
func TestLaVuePeintLesWorkers(t *testing.T) {
	testHome(t)
	vue := sourceJs(t, "13c-cluster.js")

	ligne := regexpDeLaLigne(t, vue, "ligneMaterielCluster")
	if !strings.Contains(ligne, "m.workers_total") {
		t.Error("la ligne matérielle du cluster ne lit plus m.workers_total : la rubrique resterait à l'écran sans la donnée")
	}
	if !strings.Contains(ligne, "cluster.workers_summary") {
		t.Error("la ligne matérielle du cluster n'appelle plus la clé cluster.workers_summary : le compte serait lu sans être écrit")
	}
	if !strings.Contains(ligne, "workers_noeuds") {
		t.Error("la ligne ne nomme pas le nombre de nœuds qui travaillent : la rubrique dirait combien, jamais où")
	}
	// La garde d'absence se juge sur la CONDITION qui mène au message, ligne par
	// ligne : « workers » vit aussi dans la déclaration « const workers = … » qui
	// précède, donc une recherche dans la région la satisfait sans regarder la
	// garde (la leçon du 11/12, une chaîne qui vit à deux endroits). C6 l'a prouvé
	// en rendant muet mon premier jet.
	lignesJs := strings.Split(ligne, "\n")
	indexDuVide := -1
	for k, x := range lignesJs {
		if strings.Contains(x, "mat_none") {
			indexDuVide = k
			break
		}
	}
	if indexDuVide < 1 {
		t.Fatal("la ligne matérielle du cluster ne connaît plus le message « aucune donnée matérielle », ou sa condition n'est plus sur la ligne qui le précède : le filet ne peut plus la juger")
	}
	if condition := lignesJs[indexDuVide-1]; !strings.Contains(condition, "!workers") {
		t.Errorf("la condition de garde est %q : elle ignore les workers, un poste qui n'a que des exécutants rendrait le message de vide", strings.TrimSpace(condition))
	}
}

// TestLaCleDesWorkersEstDansLesSeptLangues : la clé que l'écran appelle doit
// exister dans les SEPT langues du dictionnaire, sinon l'interface affiche la clé
// en toutes lettres. Le 7/12 et le 12/12 ont payé des filets à liste fermée ; le
// dépôt a ses aides (languesDuDictionnaire, blocsDeLangue, clesDeFamille), le
// filet des bulles du 12/12 en est le modèle, je ne réinvente pas le découpage.
func TestLaCleDesWorkersEstDansLesSeptLangues(t *testing.T) {
	blocs := blocsDeLangue(t, sourceJs(t, "00a-i18n-data.js"))
	if n := len(languesDuDictionnaire); n != 7 {
		t.Fatalf("le dictionnaire du dépôt rend %d langues, attendu 7 : la liste a bougé, le filet doit la suivre", n)
	}
	for _, langue := range languesDuDictionnaire {
		if !clesDeFamille(t, blocs[langue], "cluster")["cluster.workers_summary"] {
			t.Errorf("%s : cluster.workers_summary absente, la ligne des workers afficherait la clé en toutes lettres", langue)
		}
	}
}
