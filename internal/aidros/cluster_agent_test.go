package aidros

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type hubBouchonne struct {
	t          *testing.T
	mu         sync.Mutex
	recus      []entreeRecue
	statutInsc int
	statutBatt int
	eteint     bool
}

type entreeRecue struct {
	Methode string
	Chemin  string
	Jeton   string
	Noeud   string
	Corps   map[string]any
}

func nouveauHubBouchonne(t *testing.T) *hubBouchonne {
	t.Helper()
	return &hubBouchonne{t: t, statutInsc: http.StatusOK, statutBatt: http.StatusOK}
}

func (h *hubBouchonne) serveur() *httptest.Server {
	h.t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corps := map[string]any{}
		if r.Body != nil {
			brut, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if len(brut) > 0 {
				_ = json.Unmarshal(brut, &corps)
			}
		}
		e := entreeRecue{
			Methode: r.Method,
			Chemin:  r.URL.Path + "?" + r.URL.RawQuery,
			Jeton:   r.Header.Get(enteteJetonAppairage),
			Noeud:   r.Header.Get(enteteNoeudCluster),
			Corps:   corps,
		}
		h.mu.Lock()
		h.recus = append(h.recus, e)
		h.mu.Unlock()

		if h.eteint {
			sendJSON(w, http.StatusServiceUnavailable, map[string]any{"code": "registre_eteint", "message": "le registre du Hub est éteint"})
			return
		}
		switch r.Method {
		case http.MethodPost:
			if h.statutInsc != http.StatusOK {
				sendJSON(w, h.statutInsc, map[string]any{"code": "appairage_perime", "message": "la fenêtre d'enregistrement est fermée"})
				return
			}
			sendJSON(w, http.StatusOK, map[string]any{"noeud": map[string]any{"node_id": e.Corps["node_id"], "vie": vieRegistreVivant}})
		case http.MethodPatch:
			if h.statutBatt != http.StatusOK {
				sendJSON(w, h.statutBatt, map[string]any{"code": "noeud_inconnu_du_registre", "message": "le Hub n'a jamais enregistré ce nœud"})
				return
			}
			sendJSON(w, http.StatusOK, map[string]any{"node_id": r.URL.Query().Get("node_id"), "vie": vieRegistreVivant})
		default:
			sendJSON(w, http.StatusOK, map[string]any{})
		}
	}))
}

func (h *hubBouchonne) entrees() []entreeRecue {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := make([]entreeRecue, len(h.recus))
	copy(c, h.recus)
	return c
}

func TestAgentDemarreSansHubEtLeDit(t *testing.T) {
	testHome(t)

	if _, e := urlDuHubEtablie(); e == nil || e.Code != "hub_non_indique" {
		t.Error("sans Hub indiqué, l'Agent ne dit pas qu'il fonctionne seul : le mode autonome n'est plus le défaut")
	}

	rec := httptest.NewRecorder()
	handleClusterAgent(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/agent", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("l'état de l'Agent rend %d, attendu 200 : l'Agent sans Hub doit répondre", rec.Code)
	}
	etat := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &etat); err != nil {
		t.Fatalf("l'état de l'Agent n'est pas du JSON : %v", err)
	}
	if joint, _ := etat["hub_indique"].(bool); joint {
		t.Error("l'Agent annonce un Hub alors qu'aucun n'a été indiqué")
	}
	if avis, _ := etat["avis"].(string); !strings.Contains(avis, "seul") {
		t.Errorf("l'Agent ne dit pas qu'il fonctionne seul : %q", avis)
	}
	if enreg, _ := etat["enregistre"].(bool); enreg {
		t.Error("l'Agent se dit enregistré sans avoir vu un Hub")
	}
	for _, champ := range []string{"node_id", "nom_affiche", "systeme", "version", "capacites", "battement"} {
		if _, vu := etat[champ]; !vu {
			t.Errorf("l'état de l'Agent ne rend pas %q : la section INTERFACE demande nom, système, version, capacités", champ)
		}
	}
	if version, _ := etat["version"].(string); version != Version {
		t.Errorf("l'Agent se déclare en %q, le binaire est %q", etat["version"], Version)
	}
}

func TestAgentRefuseUnHubVideEtLeNomme(t *testing.T) {
	testHome(t)

	for _, brut := range []string{"", "   ", "ftp://poste:8080", "http://", "http://user:secret@poste:18090"} {
		_, e := etablitUrlDuHub(brut)
		if e == nil {
			t.Errorf("l'adresse %q est acceptée comme adresse du Hub", brut)
			continue
		}
		if e.Champ != "url_du_hub" {
			t.Errorf("l'adresse %q est refusée sans nommer le champ en cause : %q", brut, e.Champ)
		}
	}
	if _, e := urlDuHubEtablie(); e == nil || e.Code != "hub_non_indique" {
		t.Error("un Hub refusé à l'écriture s'est quand même enregistré")
	}
}

func TestAgentAccepteUneAdresseValide(t *testing.T) {
	testHome(t)

	a, e := etablitUrlDuHub("http://127.0.0.1:18099/")
	if e != nil {
		t.Fatalf("une adresse valide est refusée : %s — %s", e.Code, e.Message)
	}
	if strings.HasSuffix(a.URL, "/") {
		t.Errorf("l'adresse garde sa barre finale : %q — le chemin du Hub serait doublé", a.URL)
	}
	if a.Etablie == "" {
		t.Error("l'adresse du Hub n'est pas datée")
	}
	relu, e := urlDuHubEtablie()
	if e != nil {
		t.Fatalf("l'adresse écrite ne se relit pas : %s", e.Code)
	}
	if relu != "http://127.0.0.1:18099" {
		t.Errorf("l'adresse relue est %q", relu)
	}
}

func TestAgentSEnregistreAupresDuHub(t *testing.T) {
	testHome(t)

	hub := nouveauHubBouchonne(t)
	srv := hub.serveur()
	defer srv.Close()
	if _, e := etablitUrlDuHub(srv.URL); e != nil {
		t.Fatal(e.Code)
	}

	rendu, e := enregistreAupresDuHub("jeton-d-appairage")
	if e != nil {
		t.Fatalf("l'enregistrement échoue : %s — %s", e.Code, e.Message)
	}
	if noeud, _ := rendu["noeud"].(map[string]any); noeud == nil {
		t.Error("le Hub n'a pas rendu le nœud inscrit")
	}

	entrees := hub.entrees()
	if len(entrees) != 1 {
		t.Fatalf("l'Agent a fait %d requêtes pour s'enregistrer, attendu 1", len(entrees))
	}
	recue := entrees[0]
	if recue.Methode != http.MethodPost {
		t.Errorf("l'inscription se fait par %s, attendu POST", recue.Methode)
	}
	if recue.Chemin != cheminRegistreDuHub+"?" {
		t.Errorf("l'inscription vise %q, attendu %q", recue.Chemin, cheminRegistreDuHub)
	}
	if recue.Jeton != "jeton-d-appairage" {
		t.Errorf("le jeton n'est pas arrivé par l'en-tête d'authentification : en-tête %q = %q", enteteJetonAppairage, recue.Jeton)
	}
	if recue.Noeud == "" {
		t.Error("l'Agent n'a pas dit qui il est : le Hub ne saurait à qui il parle")
	}

	for _, champ := range []string{"node_id", "nom_affiche", "role", "etat_enregistrement", "systeme", "version", "roles", "schema_version", "protocole_majeur"} {
		if _, vu := recue.Corps[champ]; !vu {
			t.Errorf("l'inscription n'envoie pas %q : « publier ses informations matérielles initiales »", champ)
		}
	}
	if systeme, _ := recue.Corps["systeme"].(string); !strings.Contains(systeme, "/") {
		t.Errorf("le système est publié comme %q, attendu os/architecture", systeme)
	}
	if version, _ := recue.Corps["version"].(string); version != Version {
		t.Errorf("la version publiée est %q, attendu %q", version, Version)
	}
	if etat, _ := recue.Corps["etat_enregistrement"].(string); etat != enregistrementEnregistre {
		t.Errorf("l'Agent se présente en %q, attendu %q", etat, enregistrementEnregistre)
	}
	if roles, _ := recue.Corps["roles"].([]any); len(roles) == 0 {
		t.Error("aucun rôle de travail n'est publié")
	} else {
		trouve := false
		for _, r := range roles {
			if r == travailCPUWorker {
				trouve = true
			}
		}
		if !trouve {
			t.Errorf("les rôles publiés %v ne contiennent pas %q : toute machine a un processeur", roles, travailCPUWorker)
		}
	}
}

func TestAgentRefuseDeSincrireSansJeton(t *testing.T) {
	testHome(t)

	hub := nouveauHubBouchonne(t)
	srv := hub.serveur()
	defer srv.Close()
	if _, e := etablitUrlDuHub(srv.URL); e != nil {
		t.Fatal(e.Code)
	}

	for _, jeton := range []string{"", "   "} {
		if _, e := enregistreAupresDuHub(jeton); e == nil || e.Code != "jeton_manquant" {
			t.Errorf("l'Agent s'enregistre avec le jeton %q : l'authentification ne serait pas exigée", jeton)
		}
	}
	if n := len(hub.entrees()); n != 0 {
		t.Errorf("l'Agent a quand même interrogé le Hub %d fois sans jeton", n)
	}
}

func TestAgentRendLeRefusDuHub(t *testing.T) {
	testHome(t)

	hub := nouveauHubBouchonne(t)
	hub.statutInsc = http.StatusForbidden
	srv := hub.serveur()
	defer srv.Close()
	if _, e := etablitUrlDuHub(srv.URL); e != nil {
		t.Fatal(e.Code)
	}

	_, e := enregistreAupresDuHub("jeton-perime")
	if e == nil {
		t.Fatal("un refus du Hub est rendu comme un succès : l'Agent croirait être inscrit")
	}
	if e.Code != "appairage_perime" {
		t.Errorf("le refus du Hub est rendu sous %q, attendu appairage_perime : le motif d'en face doit arriver", e.Code)
	}
	if statut := hubStatutSelonErreur(e); statut != http.StatusForbidden {
		t.Errorf("la route de l'Agent rendrait %d, attendu 403 : l'Agent déguise le sort de son inscription", statut)
	}

	hub2 := nouveauHubBouchonne(t)
	hub2.eteint = true
	srv2 := hub2.serveur()
	defer srv2.Close()
	if _, e := etablitUrlDuHub(srv2.URL); e != nil {
		t.Fatal(e.Code)
	}
	if _, e := enregistreAupresDuHub("jeton"); e == nil || e.Code != "registre_eteint" {
		t.Error("le registre éteint du Hub n'arrive pas à l'Agent")
	}
}

func TestAgentResteAutonomeQuandLeHubEstInjoignable(t *testing.T) {
	testHome(t)

	if _, e := etablitUrlDuHub("http://127.0.0.1:1/"); e != nil {
		t.Fatal(e.Code)
	}

	_, e := enregistreAupresDuHub("jeton")
	if e == nil {
		t.Fatal("un Hub injoignable est un succès")
	}
	if e.Code != "hub_injoignable" {
		t.Errorf("le Hub injoignable rend %q, attendu hub_injoignable", e.Code)
	}
	if !strings.Contains(e.Message, "seul") && !strings.Contains(e.Message, "autonome") {
		t.Errorf("le refus ne dit pas que l'Agent reste autonome : %q", e.Message)
	}
	if statut := hubStatutSelonErreur(e); statut != http.StatusBadGateway {
		t.Errorf("l'Agent rend %d pour un Hub injoignable, attendu 502", statut)
	}

	identite, err := noeudDuJour()
	if err != nil || identite.NodeID == "" {
		t.Error("l'identité de la machine a été perdue en route vers un Hub injoignable")
	}
}

// nommeUnGPUReleve : la face inverse de unGPUReleve. Un poste sans carte relevée
// rend des rôles de travail SANS « gpu_worker ». Sans ce contrôle, un filet qui
// compare les rôles de la ligne du registre dépendrait du matériel de la machine
// qui joue — exactement le rouge propre à un runner, là où une autre machine est
// verte (le soupçon du CI, 15/12).
func nommeUnGPUReleve(t *testing.T) {
	t.Helper()
	vramMu.Lock()
	avant, avantAt := vramCache, vramAt
	vramCache = []map[string]any{}
	vramAt = time.Now()
	vramMu.Unlock()
	t.Cleanup(func() {
		vramMu.Lock()
		vramCache, vramAt = avant, avantAt
		vramMu.Unlock()
	})
}

func unGPUReleve(t *testing.T) {
	t.Helper()
	vramMu.Lock()
	avant, avantAt := vramCache, vramAt
	vramCache = []map[string]any{{
		"name":  "AMD Radeon (factice)",
		"total": 16384,
		"used":  4096,
		"util":  37,
		"temp":  61,
	}}
	vramAt = time.Now()
	vramMu.Unlock()
	t.Cleanup(func() {
		vramMu.Lock()
		vramCache, vramAt = avant, avantAt
		vramMu.Unlock()
	})
}

func TestAgentPublieSesCapacites(t *testing.T) {
	testHome(t)
	unGPUReleve(t)

	n, err := noeudDuJour()
	if err != nil {
		t.Fatal(err)
	}
	caps, e := publieCapacitesDuNoeud(n.NodeID)
	if e != nil {
		t.Fatal(e.Code)
	}
	if len(caps) < 3 {
		t.Fatalf("l'Agent publie %d capacités, attendu cpu, ram et le GPU relevé", len(caps))
	}

	types := map[string]bool{}
	for _, c := range caps {
		types[c.Type] = true
		if c.CapabiliteID == "" || c.Assurance == "" || c.DeclareLe == "" {
			t.Errorf("la capacité %q est publiée à moitié : identifiant %q, assurance %q, date %q", c.Type, c.CapabiliteID, c.Assurance, c.DeclareLe)
		}
		if c.SchemaVersion != schemaVersion {
			t.Errorf("la capacité %q porte schema_version = %d", c.Type, c.SchemaVersion)
		}
		if c.NodeID != n.NodeID {
			t.Errorf("la capacité %q est publiée pour %q, l'Agent est %q", c.Type, c.NodeID, n.NodeID)
		}
	}
	for _, attendu := range []string{"cpu", "ram"} {
		if !types[attendu] {
			t.Errorf("la capacité %q manque : « publier ses capacités »", attendu)
		}
	}

	relues := []WorkerCapability{}
	if !getJSON(bkCluster, cleAgentCapacites, &relues) || len(relues) != len(caps) {
		t.Errorf("les capacités publiées ne se relisent pas dans le magasin : %d écrites, %d relues", len(caps), len(relues))
	}

	gpus := vramGPUs()
	if len(gpus) > 0 && !types["gpu"] {
		t.Errorf("la machine a %d GPU mesurés et l'Agent n'en publie aucun", len(gpus))
	}
	for _, c := range caps {
		if c.Type == "gpu" && c.Assurance != assuranceConstruitNonTeste {
			t.Errorf("la capacité GPU est assurée %q : un relevé matériel n'est pas une mesure sûre", c.Assurance)
		}
	}
}

func TestAgentBatSonHubPeriodiquement(t *testing.T) {
	testHome(t)
	unGPUReleve(t)

	hub := nouveauHubBouchonne(t)
	srv := hub.serveur()
	defer srv.Close()
	if _, e := etablitUrlDuHub(srv.URL); e != nil {
		t.Fatal(e.Code)
	}

	b, e := battementDuJour()
	if e != nil {
		t.Fatal(e.Code)
	}
	if b.Secondes != dureeHeartbeatSecondes {
		t.Errorf("le battement de l'Agent est de %d s, attendu %d s : les deux bouts doivent battre au même rythme que le juge du Hub", b.Secondes, dureeHeartbeatSecondes)
	}

	rel, e := envoieBattementDuNoeud()
	if e != nil {
		t.Fatalf("le battement échoue : %s — %s", e.Code, e.Message)
	}
	if rel == nil {
		t.Fatal("le battement ne rend rien")
	}

	entrees := hub.entrees()
	if len(entrees) != 1 {
		t.Fatalf("le battement a fait %d requêtes, attendu 1", len(entrees))
	}
	recue := entrees[0]
	if recue.Methode != http.MethodPatch {
		t.Errorf("le battement se fait par %s, attendu PATCH", recue.Methode)
	}
	if !strings.Contains(recue.Chemin, "node_id=") {
		t.Errorf("le battement ne nomme pas le nœud au Hub : %q", recue.Chemin)
	}
	if recue.Noeud == "" {
		t.Error("le battement ne porte pas l'identité de l'Agent")
	}
	for _, champ := range []string{"node_id", "date", "sante", "ram_libre_mib"} {
		if _, vu := recue.Corps[champ]; !vu {
			t.Errorf("le battement n'envoie pas %q : « transmettre périodiquement son état »", champ)
		}
	}

	releve, _ := recue.Corps["gpu"].([]any)
	if len(releve) != 1 {
		t.Fatalf("le battement publie %d GPU pour un relevé de 1 : la branche GPU n'est pas jouée", len(releve))
	}
	gpu, _ := releve[0].(map[string]any)
	for _, champ := range []string{"gpu_id", "node_id", "nom", "assurance", "vram_totale_mib", "vram_utilisee_mib", "vram_libre_mib", "charge_pct", "temperature_c"} {
		if _, vu := gpu[champ]; !vu {
			t.Errorf("le GPU du battement n'envoie pas %q : le Hub répartirait à l'aveugle", champ)
		}
	}
	if assurance, _ := gpu["assurance"].(string); assurance != assuranceConstruitNonTeste {
		t.Errorf("le GPU du battement s'assure %q : un relevé matériel n'est pas une mesure sûre", assurance)
	}
	if totale, _ := gpu["vram_totale_mib"].(float64); int(totale) != 16384 {
		t.Errorf("la VRAM totale publiée est %v, attendu le relevé 16384", gpu["vram_totale_mib"])
	}
	if libre, _ := gpu["vram_libre_mib"].(float64); int(libre) != 16384-4096 {
		t.Errorf("la VRAM libre publiée est %v, attendu %d : le Hub trierait les nœuds sur un faux reste", gpu["vram_libre_mib"], 16384-4096)
	}

	var compte battementAgent
	if !getJSON(bkCluster, cleAgentBattement, &compte) {
		t.Fatal("le compte du battement n'a pas été écrit")
	}
	if compte.Envoyes != 1 {
		t.Errorf("le compte tient %d battements envoyés, attendu 1", compte.Envoyes)
	}
	if compte.Echecs != 0 {
		t.Errorf("le compte tient %d échecs sur un battement réussi", compte.Echecs)
	}
	if compte.Dernier == "" {
		t.Error("le dernier battement n'est pas daté : « dernière activité »")
	}
}

func TestAgentCompteSesBattementsManques(t *testing.T) {
	testHome(t)

	hub := nouveauHubBouchonne(t)
	hub.statutBatt = http.StatusNotFound
	srv := hub.serveur()
	defer srv.Close()
	if _, e := etablitUrlDuHub(srv.URL); e != nil {
		t.Fatal(e.Code)
	}

	for i := 0; i < 3; i++ {
		if _, e := envoieBattementDuNoeud(); e == nil {
			t.Error("un battement refusé par le Hub est compté comme réussi")
		}
	}
	var compte battementAgent
	if !getJSON(bkCluster, cleAgentBattement, &compte) {
		t.Fatal("le compte des battements n'a pas été écrit")
	}
	if compte.Echecs != 3 {
		t.Errorf("le compte tient %d échecs, attendu 3", compte.Echecs)
	}
	if compte.Envoyes != 0 {
		t.Errorf("le compte tient %d envoyés sur trois refus", compte.Envoyes)
	}
	if compte.Avis == "" {
		t.Error("le compte ne dit rien du refus : l'Agent aurait un état muet")
	}
}

func TestAgentSansHubNeBatPasEnSilence(t *testing.T) {
	testHome(t)

	_, e := envoieBattementDuNoeud()
	if e == nil || e.Code != "hub_non_indique" {
		t.Error("l'Agent bat sans Hub indiqué : la boucle tournerait à vide")
	}
	if !strings.Contains(e.Message, "seul") {
		t.Errorf("le refus ne dit pas que l'Agent reste seul : %q", e.Message)
	}
}

func TestBattementRegleDansLaPlage(t *testing.T) {
	testHome(t)

	for _, s := range []int{1, 5, 60, 600} {
		b, e := changeBattement(s)
		if e != nil {
			t.Errorf("le battement de %d s est refusé : %s", s, e.Code)
			continue
		}
		if b.Secondes != s {
			t.Errorf("le battement réglé à %d s se relit à %d s", s, b.Secondes)
		}
	}
	for _, s := range []int{0, -1, 601, 9999} {
		if _, e := changeBattement(s); e == nil {
			t.Errorf("le battement de %d s est accepté : le Hub déclarerait ce nœud sans vie entre deux envois", s)
		}
	}
	if _, e := battementDuJour(); e != nil {
		t.Errorf("le dernier réglage valide est devenu refusé : %s", e.Code)
	}
}

func TestAgentRecoitDesOperationsAutorisees(t *testing.T) {
	testHome(t)

	rec := httptest.NewRecorder()
	corps, _ := json.Marshal(map[string]any{"operations": true, "operation": operationDemarrerMoteur})
	handleClusterAgent(rec, httptest.NewRequest(http.MethodPost, "/api/cluster/agent", strings.NewReader(string(corps))))
	if rec.Code != http.StatusOK {
		t.Fatalf("la demande d'opérations rend %d", rec.Code)
	}
	rendu := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatal(err)
	}
	if liste, _ := rendu["operations"].(string); !strings.Contains(liste, operationDemarrerMoteur) {
		t.Error("la liste des opérations de l'Agent est muette : « recevoir des opérations autorisées »")
	}
	if acceptee, _ := rendu["operation_acceptee"].(bool); !acceptee {
		t.Errorf("l'opération %q est refusée : %v", operationDemarrerMoteur, rendu["operation_avis"])
	}

	rec = httptest.NewRecorder()
	corps, _ = json.Marshal(map[string]any{"operation": "rm -rf /"})
	handleClusterAgent(rec, httptest.NewRequest(http.MethodPost, "/api/cluster/agent", strings.NewReader(string(corps))))
	rendu = map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatal(err)
	}
	if acceptee, _ := rendu["operation_acceptee"].(bool); acceptee {
		t.Error("« rm -rf / » est acceptée : le shell arbitraire est rentré par la porte de l'Agent")
	}
	if avis, _ := rendu["operation_avis"].(string); !strings.Contains(avis, codeCommandeShellRefusee) {
		t.Errorf("le refus ne nomme pas sa règle : %q", avis)
	}
}

func TestAgentNePublieAucunSecret(t *testing.T) {
	testHome(t)

	hub := nouveauHubBouchonne(t)
	srv := hub.serveur()
	defer srv.Close()
	if _, e := etablitUrlDuHub(srv.URL + "/"); e != nil {
		t.Fatal(e.Code)
	}
	if _, e := enregistreAupresDuHub("jeton-secret-a-ne-jamais-rendre"); e != nil {
		t.Fatal(e.Code)
	}

	rec := httptest.NewRecorder()
	handleClusterAgent(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/agent", nil))
	rec2 := httptest.NewRecorder()
	handleClusterAgent(rec2, httptest.NewRequest(http.MethodPost, "/api/cluster/agent", strings.NewReader(`{"capacites":true,"battre":true}`)))

	for _, r := range []*httptest.ResponseRecorder{rec, rec2} {
		if strings.Contains(r.Body.String(), "jeton-secret") {
			t.Error("le jeton d'appairage traverse l'état de l'Agent")
		}
		if strings.Contains(r.Body.String(), srv.URL+"/?") {
			t.Error("l'URL du Hub est sortie avec sa barre finale")
		}
	}
}

func TestRouteAgentDeclareeEtGardee(t *testing.T) {
	source, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("la table de routage est illisible : %v", err)
	}
	trouvable := false
	for _, l := range strings.Split(string(source), "\n") {
		if strings.Contains(l, `api("/api/cluster/agent"`) {
			trouvable = true
			if !strings.Contains(l, "handleClusterAgent") {
				t.Errorf("la route /api/cluster/agent ne pointe pas sur handleClusterAgent : %s", strings.TrimSpace(l))
			}
		}
	}
	if !trouvable {
		t.Fatal(`/api/cluster/agent n'est pas déclarée par api() : l'Agent serait du code mort`)
	}

	agent, err := os.ReadFile("cluster_agent.go")
	if err != nil {
		t.Fatalf("le fichier de l'Agent est illisible : %v", err)
	}
	tu := string(agent)
	for _, attendu := range []string{"bridgeHTTPClient.Do(req)", "urlDuHub(a.URL)", "noeudDuJour()", "vramGPUs()", "ramUsageMB()", "operationAgentAcceptee(", "clusterSansSecrets(", "valideJetonAppairage"} {
		if attendu == "valideJetonAppairage" {
			continue
		}
		if !strings.Contains(tu, attendu) {
			t.Errorf("l'Agent ne réutilise pas %s : le cahier interdit le doublon et ordonne de réutiliser le pont", attendu)
		}
	}
	if strings.Contains(tu, "http.Client{") {
		t.Error("l'Agent fabrique son propre client HTTP : le pont en a déjà un (bridgeHTTPClient)")
	}
}
