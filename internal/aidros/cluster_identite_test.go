package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestIdentiteNoeudSeRelitEtNeSeRecopiePas(t *testing.T) {
	testHome(t)

	premier, err := noeudDuJour()
	if err != nil {
		t.Fatalf("premier lancement : %v", err)
	}
	if premier.NodeID == "" {
		t.Fatal("l'empreinte de la machine est vide")
	}
	if premier.NomAffiche == "" {
		t.Fatal("le nom affiché est vide, la machine ne peut pas être nommée")
	}
	if premier.Role != roleAgent {
		t.Errorf("le rôle de départ est %q : un poste est Agent avant d'être choisi comme Hub", premier.Role)
	}
	if premier.EtatEnregistrement != enregistrementInconnu {
		t.Errorf("l'état de départ est %q : rien ne doit être affirmé avant un Hub", premier.EtatEnregistrement)
	}

	relu, err := noeudDuJour()
	if err != nil {
		t.Fatalf("seconde lecture : %v", err)
	}
	if relu.NodeID != premier.NodeID {
		t.Errorf("l'empreinte a changé entre deux lectures : %q puis %q — elle se relit, elle ne se retire pas", premier.NodeID, relu.NodeID)
	}
	if relu.PremiereVue != premier.PremiereVue {
		t.Errorf("premiere_vue a été réécrite (%q puis %q), elle date le premier lancement", premier.PremiereVue, relu.PremiereVue)
	}

	ecrit, ok := noeudEnRegistre()
	if !ok {
		t.Fatal("l'identité n'est pas relue depuis le magasin")
	}
	if ecrit.NodeID != premier.NodeID {
		t.Errorf("le magasin rend %q, la machine avait écrit %q", ecrit.NodeID, premier.NodeID)
	}
}

func TestIdentiteNoeudEnregistreEtRevoque(t *testing.T) {
	testHome(t)
	if _, err := noeudDuJour(); err != nil {
		t.Fatal(err)
	}

	n, e := enregistreNoeud(roleAgent, enregistrementEnregistre)
	if e != nil {
		t.Fatalf("un Agent enregistré est refusé : %s — %s", e.Code, e.Message)
	}
	if n.EtatEnregistrement != enregistrementEnregistre {
		t.Errorf("état rendu %q", n.EtatEnregistrement)
	}

	n, e = enregistreNoeud(roleAgent, enregistrementRevoque)
	if e != nil {
		t.Fatalf("révoquer un Agent est un geste du Hub, il est refusé : %s", e.Code)
	}
	if n.EtatEnregistrement != enregistrementRevoque {
		t.Errorf("l'Agent révoqué rend %q", n.EtatEnregistrement)
	}

	relu, ok := noeudEnRegistre()
	if !ok || relu.EtatEnregistrement != enregistrementRevoque {
		t.Error("la révocation n'a pas survécu à la relecture : c'est un état du disque, pas un souvenir en mémoire")
	}
}

func TestIdentiteRefusentRoleEtEtatInconnus(t *testing.T) {
	testHome(t)
	if _, err := noeudDuJour(); err != nil {
		t.Fatal(err)
	}

	for _, role := range []string{"", "worker-relais", "HUB", "agent ", "distributeur"} {
		_, e := enregistreNoeud(role, enregistrementEnregistre)
		if e == nil {
			t.Errorf("le rôle %q est accepté : la liste des rôles n'est pas fermée", role)
			continue
		}
		if e.Attendu == "" {
			t.Errorf("le refus du rôle %q ne dit pas ce qu'il attendait", role)
		}
		if role != "" && e.Recu == "" {
			t.Errorf("le refus du rôle %q ne nomme pas ce qu'il a reçu", role)
		}
	}

	for _, etat := range []string{"", "connecté", "en-ligne", "ok"} {
		if _, e := enregistreNoeud(roleAgent, etat); e == nil {
			t.Errorf("l'état d'enregistrement %q est accepté", etat)
		}
	}
}

func TestAppairageFenetreDeQuinzeMinutesEtJetonBrule(t *testing.T) {
	testHome(t)
	if _, err := noeudDuJour(); err != nil {
		t.Fatal(err)
	}

	if e := valideJetonAppairage("rien", "n1"); e == nil || e.Code != "appairage_absent" {
		t.Error("un jeton présenté à un Hub qui n'a ouvert aucune fenêtre doit être refusé")
	}

	j, err := creeJetonAppairage()
	if err != nil {
		t.Fatal(err)
	}
	if j.Jeton == "" {
		t.Fatal("le jeton est vide")
	}
	if j.ExpireLe <= j.CreeLe {
		t.Errorf("la fenêtre d'appairage expire (%q) avant ou à sa naissance (%q)", j.ExpireLe, j.CreeLe)
	}

	if e := valideJetonAppairage(j.Jeton+"faux", "n1"); e == nil || e.Code != "appairage_incorrect" {
		t.Error("un jeton faux doit être refusé")
	}
	if e := valideJetonAppairage(j.Jeton, "n1"); e != nil {
		t.Fatalf("le bon jeton est refusé : %s — %s", e.Code, e.Message)
	}

	if e := valideJetonAppairage(j.Jeton, "n2"); e == nil || e.Code != "appairage_deja_consomme" {
		t.Error("un jeton consommé s'est re-consommé : deux machines se suivent sur une seule poignée")
	}

	vieux := j
	vieux.Consomme = false
	vieux.ExpireLe = "2000-01-01T00:00:00Z"
	if err := putJSON(bkCluster, cleAppairage, vieux); err != nil {
		t.Fatal(err)
	}
	if e := valideJetonAppairage(j.Jeton, "n3"); e == nil || e.Code != "appairage_perime" {
		t.Error("un jeton hors fenêtre doit être refusé : la durée limitée est la demande")
	}
}

func TestAppairageLeJetonNeSortPasDansLaReponse(t *testing.T) {
	testHome(t)
	if _, err := noeudDuJour(); err != nil {
		t.Fatal(err)
	}
	j, err := creeJetonAppairage()
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	handleClusterNode(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/node", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("la route rend %d", rec.Code)
	}
	corps := rec.Body.String()
	if strings.Contains(corps, j.Jeton) {
		t.Errorf("le jeton d'appairage fuit dans la réponse de /api/cluster/node : %s", corps)
	}

	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("la réponse n'est pas du JSON : %v", err)
	}
	for _, cle := range []string{"node_id", "nom_affiche", "role", "etat_enregistrement", "protocole_majeur", "protocole_mineur", "schema_version", "capacites"} {
		if _, ok := rendu[cle]; !ok {
			t.Errorf("la réponse ne rend pas %q", cle)
		}
	}
	for _, cleSecrete := range []string{"jeton", "appairage", "cle", "key", "secret"} {
		if rendu[cleSecrete] != nil {
			t.Errorf("un secret (%q) a trouvé sa place dans la réponse", cleSecrete)
		}
	}
}

func TestIdentiteNoeudSurvitAuRedemarrage(t *testing.T) {
	home := testHome(t)

	avant, err := noeudDuJour()
	if err != nil {
		t.Fatal(err)
	}
	if _, e := enregistreNoeud(roleAgent, enregistrementEnregistre); e != nil {
		t.Fatal(e.Code)
	}

	// Le redémarrage, joué : le cache de lecture est vidé, l'accueil est rerésolu
	// sur le MÊME magasin. Rien n'est gardé en mémoire d'un geste à l'autre.
	cacheBust(bkCluster)
	if err := os.Setenv("AJEAN_HOME", home); err != nil {
		t.Fatalf("retour sur le magasin d'origine : %v", err)
	}
	t.Cleanup(func() { _ = os.Unsetenv("AJEAN_HOME") })

	apres, ok := noeudEnRegistre()
	if !ok {
		t.Fatal("après redémarrage, l'identité n'est plus sur le disque")
	}
	if apres.NodeID != avant.NodeID {
		t.Errorf("l'empreinte a changé au redémarrage : %q puis %q", avant.NodeID, apres.NodeID)
	}
	if apres.EtatEnregistrement != enregistrementEnregistre {
		t.Errorf("l'état d'enregistrement est perdu au redémarrage, rendu %q", apres.EtatEnregistrement)
	}

	rejoue, err := noeudDuJour()
	if err != nil {
		t.Fatal(err)
	}
	if rejoue.NodeID != avant.NodeID {
		t.Errorf("noeudDuJour a retiré une empreinte au lieu de relire celle du disque : %q puis %q", avant.NodeID, rejoue.NodeID)
	}
}

func TestAccesNonAutoriseRefuseParLaCleDePilotage(t *testing.T) {
	testHome(t)
	if _, err := noeudDuJour(); err != nil {
		t.Fatal(err)
	}
	putStr(bkState, "web_key_hash", hashWebKey("cle-de-pilotage-du-test"))

	garde := requireWebAuth(handleClusterNode)

	sansCle := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/cluster/node", nil)
	req.RemoteAddr = "127.0.0.1:50000"
	garde(sansCle, req)
	if sansCle.Code != http.StatusUnauthorized {
		t.Errorf("sans clé, la route rend %d : un accès non autorisé se refuse, il ne se déguise pas en succès", sansCle.Code)
	}

	mauvaiseCle := httptest.NewRecorder()
	reqMauvaise := httptest.NewRequest(http.MethodGet, "/api/cluster/node", nil)
	reqMauvaise.RemoteAddr = "127.0.0.1:50000"
	reqMauvaise.Header.Set("Authorization", "Bearer pas-la-bonne")
	garde(mauvaiseCle, reqMauvaise)
	if mauvaiseCle.Code != http.StatusUnauthorized {
		t.Errorf("une mauvaise clé rend %d, elle doit être refusée comme aucune", mauvaiseCle.Code)
	}

	avecCle := httptest.NewRecorder()
	reqBonne := httptest.NewRequest(http.MethodGet, "/api/cluster/node", nil)
	reqBonne.RemoteAddr = "127.0.0.1:50000"
	reqBonne.Header.Set("Authorization", "Bearer cle-de-pilotage-du-test")
	garde(avecCle, reqBonne)
	if avecCle.Code != http.StatusOK {
		t.Errorf("la bonne clé rend %d, l'identité de sa propre machine doit être lisible par son pilote", avecCle.Code)
	}
}

func TestRouteIdentiteEnregistreeEtGardee(t *testing.T) {
	// newWebMux installe le moteur et garde un .part ouvert : pour savoir si la
	// route est déclarée, on lit la table de routage par son nom, comme le font
	// déjà les filets de la marque et des chargeurs de l'interface.
	source, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("la table de routage est illisible : %v", err)
	}
	lignes := strings.Split(string(source), "\n")
	trouvable := false
	for _, l := range lignes {
		if strings.Contains(l, `api("/api/cluster/node"`) {
			trouvable = true
			if !strings.Contains(l, "handleClusterNode") {
				t.Errorf("la route /api/cluster/node ne pointe pas sur handleClusterNode : %s", strings.TrimSpace(l))
			}
		}
	}
	if !trouvable {
		t.Fatal(`/api/cluster/node n'est pas déclarée par api() : le contrat serait du code mort, comme backup_bundle.go`)
	}
}
