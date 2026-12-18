package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func noeudDeTest(id, role string) ClusterNode {
	return ClusterNode{
		NodeID:             id,
		NomAffiche:         "poste-" + id,
		Role:               role,
		EtatEnregistrement: enregistrementEnregistre,
		Hote:               "127.0.0.1:18090",
		Systeme:            "windows/amd64",
		Version:            Version,
		Roles:              []string{travailGPUWorker},
	}
}

func TestLesQuatreRolesDeTravailSontAdmisEtCumulables(t *testing.T) {
	if len(rolesDeTravailAutorises) != 4 {
		t.Errorf("%d rôles de travail, le cahier en écrit 4 : hub, GPU, CPU, Hybrid", len(rolesDeTravailAutorises))
	}
	for _, role := range rolesDeTravailAutorises {
		if e := rolesDeTravailValides([]string{role}); e != nil {
			t.Errorf("le rôle %q est refusé seul : %s — %s", role, e.Code, e.Message)
		}
	}
	cumules := []string{travailHub, travailGPUWorker, travailCPUWorker, travailHybridWorker}
	if e := rolesDeTravailValides(cumules); e != nil {
		t.Errorf("les quatre rôles cumulés sont refusés : %s — %s. Le cahier : « Les rôles sont cumulables »", e.Code, e.Message)
	}
	if e := rolesDeTravailValides([]string{travailHub, travailGPUWorker}); e != nil {
		t.Errorf("Hub + GPU Worker refusé (%s) : le cahier exige « utiliser la machine du Hub comme Worker »", e.Code)
	}
	if e := rolesDeTravailValides(nil); e != nil {
		t.Errorf("aucun rôle de travail est refusé : %s — un Agent sans rôle de travail reste un Agent", e.Code)
	}
}

func TestRoleDeTravailInconnuEtDupliqueRefuses(t *testing.T) {
	for _, role := range []string{"gpu_worker", "GPU-Worker", "worker", "hub ", "agent"} {
		e := rolesDeTravailValides([]string{role})
		if e == nil {
			t.Errorf("le rôle %q est admis : la liste des rôles de travail n'est pas fermée", role)
			continue
		}
		if e.Code != "role_de_travail_inconnu" {
			t.Errorf("le rôle %q est refusé sous %q, attendu %q", role, e.Code, "role_de_travail_inconnu")
		}
		if e.Recu != role || e.Attendu == "" {
			t.Errorf("le refus du rôle %q ne nomme ni ce qui est reçu ni la liste admise", role)
		}
	}

	e := rolesDeTravailValides([]string{travailGPUWorker, travailCPUWorker, travailGPUWorker})
	if e == nil {
		t.Fatal("gpu-worker écrit deux fois est accepté")
	}
	if e.Code != "role_de_travail_duplique" {
		t.Errorf("doublon refusé sous %q, attendu %q", e.Code, "role_de_travail_duplique")
	}
}

func TestInscriptionAuRegistreEtConservationDeLIdentite(t *testing.T) {
	testHome(t)

	inscrit, e := enregistreNoeudDuRegistre(noeudDeTest("noeud-un", roleAgent))
	if e != nil {
		t.Fatalf("l'inscription est refusée : %s — %s", e.Code, e.Message)
	}
	if inscrit.PremiereVue == "" || inscrit.DerniereVue == "" {
		t.Fatal("le registre n'a pas daté l'inscription")
	}
	if inscrit.SchemaVersion != schemaVersion {
		t.Errorf("le registre a conservé schema_version = %d, attendu %d", inscrit.SchemaVersion, schemaVersion)
	}
	if inscrit.ProtocoleMajeur != protocoleMajeur {
		t.Errorf("le registre a conservé protocole_majeur = %d, attendu %d", inscrit.ProtocoleMajeur, protocoleMajeur)
	}

	premiere := inscrit.PremiereVue
	time.Sleep(1100 * time.Millisecond)

	reinscrit, e := enregistreNoeudDuRegistre(noeudDeTest("noeud-un", roleLesDeux))
	if e != nil {
		t.Fatalf("la réinscription est refusée : %s — %s", e.Code, e.Message)
	}
	if reinscrit.PremiereVue != premiere {
		t.Errorf("la première vue a été déplacée par la réinscription : %q puis %q", premiere, reinscrit.PremiereVue)
	}
	if !(reinscrit.DerniereVue > premiere) {
		t.Errorf("la dernière vue n'a pas avancé après une réinscription : %q puis %q", premiere, reinscrit.DerniereVue)
	}
	if reinscrit.Role != roleLesDeux {
		t.Errorf("le rôle n'a pas été tenu : %q", reinscrit.Role)
	}

	tous := noeudsDuRegistre()
	if len(tous) != 1 {
		t.Errorf("le registre rend %d entrées pour une seule inscription : « conserver leur identité »", len(tous))
	}
	if tous[0].NodeID != "noeud-un" {
		t.Errorf("le registre rend %q : l'identité n'est pas la sienne", tous[0].NodeID)
	}
}

func TestInscriptionRefuseCeQuiEstVide(t *testing.T) {
	testHome(t)

	vide := noeudDeTest("", roleAgent)
	if _, e := enregistreNoeudDuRegistre(vide); e == nil || e.Code != "noeud_sans_identifiant" {
		t.Error("une entrée sans identifiant est inscrite : elle serait invisible et éternelle")
	}

	sansRole := noeudDeTest("noeud-deux", "")
	if _, e := enregistreNoeudDuRegistre(sansRole); e == nil || e.Code != "noeud_sans_role" {
		t.Error("une entrée sans rôle est inscrite")
	} else if e.Recu != "noeud-deux" {
		t.Errorf("le refus ne nomme pas le nœud qu'il écarte : %q", e.Recu)
	}

	if len(noeudsDuRegistre()) != 0 {
		t.Error("le registre a gardé une entrée qu'il venait de refuser")
	}
}

func TestInscriptionRefuseUnRoleInconnu(t *testing.T) {
	testHome(t)

	for _, role := range []string{"worker-relais", "HUB", "agent ", "distributeur"} {
		if _, e := enregistreNoeudDuRegistre(noeudDeTest("noeud-trois", role)); e == nil || e.Code != "role_inconnu" {
			t.Errorf("le rôle d'identité %q est accepté par le registre", role)
		}
	}
}

func TestRevocationRefuseReinscriptionEtBattement(t *testing.T) {
	testHome(t)

	if _, e := enregistreNoeudDuRegistre(noeudDeTest("noeud-quatre", roleAgent)); e != nil {
		t.Fatal(e.Code)
	}
	revoque := noeudDeTest("noeud-quatre", roleAgent)
	revoque.EtatEnregistrement = enregistrementRevoque
	if _, e := enregistreNoeudDuRegistre(revoque); e != nil {
		t.Fatalf("la révocation elle-même est refusée : %s", e.Code)
	}

	if _, e := enregistreNoeudDuRegistre(noeudDeTest("noeud-quatre", roleAgent)); e == nil {
		t.Error("un nœud révoqué se réinscrit tout seul : la révocation est une décision, pas un état qui s'use")
	} else if e.Code != "noeud_revoque" {
		t.Errorf("réinscription refusée sous %q, attendu %q", e.Code, "noeud_revoque")
	}

	if _, e := battementNoeud("noeud-quatre"); e == nil {
		t.Error("un nœud révoqué se maintient en vie par ses battements")
	} else if e.Code != "noeud_revoque" {
		t.Errorf("battement refusé sous %q, attendu %q", e.Code, "noeud_revoque")
	}

	if vie := vieDuNoeud(noeudsDuRegistre()[0]); vie != vieRegistreRevoque {
		t.Errorf("le registre dit %q d'un nœud révoqué", vie)
	}
}

func TestBattementDUnNoeudInconnu(t *testing.T) {
	testHome(t)

	if _, e := battementNoeud("fantome"); e == nil || e.Code != "noeud_inconnu_du_registre" {
		t.Error("le Hub bat au rythme d'un nœud qu'il n'a jamais enregistré")
	} else if e.Recu != "fantome" {
		t.Errorf("le refus ne nomme pas le nœud inconnu : %q", e.Recu)
	}
}

func TestBattementSansIdentifiant(t *testing.T) {
	testHome(t)

	for _, id := range []string{"", "   "} {
		if _, e := battementNoeud(id); e == nil || e.Code != "noeud_sans_identifiant" {
			t.Errorf("un battement d'identifiant %q est accepté : il ne dit rien de personne", id)
		}
	}
}

func TestDeconnexionDetecteeApresQuatreBattements(t *testing.T) {
	testHome(t)

	if dureeHeartbeatSecondes != 15 {
		t.Errorf("le battement est de %d secondes", dureeHeartbeatSecondes)
	}
	if mortsApresBattementsManques != 4 {
		t.Errorf("le Hub déclare sans vie après %d battements manqués", mortsApresBattementsManques)
	}
	if attendu := time.Duration(15*4) * time.Second; plafondSilenceDuRegistre() != attendu {
		t.Errorf("le plafond de silence est %v, attendu %v", plafondSilenceDuRegistre(), attendu)
	}
	if lu := seuilSansVieLu(); !strings.Contains(lu, "60") {
		t.Errorf("le seuil se lit %q : il doit se lire en secondes", lu)
	}

	vivant := noeudDeTest("noeud-vivant", roleAgent)
	vivant.DerniereVue = time.Now().UTC().Format(time.RFC3339)
	if vie := vieDuNoeud(vivant); vie != vieRegistreVivant {
		t.Errorf("un nœud vu à l'instant est %q", vie)
	}

	juste := noeudDeTest("noeud-juste", roleAgent)
	juste.DerniereVue = time.Now().UTC().Add(-59 * time.Second).Format(time.RFC3339)
	if vie := vieDuNoeud(juste); vie != vieRegistreVivant {
		t.Errorf("un silence de 59 s est déjà %q : le plafond est de 60 s", vie)
	}

	mort := noeudDeTest("noeud-mort", roleAgent)
	mort.DerniereVue = time.Now().UTC().Add(-61 * time.Second).Format(time.RFC3339)
	if vie := vieDuNoeud(mort); vie != vieRegistreSansVie {
		t.Errorf("un silence de 61 s est %q, attendu %q", vie, vieRegistreSansVie)
	}

	attente := noeudDeTest("noeud-attente", roleAgent)
	attente.EtatEnregistrement = enregistrementEnAttente
	if vie := vieDuNoeud(attente); vie != vieRegistreEnAttenteVie {
		t.Errorf("un nœud en attente de validation est %q : il ne compte pas comme vivant", vie)
	}
}

func TestJamaisVuSansDate(t *testing.T) {
	testHome(t)

	sansDate := noeudDeTest("noeud-sans-date", roleAgent)
	sansDate.DerniereVue = ""
	if vie := vieDuNoeud(sansDate); vie != vieRegistreJamaisVu {
		t.Errorf("une entrée sans date est %q : le Hub ne peut pas la dire vivante", vie)
	}
	if _, e := ageDuNoeud(sansDate); e == nil || e.Code != "noeud_sans_derniere_vue" {
		t.Error("l'âge d'une entrée sans date se calcule sans erreur")
	}
}

func TestDerniereVueIllegible(t *testing.T) {
	testHome(t)

	fausse := noeudDeTest("noeud-fausse-date", roleAgent)
	fausse.DerniereVue = "hier vers 17h"
	if _, e := ageDuNoeud(fausse); e == nil || e.Code != "derniere_vue_illegible" {
		t.Error("une date illisible ne rend pas d'erreur nommée")
	} else if e.Recu != "hier vers 17h" {
		t.Errorf("l'erreur ne rend pas la date qu'elle n'a pas pu lire : %q", e.Recu)
	}
	if vie := vieDuNoeud(fausse); vie != vieRegistreJamaisVu {
		t.Errorf("une date illisible rend %q : le Hub ne devine pas", vie)
	}
}

func TestCarteDuRegistreRendueParLaRoute(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}

	for _, n := range []ClusterNode{
		noeudDeTest("noeud-vivant", roleLesDeux),
		noeudDeTest("noeud-mort", roleAgent),
	} {
		if _, e := enregistreNoeudDuRegistre(n); e != nil {
			t.Fatal(e.Code)
		}
	}
	mort := noeudDeTest("noeud-mort", roleAgent)
	mort.DerniereVue = time.Now().UTC().Add(-90 * time.Second).Format(time.RFC3339)
	if err := putJSON(bkNoeuds, cleNoeud+":noeud-mort", mort); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/registry", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("la carte du registre rend %d", rec.Code)
	}

	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("la carte n'est pas du JSON : %v", err)
	}
	if total, _ := rendu["total"].(float64); total != 2 {
		t.Errorf("la carte rend %v entrées, attendu 2", rendu["total"])
	}
	if vivants, _ := rendu["vivants"].(float64); vivants != 1 {
		t.Errorf("la carte rend %v vivants, attendu 1", rendu["vivants"])
	}
	if sansVie, _ := rendu["sans_vie"].(float64); sansVie != 1 {
		t.Errorf("la carte rend %v sans vie, attendu 1 : « détecter leur déconnexion »", rendu["sans_vie"])
	}
	if lu, _ := rendu["seuil_sans_vie_lu"].(string); !strings.Contains(lu, "60") {
		t.Errorf("la carte ne rend pas le seuil sans vie en clair : %v", rendu["seuil_sans_vie_lu"])
	}
	if rep, _ := rendu["repartition_gpu_active"].(bool); rep {
		t.Error("la répartition GPU est annoncée active : le cahier la garde pour la mission 06")
	}
	if roles, ok := rendu["roles_de_travail_admis"].([]any); !ok || len(roles) != 4 {
		t.Errorf("la carte rend %v rôles de travail admis", rendu["roles_de_travail_admis"])
	}

	lignes, ok := rendu["registre"].([]any)
	if !ok || len(lignes) != 2 {
		t.Fatalf("la carte ne rend pas ses entrées : %v", rendu["registre"])
	}
	for _, l := range lignes {
		m, _ := l.(map[string]any)
		for _, champ := range []string{"node_id", "nom_affiche", "hote", "systeme", "version", "etat", "vie", "role", "roles", "derniere_vue"} {
			if _, vu := m[champ]; !vu {
				t.Errorf("l'entrée %v ne rend pas %q : le cahier demande nom, adresse, système, version, état, rôles, dernière activité", m["node_id"], champ)
			}
		}
		if m["node_id"] == "noeud-mort" {
			if bm, _ := m["battements_manques"].(float64); bm < 4 {
				t.Errorf("le nœud sans vie rend %v battements manqués, attendu au moins 4", bm)
			}
		}
	}

	if strings.Contains(rec.Body.String(), "sk-") {
		t.Error("un secret traverse la carte du registre")
	}
}

func TestRegistreEteintSeDitEtASaPorte(t *testing.T) {
	testHome(t)

	if !registreEteint() {
		t.Error("le registre s'allume tout seul : le cahier exige « rester compatible avec son fonctionnement autonome », le défaut est seul, comme le pont (parallelBridgeRequested)")
	}

	rec := httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/registry", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("le registre éteint rend %d, attendu 503", rec.Code)
	}
	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatal(err)
	}
	if code, _ := rendu["code"].(string); code != "registre_eteint" {
		t.Errorf("le registre éteint rend %v", rendu["code"])
	}
	message, _ := rendu["message"].(string)
	if !strings.Contains(message, "seul") {
		t.Errorf("le refus ne dit pas que le mode autonome tient : %q", message)
	}
	if !strings.Contains(message, "activer") {
		t.Errorf("le refus ne nomme pas sa propre porte : %q", message)
	}

	rec = httptest.NewRecorder()
	corps, err := json.Marshal(noeudDeTest("noeud-allume", roleAgent))
	if err != nil {
		t.Fatal(err)
	}
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodPost, "/api/cluster/registry?activer=1", strings.NewReader(string(corps))))
	if rec.Code != http.StatusOK {
		t.Fatalf("la porte d'allumage rend %d, attendu 200 : le registre serait éteint sans remède (%s)", rec.Code, rec.Body.String())
	}
	if registreEteint() {
		t.Error("le POST d'allumage n'a pas allumé le registre")
	}
	if !getJSON(bkNoeuds, cleNoeud+":noeud-allume", &ClusterNode{}) {
		t.Error("le POST qui allume n'inscrit pas le nœud qu'il reçoit : la porte serait un mot sans effet")
	}

	rec = httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/registry", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("le registre rallumé rend %d", rec.Code)
	}
}

func TestRouteRegistreEnregistreeEtGardee(t *testing.T) {
	source, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("la table de routage est illisible : %v", err)
	}
	trouvable := false
	for _, l := range strings.Split(string(source), "\n") {
		if strings.Contains(l, `api("/api/cluster/registry"`) {
			trouvable = true
			if !strings.Contains(l, "handleClusterRegistre") {
				t.Errorf("la route /api/cluster/registry ne pointe pas sur handleClusterRegistre : %s", strings.TrimSpace(l))
			}
		}
	}
	if !trouvable {
		t.Fatal(`/api/cluster/registry n'est pas déclarée par api() : le registre serait du code mort`)
	}

	handler, err := os.ReadFile("cluster_registre.go")
	if err != nil {
		t.Fatalf("le fichier du registre est illisible : %v", err)
	}
	for _, attendu := range []string{"enregistreNoeudDuRegistre(n)", "battementNoeud(r.URL.Query().Get(\"node_id\"))", "vieDuNoeud(n)", "carteRegistre()"} {
		if !strings.Contains(string(handler), attendu) {
			t.Errorf("le registre ne joue pas %s : la règle serait un symbole mort", attendu)
		}
	}
}

func TestRegistreSurvitAuRedemarrage(t *testing.T) {
	testHome(t)

	if _, e := enregistreNoeudDuRegistre(noeudDeTest("noeud-persiste", roleAgent)); e != nil {
		t.Fatal(e.Code)
	}

	var relu ClusterNode
	if !getJSON(bkNoeuds, cleNoeud+":noeud-persiste", &relu) {
		t.Fatal("le registre n'a rien écrit dans le magasin : rien ne survivrait à un redémarrage")
	}
	if relu.NodeID != "noeud-persiste" {
		t.Errorf("le magasin rend %q", relu.NodeID)
	}

	recommence, e := battementNoeud("noeud-persiste")
	if e != nil {
		t.Fatalf("après redémarrage, le battement est refusé : %s — %s", e.Code, e.Message)
	}
	if recommence.PremiereVue != relu.PremiereVue {
		t.Errorf("le battement a déplacé la première vue : %q puis %q", relu.PremiereVue, recommence.PremiereVue)
	}
	if len(noeudsDuRegistre()) != 1 {
		t.Error("le registre rend plusieurs entrées pour une identité unique : « conserver leur identité »")
	}
}
