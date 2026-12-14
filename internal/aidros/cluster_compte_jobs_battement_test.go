package aidros

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Filets de l'unité « compte des tâches du nœud » de la MISSION 07 du cahier, jouée
// sur la rubrique INTERFACE (l.719-728) : « Créer une vue matérielle du cluster
// avec : machines ; GPU ; VRAM utilisée ; VRAM disponible ; tâches ; réservations ;
// moteurs actifs. »
//
// Le contrat portait le nombre depuis le dépôt du cluster : NodeHeartbeat.CompteJobs
// (contracts.go:257), rendu SANS omitempty donc toujours présent sur le réseau, et
// déjà nommé par un filet des contrats (cluster_contracts_test.go:49). Rien d'autre
// ne le nommait : mesure 14/12 ~12h40, sur le 2.3.1 en service, « git grep
// CompteJobs » ne rendait QUE ces deux lignes. La ligne du registre affichait donc
// « 0 tâches » pour un poste dont le magasin venait de recevoir deux jobs, tandis
// que le compteur du Hub en rendait 9. Le trou du 10/12 (pilote, architecture), du
// 11/12 (modèles), du 13/12 au matin (stockage) et du 13/12 après-midi (moteurs
// actifs), joué une cinquième fois : contrat conforme, donnée jamais née.
//
// TROIS nombres portent le mot « tâches », et cette tranche n'en déplace AUCUN.
//   - « taches », par nœud : les BAUX que ce nœud tient. Un filet du 5/12 le dit en
//     toutes lettres (cluster_vue_materielle_test.go:333-341) : « un job en file ne
//     se rattache à personne », le compte du magasin « gonflerait la vue ». Ce filet
//     est la raison pour laquelle le compte du battement reçoit sa PROPRE clé : le
//     faire glisser sous « taches » l'aurait fait passer sur un filet vert en
//     reniant ce qu'il juge.
//   - « taches_du_battement », par nœud : ce que l'Agent a compté dans SON magasin
//     au moment de battre. C'est la donnée de cette tranche.
//   - « taches_du_magasin », en agrégat : le magasin lu en direct par le Hub.
//     Sur ce poste, Agent et Hub partagent le même magasin : les deux nombres sont
//     égaux ICI, et ne le seront pas sur un cluster de deux machines. Un filet qui
//     les confondrait ne le verrait jamais.
//
// L'ABSENCE reste l'absence (règle du 9/12) : la vue est appelée avec un
// NodeHeartbeat zéro pour un nœud JAMAIS battu (cluster_registre.go:225). Y lire le
// compte peindrait un « 0 tâches » que personne n'a mesuré. La présence se juge
// donc sur la DATE du battement, jamais sur la valeur du nombre.

// jobsAuMagasin : n jobs écrits au magasin par la voie du contrat, et leur compte.
// Écrire par ecrireLeJob (la voie de production) et non en vrac : un compte lu sur
// des objets jamais écrits ne jugerait pas la voie.
func jobsAuMagasin(t *testing.T, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		j := jobNeuf("sonde.compte", "demande-compte", "")
		j.JobID = identifiantDuJob("job")
		if e := ecrireLeJob(j); e != nil {
			t.Fatalf("écrire le job %d : %s — %s", i, e.Code, e.Message)
		}
	}
}

// batsParLaVoie : le nœud bat par battementDuNoeud (la voie de production) et son
// battement est consigné. noeudVivantEtBattu pose un battement ECRT A LA MAIN, sans
// compte : juger le nombre du battement sur ce battement-là, ce serait lire un zéro
// que personne n'a mesuré (la leçon du 8/12 : la fixture fait un rouge sur du code
// juste, ou un vert sur une hypothèse jamais posée).
func batsParLaVoie(t *testing.T, id string) {
	t.Helper()
	hb, e := battementDuNoeud(id)
	if e != nil {
		t.Fatalf("battre %s : %s", id, e.Code)
	}
	if e := consigneBattementDuNoeud(hb); e != nil {
		t.Fatalf("consigner le battement de %s : %s", id, e.Code)
	}
}

// regexpDeLaLigne : le CORPS d'une fonction du JS, découpé pour qu'une garde nommée
// ne soit pas satisfaite par une autre fonction du même fichier (la leçon du 28/11 :
// une forme cherchée dans tout le fichier est levée par n'importe lequel des sites).
// La fonction est ancrée sur son en-tête ; introuvable, le filet meurt au lieu de
// rendre un faux vert.
func regexpDeLaLigne(t *testing.T, vue, fonction string) string {
	t.Helper()
	m := regexp.MustCompile(`(?s)function ` + fonction + `\([^)]*\)\s*\{.*?\n\}`).FindString(vue)
	if m == "" {
		t.Fatalf("aucune fonction %s dans la vue : la carte n'a plus de quoi se peindre, le filet ne voit plus rien", fonction)
	}
	return m
}

// TestLeBattementCompteLesJobsDeSonMagasin : la voie de production. Le compte vient
// du magasin, pas d'un réglage, et il suit ce qu'on y écrit.
func TestLeBattementCompteLesJobsDeSonMagasin(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}

	hb, e := battementDuNoeud("poste-sans-job")
	if e != nil {
		t.Fatal(e.Code)
	}
	if hb.CompteJobs != 0 {
		t.Errorf("un magasin vide rend %d jobs, attendu 0 : le compte ne part pas de rien", hb.CompteJobs)
	}

	jobsAuMagasin(t, 3)
	riche, e := battementDuNoeud("poste-trois-jobs")
	if e != nil {
		t.Fatal(e.Code)
	}
	if riche.CompteJobs != 3 {
		t.Errorf("le battement compte %d jobs pour trois écrits : la voie ne lit pas le magasin", riche.CompteJobs)
	}
}

// TestLeCompteTraverseLeMagasinDesBattements : le battement passe par bbolt. Sans ce
// maillon le nombre ne quitte jamais la machine, et le Hub n'a rien à lire.
func TestLeCompteTraverseLeMagasinDesBattements(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	jobsAuMagasin(t, 2)

	hb, e := battementDuNoeud("poste-au-compte")
	if e != nil {
		t.Fatal(e.Code)
	}
	if e := consigneBattementDuNoeud(hb); e != nil {
		t.Fatal(e.Code)
	}
	relu, vu := battementConserve("poste-au-compte")
	if !vu {
		t.Fatal("le battement ne se relit pas dans le magasin")
	}
	if relu.CompteJobs != 2 {
		t.Errorf("le compte relu vaut %d, attendu 2 : le nombre ne traverse pas le magasin", relu.CompteJobs)
	}
}

// TestLaVueRendLeCompteDuBattement : la vue matérielle du cahier rend le nombre sous
// sa clé, en JSON, tel que la vue le reçoit. Jugé au JSON et non à la table Go (la
// leçon du 31/10 : un test qui vérifie la table Go et non le JSON reçu ne teste rien).
func TestLaVueRendLeCompteDuBattement(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	jobsAuMagasin(t, 4)

	hb, e := battementDuNoeud("poste-a-vue")
	if e != nil {
		t.Fatal(e.Code)
	}
	brut, err := json.Marshal(carteDuNoeud("poste-a-vue", hb))
	if err != nil {
		t.Fatal(err)
	}
	var rendu map[string]json.RawMessage
	if err := json.Unmarshal(brut, &rendu); err != nil {
		t.Fatal(err)
	}
	objet, presente := rendu[cleTachesDuBattement]
	if !presente {
		t.Fatalf("la vue omet %q : %s", cleTachesDuBattement, brut)
	}
	var taches map[string]int
	if err := json.Unmarshal(objet, &taches); err != nil {
		t.Fatalf("%q ne se lit pas comme un objet : %s", cleTachesDuBattement, objet)
	}
	if taches["total"] != 4 {
		t.Errorf("la vue rend %v pour quatre jobs, attendu total 4", taches)
	}
}

// TestLeCompteDuBattementNeDeplacePasCeluiDesBaux : les deux nombres coexistent,
// chacun sous son nom, avec des valeurs DISTINCTES. C'est le filet de ma propre
// tentation : faire glisser le compte du battement sous la clé « taches » rendait
// les filets du 5/12 verts en reniant ce qu'ils jugent. Ici les deux sont lus, et
// s'ils devenaient le même nombre, l'un des deux serait faux.
func TestLeCompteDuBattementNeDeplacePasCeluiDesBaux(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "poste-a-baux", []*int{intPtr(6000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	if _, e := placeLeJob(jobID); e != nil {
		t.Fatalf("placer le job : %s — %s", e.Code, e.Message)
	}
	batsParLaVoie(t, "poste-a-baux")

	carte := carteDuRegistre(t)
	mat := materielDe(t, carte, "poste-a-baux")

	baux, _ := mat[cleTaches].(map[string]any)
	if baux == nil {
		t.Fatalf("le compte des baux a disparu de la vue : %v", mat[cleTaches])
	}
	if n, _ := baux["total"].(float64); int(n) != 1 {
		t.Errorf("les baux du nœud rendent %v, attendu 1 : le compte des tâches du nœud a été déplacé", baux["total"])
	}

	battement, _ := mat[cleTachesDuBattement].(map[string]any)
	if battement == nil {
		t.Fatalf("le compte du battement n'est pas rendu : %v", mat[cleTachesDuBattement])
	}
	if n, _ := battement["total"].(float64); int(n) != 1 {
		t.Errorf("le compte du battement rend %v, attendu 1", battement["total"])
	}
}

// TestUnJobEnFileResteLeCompteDuBattement : le job que PERSONNE ne tient est compté
// par le battement (il est au magasin) et par AUCUN bail (il ne se rattache à
// personne). Les deux nombres doivent différer — c'est la mesure qui les sépare.
func TestUnJobEnFileResteLeCompteDuBattement(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "teneur", []*int{intPtr(6000)}, nil)
	tenu := jobEnFileAuMagasin(t, 4096, 600)
	if _, e := placeLeJob(tenu); e != nil {
		t.Fatalf("placer le job tenu : %s", e.Code)
	}
	orphelin := jobEnFileAuMagasin(t, 2048, 600)
	if _, vu := jobDuMagasin(orphelin); !vu {
		t.Fatal("le job en file n'est pas au magasin")
	}
	batsParLaVoie(t, "teneur")

	carte := carteDuRegistre(t)
	mat := materielDe(t, carte, "teneur")
	baux, _ := mat[cleTaches].(map[string]any)
	battement, _ := mat[cleTachesDuBattement].(map[string]any)
	if baux == nil || battement == nil {
		t.Fatalf("un des deux comptes manque : %v / %v", mat[cleTaches], mat[cleTachesDuBattement])
	}
	if n, _ := baux["total"].(float64); int(n) != 1 {
		t.Errorf("les baux rendent %v, attendu 1 (le seul job tenu)", baux["total"])
	}
	if n, _ := battement["total"].(float64); int(n) != 2 {
		t.Errorf("le battement rend %v jobs, attendu 2 : le job en file, que personne ne tient, doit être compté par l'Agent", battement["total"])
	}
}

// TestUnNoeudJamaisBattuNeCompteRien : la vue tourne avec un battement zéro pour un
// nœud jamais battu. Rendre « total: 0 » peindrait une mesure que personne n'a
// prise ; la clé doit être ABSENTE.
func TestUnNoeudJamaisBattuNeCompteRien(t *testing.T) {
	testHome(t)
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	jobsAuMagasin(t, 2)

	brut, err := json.Marshal(carteDuNoeud("jamais-battu", NodeHeartbeat{NodeID: "jamais-battu"}))
	if err != nil {
		t.Fatal(err)
	}
	var rendu map[string]json.RawMessage
	if err := json.Unmarshal(brut, &rendu); err != nil {
		t.Fatal(err)
	}
	if objet, presente := rendu[cleTachesDuBattement]; presente {
		t.Errorf("un nœud jamais battu rend %q = %s : un zéro inventé, l'absence doit rester l'absence",
			cleTachesDuBattement, objet)
	}
	if _, presente := rendu[cleTaches]; !presente {
		t.Error("le compte des baux doit rester rendu, lui : la vue en dépend")
	}
}

// TestLaLigneDuRegistreRendLeCompte : la route, jouée jusqu'à la ligne du nœud —
// c'est ELLE que la carte du cluster lit. Le 13/12, la donnée sortait du battement
// sans jamais atteindre la ligne ; juger la vue seule aurait laissé ce trou ouvert.
func TestLaLigneDuRegistreRendLeCompte(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	jobsAuMagasin(t, 3)
	if _, e := enregistreNoeudDuRegistre(noeudDeTest("poste-battu", roleAgent)); e != nil {
		t.Fatal(e.Code)
	}
	hb, e := battementDuNoeud("poste-battu")
	if e != nil {
		t.Fatal(e.Code)
	}
	if e := consigneBattementDuNoeud(hb); e != nil {
		t.Fatal(e.Code)
	}

	ligne := ligneDe(t, carteDuRegistre(t), "poste-battu")
	objet, presente := ligne[cleMateriel]
	if !presente {
		t.Fatalf("la ligne ne rend pas d'objet matériel : %v", ligne[cleMateriel])
	}
	mat, _ := objet.(map[string]any)
	compte, presente := mat[cleTachesDuBattement]
	if !presente {
		t.Fatalf("la ligne du registre omet %q : l'écran n'aurait rien à afficher", cleTachesDuBattement)
	}
	objetCompte, _ := compte.(map[string]any)
	if n, _ := objetCompte["total"].(float64); int(n) != 3 {
		t.Errorf("la ligne rend %v, attendu 3 : le nombre ne traverse pas la route", compte)
	}
}

// TestLaVoieDuCompteEstBrancheeAuBattement : un symbole écrit et jamais appelé est
// du code mort, et le nombre ne quitterait jamais la machine (la règle du 22/11).
func TestLaVoieDuCompteEstBrancheeAuBattement(t *testing.T) {
	brut, err := os.ReadFile("cluster_agent.go")
	if err != nil {
		t.Fatalf("lire cluster_agent.go : %v", err)
	}
	corps := corpsFonction(t, string(brut), `func battementDuNoeud(nodeID string) (NodeHeartbeat, *ClusterErreur) {`)
	if !strings.Contains(corps, "listeDesJobsDuMagasin()") {
		t.Error("battementDuNoeud n'appelle plus la voie qui compte le magasin : le nombre ne naîtrait jamais")
	}
	if !strings.Contains(corps, "CompteJobs:") {
		t.Error("le battement ne remplit plus le champ du contrat")
	}
}

// TestLaVuePeintLeCompteDuBattement : l'écran. La ligne matérielle du nœud doit lire
// LE COMPTE DU BATTEMENT, pas celui des baux, sous le mot « tâches » de la clé
// cluster.row_hardware. Le 10/12, la route rendait tout et l'écran ne montrait qu'un
// compte : aucun filet ne nommait l'appel, aucun ne voyait la différence.
func TestLaVuePeintLeCompteDuBattement(t *testing.T) {
	testHome(t)
	vue := sourceJs(t, "13c-cluster.js")

	ligne := regexpDeLaLigne(t, vue, "ligneMaterielNoeud")
	if !strings.Contains(ligne, "mat.taches_du_battement") {
		t.Errorf("la ligne matérielle du nœud ne lit plus %q : le mot « tâches » de la ligne peint autre chose", cleTachesDuBattement)
	}
	if strings.Contains(ligne, "mat.taches.total") {
		t.Error("la ligne matérielle du nœud lit encore le compte des BAUX sous le mot « tâches » : le nombre de la mission 07 ne sortirait pas à l'écran")
	}
}

// TestLeCompteDuBattementGardeSaCleDansLaVue : la clé est écrite à l'endroit qui la
// produit. Sans ce filet, la retirer de carteDuNoeud aurait laissé la voie du
// battement et le JS verts — le maillon du milieu serait devenu libre.
func TestLeCompteDuBattementGardeSaCleDansLaVue(t *testing.T) {
	brut, err := os.ReadFile("cluster_vue_materielle.go")
	if err != nil {
		t.Fatalf("lire cluster_vue_materielle.go : %v", err)
	}
	corps := corpsFonction(t, string(brut), "func carteDuNoeud(nodeID string, hb NodeHeartbeat) map[string]any {")
	if !strings.Contains(corps, "tachesPorteesParLeBattement(hb)") {
		t.Error("carteDuNoeud n'appelle plus la voie du compte : le nombre du battement ne sortirait plus de la vue")
	}
	if !strings.Contains(corps, "mat[cleTachesDuBattement]") {
		t.Errorf("la vue ne range plus le compte sous %q", cleTachesDuBattement)
	}
}
