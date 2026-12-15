package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// La version qu'un poste annonce de lui-même au registre doit être celle du
// binaire qui bat, pas celle du jour où il s'est inscrit pour la première fois.
//
// Mesuré le 15/12 sur le poste de Julien, port 18090 : /api/status rend 2.3.2,
// la ligne de CE poste au registre rend 1.4.2. La cause est lue : Version n'est
// publiée qu'à l'inscription (cluster_agent.go:311), le battement ne touche que
// DerniereVue (cluster_registre.go:133), et NodeHeartbeat (contracts.go:252-267)
// n'a AUCUN champ Version — le corriger par le battement serait un changement de
// protocole, donc un arbitrage de Julien. La voie d'ici est locale : le nœud qui
// battement chez lui se ressaisit lui-même, sans réseau.
//
// Le registre se corrige déjà ainsi pour SchemaVersion et ProtocoleMajeur à
// l'inscription (cluster_registre.go:108-114).
//
// ⚠ Ce geste ne doit PAS toucher la version d'un nœud DISTANT : le battement
// reçu par le Hub ne porte pas de version, l'inventer l'écraserait. D'où le
// troisième filet, vert d'avance, qui ferme la porte.

// Le geste se joue par la voie locale du battement, qui passe par l'identité de
// CE poste (noeudDuJour) et par son propre registre.
func TestLeBattementLocalRappelleLaVersionDuBinaire(t *testing.T) {
	testHome(t)
	// Le poste A un GPU relevé : ses rôles de travail portent « gpu_worker », là
	// où son inscription ne les en portait pas. Sans ce décalage, l'assertion des
	// rôles serait satisfaite des deux côtés et muette à la casse.
	unGPUReleve(t)

	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	identite, err := noeudDuJour()
	if err != nil {
		t.Fatal(err)
	}

	// Le poste s'est inscrit sous un millésime d'avant, comme celui du 6/12, et
	// avec les champs que le Hub pose a l'inscription (hote, roles, port, systeme).
	vieux := "1.4.2"
	inscrit, e := enregistreNoeudDuRegistre(ClusterNode{
		NodeID:             identite.NodeID,
		NomAffiche:         identite.NomAffiche,
		Role:               roleAgent,
		EtatEnregistrement: enregistrementEnregistre,
		Systeme:            "windows/amd64",
		Hote:               "127.0.0.1",
		PortInterface:      18293,
		Roles:              []string{travailHub, travailCPUWorker},
		Version:            vieux,
	})
	if e != nil {
		t.Fatalf("l'inscription est refusée : %s — %s", e.Code, e.Message)
	}
	if inscrit.Version != vieux {
		t.Fatalf("le registre a posé %q, attendu %q", inscrit.Version, vieux)
	}
	premiere := inscrit.PremiereVue

	if _, e := battementLocalDuNoeud(); e != nil {
		t.Fatalf("le battement local est refusé : %s — %s", e.Code, e.Message)
	}

	relu, trouve := relitNoeudDuRegistre(identite.NodeID)
	if !trouve {
		t.Fatal("le nœud a disparu du registre")
	}
	if relu.Version != Version {
		t.Errorf("le registre annonce encore la version %q, attendu %q : le poste tourne sous le millésime qui bat, la ligne du registre date de son inscription", relu.Version, Version)
	}

	// Ressaisir sa version ne doit pas faire neuf : la première vue est l'heure
	// où le nœud s'est manifesté pour la première fois, pas la dernière fois
	// qu'il a changé de binaire.
	if relu.PremiereVue != premiere {
		t.Errorf("la première vue a été déplacée par la reprise de la version : %q puis %q", premiere, relu.PremiereVue)
	}

	// La ligne suit le POSTE, pas le jour de son appairage. Mesuré le 15/12 sur le
	// poste de Julien : port_interface 18293 au registre alors que le poste écoute
	// 18090, et système, rôles et version figés à l'inscription. Ces trois-là se
	// relisent chez soi, à l'heure du battement, par les voies mêmes de
	// l'inscription (cluster_agent.go:49, :53, :186). Le filet du 15/12 au soir
	// FIGEAIT le port à sa valeur d'inscription : l'attente est retournée ici, et
	// c'est le poste qui fait foi.
	if relu.PortInterface != portInterfaceDeclare() {
		t.Errorf("le port de la ligne est %d, attendu %d : la ligne du registre est restée figée au port déclaré le jour de l'appairage", relu.PortInterface, portInterfaceDeclare())
	}
	if relu.Systeme != systemeDuNoeud() {
		t.Errorf("le système de la ligne est %q, attendu %q : la ligne du registre est restée figée au système du jour de l'appairage", relu.Systeme, systemeDuNoeud())
	}
	if attendu := rolesDeTravailDuNoeud(); !slices.Equal(relu.Roles, attendu) {
		t.Errorf("la ligne porte les rôles %v, attendu %v : les capacités du poste ne suivent plus le poste", relu.Roles, attendu)
	}
	// L'hôte, lui, NE SE RELIT PAS chez soi : le poste ne l'a pas lui-même à
	// l'inscription (cluster_agent.go:302-313 ne le pose pas). Le réinventer
	// écraserait ce que le Hub sait. Il reste donc celui de l'inscription.
	if relu.Hote != inscrit.Hote {
		t.Errorf("l'hôte de la ligne est %q, attendu %q : le battement local n'a aucune mesure de l'hôte, il ne doit pas en inventer une", relu.Hote, inscrit.Hote)
	}

	// Et la carte du registre, celle que l'interface affiche, rend la même.
	rec := httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodGet, cheminRegistreDuHub, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("la carte du registre rend %d", rec.Code)
	}
	var rendu struct {
		Registre []struct {
			NodeID  string `json:"node_id"`
			Version string `json:"version"`
		} `json:"registre"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("la carte n'est pas du JSON : %v", err)
	}
	if len(rendu.Registre) != 1 {
		t.Fatalf("la carte rend %d lignes, attendu 1", len(rendu.Registre))
	}
	if rendu.Registre[0].Version != Version {
		t.Errorf("la carte rend version = %q, attendu %q : l'écran du cluster ment sur le millésime du poste", rendu.Registre[0].Version, Version)
	}
}

// TestLeBattementLocalRetireUnGPUQuiENEstPlus : le symptôme mesuré du poste de
// Julien, à l'envers du filet d'au-dessus. Le poste s'est inscrit avec
// « gpu_worker » ; la carte est partie (rebranchée, moteur rendu muet). Sa ligne
// au registre portait ENCORE le rôle, et le Hub place sur les rôles : il prêtait
// du travail de GPU à une machine qui n'en avait plus.
func TestLeBattementLocalRetireUnGPUQuiENEstPlus(t *testing.T) {
	testHome(t)
	nommeUnGPUReleve(t)

	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	identite, err := noeudDuJour()
	if err != nil {
		t.Fatal(err)
	}
	inscrit, e := enregistreNoeudDuRegistre(ClusterNode{
		NodeID:             identite.NodeID,
		NomAffiche:         identite.NomAffiche,
		Role:               roleAgent,
		EtatEnregistrement: enregistrementEnregistre,
		Systeme:            "linux/amd64",
		Version:            "1.4.2",
		Roles:              []string{travailHub, travailCPUWorker, travailGPUWorker},
	})
	if e != nil {
		t.Fatalf("l'inscription est refusée : %s — %s", e.Code, e.Message)
	}
	if len(inscrit.Roles) != 3 {
		t.Fatalf("l'inscription a posé %d rôles, attendu 3", len(inscrit.Roles))
	}

	if _, e := battementLocalDuNoeud(); e != nil {
		t.Fatalf("le battement local est refusé : %s — %s", e.Code, e.Message)
	}

	relu, trouve := relitNoeudDuRegistre(identite.NodeID)
	if !trouve {
		t.Fatal("le nœud a disparu du registre")
	}
	attendu := rolesDeTravailDuNoeud()
	if !slices.Equal(relu.Roles, attendu) {
		t.Errorf("la ligne porte les rôles %v, attendu %v : le Hub peut encore prêter un GPU qui n'est plus là", relu.Roles, attendu)
	}
	for _, r := range attendu {
		if r == travailGPUWorker {
			t.Error("le contrôle est mal posé : le relevé de ce test ne doit aucun GPU")
		}
	}
	if relu.Systeme != systemeDuNoeud() {
		t.Errorf("le système de la ligne est %q, attendu %q", relu.Systeme, systemeDuNoeud())
	}
}

// Un nœud révoqué ne se ressaisit pas sa version : la révocation est une
// décision, et le battement doit continuer de la dire comme avant mon geste.
func TestLeBattementLocalNeRouvrePasUnNoeudRevoque(t *testing.T) {
	testHome(t)

	identite, err := noeudDuJour()
	if err != nil {
		t.Fatal(err)
	}
	if _, e := enregistreNoeudDuRegistre(ClusterNode{
		NodeID:             identite.NodeID,
		NomAffiche:         identite.NomAffiche,
		Role:               roleAgent,
		EtatEnregistrement: enregistrementRevoque,
		Version:            "1.4.2",
	}); e != nil {
		t.Fatalf("l'inscription du nœud révoqué est refusée : %s — %s", e.Code, e.Message)
	}

	_, e := battementLocalDuNoeud()
	if e == nil {
		t.Fatal("le battement d'un nœud révoqué est accepté : la révocation ne tient plus")
	}
	if e.Code != "noeud_revoque" {
		t.Errorf("le battement refuse avec %q, attendu %q", e.Code, "noeud_revoque")
	}

	relu, trouve := relitNoeudDuRegistre(identite.NodeID)
	if !trouve {
		t.Fatal("le nœud révoqué a disparu du registre")
	}
	if relu.EtatEnregistrement != enregistrementRevoque {
		t.Errorf("l'état du nœud est %q, attendu %q", relu.EtatEnregistrement, enregistrementRevoque)
	}
	if relu.Version != "1.4.2" {
		t.Errorf("la version du nœud révoqué est passée à %q : ressaisir sa version aurait rouvert sa révocation", relu.Version)
	}
}

// La voie du Hub, fermée d'avance : un battement reçu ne porte pas de version
// (NodeHeartbeat n'a pas ce champ). Le Hub qui l'inventerait écraserait le
// millésime d'un poste qu'il ne peut pas connaître. Ce filet est VERT avant
// tout geste : il ferme la porte pour qu'on ne l'ouvre pas par inadvertance.
func TestLeBattementRecuParLeHubNeChangePasLaVersion(t *testing.T) {
	testHome(t)

	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	distant, e := enregistreNoeudDuRegistre(ClusterNode{
		NodeID:             "poste-distant",
		NomAffiche:         "poste-distant",
		Role:               roleAgent,
		EtatEnregistrement: enregistrementEnregistre,
		Version:            "1.4.2",
	})
	if e != nil {
		t.Fatalf("l'inscription du poste distant est refusée : %s — %s", e.Code, e.Message)
	}

	// La date se lit a la seconde (RFC3339) : deux ecritures dans la meme seconde
	// ne se distinguent pas. Le filet du registre d'a cote dort deja 1,1 s pour la
	// meme raison (cluster_registre_test.go:89).
	time.Sleep(1100 * time.Millisecond)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, cheminRegistreDuHub+"?node_id=poste-distant", nil)
	handleClusterRegistre(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("le battement du poste distant rend %d : %s", rec.Code, rec.Body.String())
	}

	relu, trouve := relitNoeudDuRegistre("poste-distant")
	if !trouve {
		t.Fatal("le poste distant a disparu du registre")
	}
	if relu.Version != distant.Version {
		t.Errorf("le Hub a change la version du poste distant : %q puis %q — un battement ne porte pas de version, le Hub ne peut pas la connaitre", distant.Version, relu.Version)
	}
	if relu.DerniereVue <= distant.DerniereVue {
		t.Errorf("le battement n'a pas date le poste distant : %q puis %q", distant.DerniereVue, relu.DerniereVue)
	}
}
