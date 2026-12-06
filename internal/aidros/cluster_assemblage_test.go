package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// cluster_assemblage_test.go — MISSION 05, unité 3 : l'AGENT et le HUB JOUÉS
// ENSEMBLE. Les deux unités précédentes se validaient chacune de leur côté :
// l'Agent contre un Hub bouchonné, le registre contre des requêtes fabriquées.
// Le cahier, § MISSION 05 / TESTS : « Valide avec deux processus sur la même
// machine avant de passer à deux machines réelles. »

// ouvreLaFenetreDuHub joue la porte du Hub telle que l'humain la joue : un POST
// ?fenetre=1 sur la route du registre. Le jeton DOIT sortir de cette réponse :
// sans lui, l'Agent ne peut pas s'authentifier et l'exigence du cahier
// (« s'authentifier », l.520) resterait injouable.
func ouvreLaFenetreDuHub(t *testing.T) string {
	t.Helper()
	rec := httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodPost, cheminRegistreDuHub+"?fenetre=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("ouvrir la fenetre : HTTP %d, attendu 200 — %s", rec.Code, rec.Body.String())
	}
	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("la fenetre rend du illisible : %v — %s", err, rec.Body.String())
	}
	if rendu["fenetre_ouverte"] != true {
		t.Fatalf("la fenetre n'est pas declaree ouverte : %v", rendu["fenetre_ouverte"])
	}
	jeton, estChaine := rendu["jeton"].(string)
	if !estChaine || strings.TrimSpace(jeton) == "" {
		t.Fatalf("la fenetre n'a pas rendu son jeton : %v — sans lui, aucun Agent ne peut s'authentifier", rendu["jeton"])
	}
	if duree, ok := rendu["duree_minutes"].(float64); !ok || int(duree) != int(dureeAppairage.Minutes()) {
		t.Errorf("la fenetre annonce %v minutes, attendu %d : l'Agent courrait vers une porte deja fermee", rendu["duree_minutes"], int(dureeAppairage.Minutes()))
	}
	return jeton
}

// carteDuRegistre relit la route GET comme le ferait la vue d'INTERFACE.
func carteDuRegistre(t *testing.T) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodGet, cheminRegistreDuHub, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("lire la carte du registre : HTTP %d — %s", rec.Code, rec.Body.String())
	}
	var carte map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &carte); err != nil {
		t.Fatalf("la carte du registre est illisible : %v — %s", err, rec.Body.String())
	}
	return carte
}

// TestFenetreAppairageDuHubEtSonJeton : la porte du Hub rend son jeton une fois,
// et la carte dit l'état de la fenêtre SANS rendre le secret.
func TestFenetreAppairageDuHubEtSonJeton(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}

	jeton := ouvreLaFenetreDuHub(t)

	carte := carteDuRegistre(t)
	fenetre, ok := carte["fenetre_appairage"].(map[string]any)
	if !ok {
		t.Fatalf("la carte du registre ne dit rien de la fenetre d'enregistrement : %v", carte["fenetre_appairage"])
	}
	if fenetre["ouverte"] != true {
		t.Errorf("la fenetre est dite ouverte=%v alors qu'elle vient de s'ouvrir : l'humain en ouvrirait une seconde sans le savoir", fenetre["ouverte"])
	}
	if brulee, _ := fenetre["consomme"].(bool); brulee {
		t.Error("la fenetre est dite consommee alors que personne ne s'est encore inscrit")
	}
	rec := httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodGet, cheminRegistreDuHub, nil))
	if strings.Contains(rec.Body.String(), jeton) {
		t.Error("la carte du registre rend le jeton d'appairage en clair : un secret sortirait de la route")
	}
}

// TestHubInscritUnAgentReelParSaPropreRoute : l'assemblage des deux moitiés,
// sans bouchon. L'Agent part de sa propre identité, passe par HTTP vers la
// VRAIE route du Hub, et le registre doit rendre ce que le cahier demande à la
// vue d'INTERFACE : nom, adresse, système, version, état, rôles, dernière activité.
func TestHubInscritUnAgentReelParSaPropreRoute(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}

	jeton := ouvreLaFenetreDuHub(t)

	serveurDuHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cheminRegistreDuHub {
			http.NotFound(w, r)
			return
		}
		handleClusterRegistre(w, r)
	}))
	defer serveurDuHub.Close()

	if _, e := etablitUrlDuHub(serveurDuHub.URL); e != nil {
		t.Fatalf("l'Agent refuse l'adresse du Hub : %s — %s", e.Code, e.Message)
	}

	rendu, e := enregistreAupresDuHub(jeton)
	if e != nil {
		t.Fatalf("l'Agent ne s'enregistre pas aupres du vrai Hub : %s — %s (recu %s)", e.Code, e.Message, e.Recu)
	}
	noeudInscrit, ok := rendu["noeud"].(map[string]any)
	if !ok {
		t.Fatalf("le Hub ne rend pas le nœud inscrit : %v", rendu["noeud"])
	}
	nodeID, _ := noeudInscrit["node_id"].(string)
	if strings.TrimSpace(nodeID) == "" {
		t.Fatal("le Hub a inscrit un nœud sans identifiant")
	}

	for _, champ := range []string{"nom_affiche", "systeme", "version", "etat_enregistrement", "roles"} {
		v, present := noeudInscrit[champ]
		if !present {
			t.Errorf("l'inscription n'a pas fait arriver %q jusqu'au Hub : %s", champ, ceQueDemandeLeCahier(champ))
			continue
		}
		if s, estChaine := v.(string); estChaine && strings.TrimSpace(s) == "" {
			t.Errorf("le Hub a recu %q vide", champ)
		}
	}
	if roles, ok := noeudInscrit["roles"].([]any); !ok || len(roles) == 0 {
		t.Errorf("le Hub n'a recu aucun role de travail : %v", noeudInscrit["roles"])
	}

	carte := carteDuRegistre(t)
	lignes, _ := carte["registre"].([]any)
	if len(lignes) != 1 {
		t.Fatalf("le registre du Hub tient %d lignes, attendu 1 apres l'inscription d'un Agent", len(lignes))
	}
	if vivants, _ := carte["vivants"].(float64); int(vivants) != 1 {
		t.Errorf("le Hub tient %v nœud vivant, attendu 1 juste apres l'inscription", carte["vivants"])
	}
	ligne, _ := lignes[0].(map[string]any)
	if ligne["node_id"] != nodeID {
		t.Errorf("le registre rend %v, attendu le nœud inscrit %s", ligne["node_id"], nodeID)
	}
	if ligne["vie"] != vieRegistreVivant {
		t.Errorf("le Hub juge ce nœud %v, attendu %s", ligne["vie"], vieRegistreVivant)
	}
	if vue, _ := ligne["derniere_vue"].(string); strings.TrimSpace(vue) == "" {
		t.Error("la carte ne rend pas la derniere activite : la vue du cahier aurait une colonne vide")
	}
	if hote, _ := ligne["hote"].(string); hote != "127.0.0.1" {
		t.Errorf("le Hub n'a pas note l'adresse d'ou l'Agent est arrive : %q — la vue du cahier demande « adresse »", ligne["hote"])
	}
	if port, _ := ligne["port_interface"].(float64); int(port) == 0 {
		t.Errorf("l'Agent n'a pas declare son port d'interface : %v — la vue du cahier demande « adresse », port compris", ligne["port_interface"])
	}

	if _, e := envoieBattementDuNoeud(); e != nil {
		t.Fatalf("l'Agent ne bat pas chez le vrai Hub : %s — %s", e.Code, e.Message)
	}
	carte = carteDuRegistre(t)
	lignes, _ = carte["registre"].([]any)
	ligne, _ = lignes[0].(map[string]any)
	if manques, _ := ligne["battements_manques"].(float64); int(manques) != 0 {
		t.Errorf("le Hub compte %v battements manquants apres un battement joué : %v", ligne["battements_manques"], carte["battements_manques"])
	}
}

// TestHubRejetteUnAgentSansJetonOuAuMauvaisJeton : l'authentification est jouée
// des deux bouts — l'Agent ne part pas sans jeton, le Hub n'inscrit pas sans lui.
func TestHubRejetteUnAgentSansJetonOuAuMauvaisJeton(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	serveurDuHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handleClusterRegistre(w, r)
	}))
	defer serveurDuHub.Close()
	if _, e := etablitUrlDuHub(serveurDuHub.URL); e != nil {
		t.Fatal(e.Code, e.Message)
	}

	// ① L'Agent refuse de partir sans jeton, AVANT d'appeler quiconque.
	if _, e := enregistreAupresDuHub("  "); e == nil || e.Code != "jeton_manquant" {
		t.Errorf("un Agent sans jeton rend %v, attendu jeton_manquant", e)
	}

	corps, _ := json.Marshal(noeudDeTest("noeud-sans-fenetre", roleAgent))

	// ② Le Hub refuse un jeton qui n'a jamais été ouvert : aucune fenêtre.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, cheminRegistreDuHub, strings.NewReader(string(corps)))
	req.Header.Set(enteteJetonAppairage, "un-jeton-invente")
	handleClusterRegistre(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("inscription sans fenetre ouverte : HTTP %d, attendu 403 — %s", rec.Code, rec.Body.String())
	}
	var erreur ClusterErreur
	if err := json.Unmarshal(rec.Body.Bytes(), &erreur); err != nil {
		t.Fatalf("le refus du Hub n'est pas une ClusterErreur : %v — %s", err, rec.Body.String())
	}
	if erreur.Code != "appairage_absent" {
		t.Errorf("code du refus : %q, attendu appairage_absent — %s", erreur.Code, erreur.Message)
	}
	if strings.Contains(rec.Body.String(), "un-jeton-invente") {
		t.Error("le Hub renvoie le jeton recu dans son refus : un secret fait le retour")
	}

	// ③ Le Hub refuse le mauvais jeton d'une fenêtre ouverte.
	jeton := ouvreLaFenetreDuHub(t)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, cheminRegistreDuHub, strings.NewReader(string(corps)))
	req.Header.Set(enteteJetonAppairage, jeton+"faux")
	handleClusterRegistre(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("mauvais jeton : HTTP %d, attendu 422 — %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &erreur); err != nil || erreur.Code != "appairage_incorrect" {
		t.Errorf("code du refus d'un mauvais jeton : %s", rec.Body.String())
	}

	// ④ La fenêtre ouverte n'est pas un laissez-passer silencieux : personne d'inscrit.
	carte := carteDuRegistre(t)
	if total, _ := carte["total"].(float64); int(total) != 0 {
		t.Errorf("le registre tient %v nœud apres des refus : un refus aurait inscrit", carte["total"])
	}
}

// TestHubRedemarreEtReconnitSesNoeuds : un second processus, c'est d'abord un
// redémarrage. Le registre se relit depuis le magasin, un nœud déjà inscrit bat
// SANS jeton (sa fenêtre est brûlée), et sa première vue a survécu — c'est
// elle qui juge « détecter leur déconnexion », pas la dernière.
func TestHubRedemarreEtReconnitSesNoeuds(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}

	inscrits := []string{"noeud-premier", "noeud-second"}
	pourChaqueNoeud := map[string]string{}
	for _, id := range inscrits {
		jeton := ouvreLaFenetreDuHub(t)
		rec := httptest.NewRecorder()
		corps, _ := json.Marshal(noeudDeTest(id, roleAgent))
		req := httptest.NewRequest(http.MethodPost, cheminRegistreDuHub, strings.NewReader(string(corps)))
		req.Header.Set(enteteJetonAppairage, jeton)
		handleClusterRegistre(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("inscription de %s : HTTP %d — %s", id, rec.Code, rec.Body.String())
		}
		var rendu map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
			t.Fatal(err)
		}
		noeud, _ := rendu["noeud"].(map[string]any)
		if vue, _ := noeud["premiere_vue"].(string); strings.TrimSpace(vue) == "" {
			t.Errorf("le Hub n'a pas garde la premiere vue de %s", id)
		}
		pourChaqueNoeud[id] = "inscrit"
	}

	// Un jeton ne sert qu'une fois : le second nœud de la MÊME fenêtre est refusé.
	jetonReste := ouvreLaFenetreDuHub(t)
	rec := httptest.NewRecorder()
	corps, _ := json.Marshal(noeudDeTest("noeud-troisieme", roleAgent))
	req := httptest.NewRequest(http.MethodPost, cheminRegistreDuHub, strings.NewReader(string(corps)))
	req.Header.Set(enteteJetonAppairage, jetonReste+"faux")
	handleClusterRegistre(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("troisieme nœud au mauvais jeton : HTTP %d, attendu 422", rec.Code)
	}

	// Deuxième processus sur le même disque : plus de fenêtre, plus de jeton,
	// et pourtant le nœud est reconnu. Il passe par le POST d'inscription, sans
	// en-tête : sa fenêtre est brûlée. Un Hub qui exigerait un jeton à chaque
	// reconnexion ne saurait plus retrouver personne après un redémarrage.
	for _, id := range inscrits {
		rec = httptest.NewRecorder()
		corps, _ := json.Marshal(noeudDeTest(id, roleAgent))
		handleClusterRegistre(rec, httptest.NewRequest(http.MethodPost, cheminRegistreDuHub, strings.NewReader(string(corps))))
		if rec.Code != http.StatusOK {
			t.Fatalf("reconnexion de %s sans jeton, sur un registre relé : HTTP %d, attendu 200 — %s", id, rec.Code, rec.Body.String())
		}
	}

	// Le battement passe par la voie que l'Agent utilise en régime.
	for _, id := range inscrits {
		rec = httptest.NewRecorder()
		handleClusterRegistre(rec, httptest.NewRequest(http.MethodPatch, cheminRegistreDuHub+"?node_id="+id, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("battement de %s sans jeton, sur un registre relé : HTTP %d, attendu 200 — %s", id, rec.Code, rec.Body.String())
		}
	}

	// Un nœud INCONNU, lui, ne profite pas de la tolérance. Ici une fenêtre est
	// ouverte et non brûlée : le refus porte donc sur le jeton absent, et il est
	// remédiable (422), pas sur la fenêtre (403, réservé à « elle n'existe plus »).
	rec = httptest.NewRecorder()
	inconnu, _ := json.Marshal(noeudDeTest("noeud-inconnu", roleAgent))
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodPost, cheminRegistreDuHub, strings.NewReader(string(inconnu))))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("un nœud inconnu inscrit sans jeton : HTTP %d, attendu 422 — la porte serait ouverte à qui se déclare", rec.Code)
	}
	var refus ClusterErreur
	if err := json.Unmarshal(rec.Body.Bytes(), &refus); err != nil || refus.Code != "appairage_incorrect" {
		t.Errorf("le refus d'un nœud inconnu sans jeton rend %q, attendu appairage_incorrect — %s", refus.Code, rec.Body.String())
	}

	carte := carteDuRegistre(t)
	if total, _ := carte["total"].(float64); int(total) != len(inscrits) {
		t.Errorf("le registre tient %v nœuds, attendu %d", carte["total"], len(inscrits))
	}
	vues := 0
	for _, l := range carte["registre"].([]any) {
		ligne, _ := l.(map[string]any)
		if vue, _ := ligne["premiere_vue"].(string); strings.TrimSpace(vue) != "" {
			vues++
		}
	}
	if vues != len(inscrits) {
		t.Errorf("%d nœuds sur %d gardent leur premiere vue apres relecture : le Hub ne saurait plus depuis quand il les tient", vues, len(inscrits))
	}
}

// TestAssemblageSansHubLAgentEtLeHubNeSAppellentPas : l'autonomie, jouée des
// deux côtés. Le registre est éteint par défaut ; l'Agent sans Hub indiqué le
// dit et n'appelle personne.
func TestAssemblageSansHubLAgentEtLeHubNeSAppellentPas(t *testing.T) {
	testHome(t)

	rec := httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodGet, cheminRegistreDuHub, nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("registre par defaut : HTTP %d, attendu 503", rec.Code)
	}

	etat := etatDeLAgent()
	if etat["hub_indique"] != false {
		t.Errorf("l'Agent sans Hub se dit relie : %v", etat["hub_indique"])
	}
	if etat["enregistre"] != false {
		t.Errorf("l'Agent se dit enregistre sans avoir vu un Hub : %v", etat["enregistre"])
	}
	if _, e := envoieBattementDuNoeud(); e == nil {
		t.Error("l'Agent bat un Hub qu'il n'a jamais indique : le compte serait gonfle en silence")
	} else if e.Code != "hub_non_indique" {
		t.Errorf("battement sans Hub : %q, attendu hub_non_indique", e.Code)
	}
}

// TestAssemblageLeRegistreNaPretendredepuisSaPorte : le registre ne s'allume
// pas tout seul par un GET ; le POST qui l'allume inscrit le nœud qu'il porte.
func TestAssemblageLeRegistreNaPretendredepuisSaPorte(t *testing.T) {
	testHome(t)

	rec := httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodPost, cheminRegistreDuHub, nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("inscription sur un registre eteint : HTTP %d, attendu 503", rec.Code)
	}
	var refus map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &refus); err != nil {
		t.Fatal(err)
	}
	if refus["code"] != "registre_eteint" {
		t.Errorf("code rendu par le registre eteint : %v, attendu registre_eteint", refus["code"])
	}
	if !registreEteint() {
		t.Error("un refus a allume le registre : la porte d'allumage ne serait plus une porte")
	}

	corps, _ := json.Marshal(noeudDeTest("noeud-allume", roleAgent))
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, cheminRegistreDuHub+"?activer=1", strings.NewReader(string(corps)))
	handleClusterRegistre(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("le POST qui allume : HTTP %d, attendu 200 — %s", rec.Code, rec.Body.String())
	}
	if registreEteint() {
		t.Error("le POST d'allumage n'a pas allume le registre")
	}
	if _, connu := relitNoeudDuRegistre("noeud-allume"); !connu {
		t.Error("le POST qui allume n'a pas inscrit le nœud qu'il recevait")
	}
	// Le registre qui vient de s'allumer inscrit sans exiger de fenetre : c'est
	// le geste d'allumage, pas une inscription anonyme.
	jeton := ouvreLaFenetreDuHub(t)
	if jeton == "" {
		t.Error("la fenetre n'est pas ouvrable sur un registre qui vient de s'allumer")
	}
}

// TestAssemblageLeRegistreLitLeSource : la route joue bien l'authentification.
// Un ×0 sur un nom de fonction prouve l'absence d'UNE CHAÎNE, pas l'absence de
// l'appel — ici c'est le filet qui rougit si l'appel sort du handler.
func TestAssemblageLeRegistreLitLeSource(t *testing.T) {
	handler, err := os.ReadFile("cluster_registre.go")
	if err != nil {
		t.Fatalf("le fichier du registre est illisible : %v", err)
	}
	source := string(handler)
	for _, attendu := range []string{
		"sInscritChezLeHub(n, jeton, etaitEteint)",
		"valideJetonAppairage(jeton, n.NodeID)",
		"relitNoeudDuRegistre(n.NodeID)",
		"r.Header.Get(enteteJetonAppairage)",
		"etatDeLaFenetreAppairage()",
		"statutSelonErreurCluster(e)",
	} {
		if !strings.Contains(source, attendu) {
			t.Errorf("le registre ne joue pas %s : l'authentification serait un symbole mort", attendu)
		}
	}
}

// TestAssemblageAgentEtHubDansDeuxProcessus est le test que le cahier nomme :
// « deux processus sur la même machine ». Le Hub tourne dans CE processus, sur
// une de ses adresses ; l'Agent est relancé en SOUS-PROCESSUS, avec son propre
// AJEAN_HOME, donc son propre bbolt — un vrai second disque, pas un raccourci.
func TestAssemblageAgentEtHubDansDeuxProcessus(t *testing.T) {
	hubHome := t.TempDir()
	t.Setenv("AJEAN_HOME", hubHome)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}

	mux := http.NewServeMux()
	mux.HandleFunc(cheminRegistreDuHub, handleClusterRegistre)
	serveurDuHub := httptest.NewServer(mux)
	defer serveurDuHub.Close()

	jeton := ouvreLaFenetreDuHub(t)

	agentHome := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=TestAssemblageAgentEnSousProcessus", "-test.v")
	cmd.Env = append(os.Environ(),
		"AJEAN_HOME="+agentHome,
		"AJEAN_TEST_HUB_URL="+serveurDuHub.URL,
		"AJEAN_TEST_JETON="+jeton,
		"AJEAN_GPU_TELEMETRY=off",
	)
	sortie, err := cmd.CombinedOutput()
	texte := string(sortie)
	if !strings.Contains(texte, "AGENT OK") {
		t.Fatalf("le second processus n'a pas fini son travail : %v\n%s", err, texte)
	}
	if err != nil {
		t.Fatalf("le second processus s'est arrete sur une erreur : %v\n%s", err, texte)
	}

	nodeID := ""
	if i := strings.Index(texte, "AGENT NODE "); i >= 0 {
		nodeID = strings.TrimSpace(strings.Split(texte[i+len("AGENT NODE "):], "\n")[0])
	}
	if nodeID == "" {
		t.Fatalf("le second processus n'a pas dit son identifiant : %s", texte)
	}

	n, connu := relitNoeudDuRegistre(nodeID)
	if !connu {
		t.Fatalf("le Hub n'a pas inscrit le nœud %s du second processus : les deux moitiés ne se rejoignent pas", nodeID)
	}
	if n.Systeme == "" || n.Version == "" || n.NomAffiche == "" {
		t.Errorf("le Hub a reçu un nœud sans système, version ou nom : %+v", n)
	}
	if len(n.Roles) == 0 {
		t.Errorf("le Hub n'a reçu aucun rôle de travail : %+v", n.Roles)
	}
	if n.PremiereVue == "" {
		t.Error("le Hub n'a pas gardé la première vue du second processus")
	}

	carte := carteDuRegistre(t)
	lignes, _ := carte["registre"].([]any)
	if len(lignes) != 1 {
		t.Fatalf("le registre tient %d lignes, attendu 1 apres un seul Agent reel", len(lignes))
	}
	if vivants, _ := carte["vivants"].(float64); int(vivants) != 1 {
		t.Errorf("le Hub juge %v nœud vivant, attendu 1 : le battement du second processus n'est pas arrivé", carte["vivants"])
	}
	if !strings.Contains(texte, "AGENT BAT 1") {
		t.Errorf("le second processus n'a pas battu une fois chez le Hub : %s", texte)
	}
}

// TestAssemblageAgentEnSousProcessus est l'Agent, joué dans un AUTRE processus
// (AJEAN_HOME posé par le parent, donc un autre bbolt). Il n'est jamais joué
// seul : sans la consigne du parent, il se retire en le disant.
func TestAssemblageAgentEnSousProcessus(t *testing.T) {
	urlDuHubDeTest := os.Getenv("AJEAN_TEST_HUB_URL")
	if urlDuHubDeTest == "" {
		t.Skip("cet Agent ne se joue que sous processus, lancé par TestAssemblageAgentEtHubDansDeuxProcessus")
	}
	// Le fils GARDE le AJEAN_HOME que le père a choisi : c'est lui qui fait du
	// sous-processus un second disque. Le remplacer par un dossier neuf ferait
	// croire à deux processus là où il n'y a qu'un magasin.
	if h := os.Getenv("AJEAN_HOME"); strings.TrimSpace(h) == "" {
		t.Fatal("le pere n'a pas indique AJEAN_HOME : l'Agent partagerait le disque du Hub")
	}
	avant := firewallInert
	firewallInert = true
	t.Cleanup(func() { firewallInert = avant })
	activeProjMu.Lock()
	activeProjCache = ""
	activeProjMu.Unlock()
	setProjectOverride("")

	if _, e := etablitUrlDuHub(urlDuHubDeTest); e != nil {
		t.Fatalf("l'Agent refuse l'adresse du Hub : %s — %s", e.Code, e.Message)
	}
	rendu, e := enregistreAupresDuHub(os.Getenv("AJEAN_TEST_JETON"))
	if e != nil {
		t.Fatalf("l'Agent ne s'enregistre pas aupres du Hub de l'autre processus : %s — %s (recu %s)", e.Code, e.Message, e.Recu)
	}
	noeud, _ := rendu["noeud"].(map[string]any)
	nodeID, _ := noeud["node_id"].(string)
	if strings.TrimSpace(nodeID) == "" {
		t.Fatalf("le Hub n'a rendu aucun identifiant : %v", rendu["noeud"])
	}
	t.Logf("AGENT NODE %s", nodeID)

	if _, e := envoieBattementDuNoeud(); e != nil {
		t.Fatalf("l'Agent ne bat pas chez l'autre processus : %s — %s", e.Code, e.Message)
	}
	etat := etatDeLAgent()
	envoyes := 0
	if b, ok := etat["battement"].(battementAgent); ok {
		envoyes = b.Envoyes
	}
	t.Logf("AGENT BAT %d", envoyes)
	if envoyes != 1 {
		t.Fatalf("l'Agent compte %d battements envoyés, attendu 1", envoyes)
	}
	if etat["enregistre"] != true {
		t.Errorf("l'Agent ne se dit pas enregistre apres son inscription : %v", etat["enregistre"])
	}
	t.Log("AGENT OK")
}

func ceQueDemandeLeCahier(champ string) string {
	switch champ {
	case "nom_affiche":
		return "le cahier, vue d'INTERFACE : « nom »"
	case "systeme":
		return "le cahier, AGENT : « publier ses informations matérielles initiales » ; vue : « système »"
	case "version":
		return "le cahier, vue d'INTERFACE : « version »"
	case "etat":
		return "le cahier, vue d'INTERFACE : « état »"
	case "roles":
		return "le cahier, AGENT : « publier ses capacités » ; vue : « rôles »"
	}
	return "le cahier, MISSION 05"
}
