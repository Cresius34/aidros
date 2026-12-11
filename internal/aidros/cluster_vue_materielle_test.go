package aidros

import (
	"encoding/json"
	"regexp"
	"testing"
)

// cluster_vue_materielle.go rend la VUE MATÉRIELLE du cahier (lignes 719-728) :
// machines · GPU · VRAM utilisée · VRAM disponible · tâches · réservations ·
// moteurs actifs. Les sept champs du cahier ont DEUX listes dans ce dépôt :
// cluster_vue_test.go nomme « champsDuCahier » les sept champs de la MISSION 05
// (la machine : nom_affiche, hote, système…) ; la liste ci-dessous est celle de
// la MISSION 07 (le matériel). Les deux portent le même mot du cahier.
//
// La carte est jugée EN EXÉCUTION (carteDuRegistre, route HTTP jouée), pas par
// grep : une clé omise par le JSON, ou filtrée par clusterSansSecrets, serait
// invisible au grep et vide à l'écran.
var champsMaterielsDuCahier = []string{
	"registre", "cartes_total", "vram_utilisee_mib", "vram_libre_mib",
	"taches_du_magasin", "baux_total", "moteurs",
}

// carteAvecNoeudBattu : un nœud inscrit ET battu, un bail posé par le geste
// d'allocation, un job au magasin. L'état d'un poste de calcul réel.
func carteAvecNoeudBattu(t *testing.T, id string, vramLibres []*int) (map[string]any, string) {
	t.Helper()
	noeudVivantEtBattu(t, id, vramLibres, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	if _, e := placeLeJob(jobID); e != nil {
		t.Fatalf("placer le job chez %s : %s — %s", id, e.Code, e.Message)
	}
	return carteDuRegistre(t), jobID
}

// ligneDe : la ligne d'un nœud dans une carte lue comme du JSON, comme la vue la
// reçoit. Le passage par JSON n'est pas un luxe : c'est lui qui fixe les types
// ([]any et non []string), donc c'est lui que la vue voit.
func ligneDe(t *testing.T, carte map[string]any, nodeID string) map[string]any {
	t.Helper()
	brut, e := json.Marshal(carte["registre"])
	if e != nil {
		t.Fatalf("relire le registre de la carte : %v", e)
	}
	var lignes []map[string]any
	if e := json.Unmarshal(brut, &lignes); e != nil {
		t.Fatalf("le registre de la carte ne se lit pas comme une liste : %v", e)
	}
	for _, l := range lignes {
		if id, _ := l["node_id"].(string); id == nodeID {
			return l
		}
	}
	t.Fatalf("le nœud %s n'est pas sur la carte", nodeID)
	return nil
}

// materielDe : l'objet matériel d'une ligne, sous la forme que la vue le reçoit.
func materielDe(t *testing.T, carte map[string]any, nodeID string) map[string]any {
	t.Helper()
	ligne := ligneDe(t, carte, nodeID)
	mat, presente := ligne[cleMateriel]
	if !presente {
		t.Fatalf("la ligne de %s ne rend pas d'objet %q : la vue n'aurait rien à afficher", nodeID, cleMateriel)
	}
	objet, ok := mat.(map[string]any)
	if !ok {
		t.Fatalf("%s rend %T, attendu un objet", cleMateriel, mat)
	}
	return objet
}

func carteMere(carte map[string]any) map[string]any {
	mat, presente := carte[cleMateriel]
	if !presente {
		return nil
	}
	objet, _ := mat.(map[string]any)
	return objet
}

// TestLaRouteRendLesSeptChampsMaterielsDuCahier : les sept champs de la mission
// 07 sortent vraiment de la route, jouée avec un poste qui a du matériel, un
// bail et une tâche. « VRAM disponible » et « VRAM utilisée » sont séparés
// parce que le cahier les nomme séparément.
func TestLaRouteRendLesSeptChampsMaterielsDuCahier(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	carte, _ := carteAvecNoeudBattu(t, "poste-de-calcul", []*int{intPtr(6000)})

	mere := carteMere(carte)
	if mere == nil {
		t.Fatalf("la carte ne rend pas d'objet %q de cluster", cleMateriel)
	}
	var absents []string
	for _, champ := range champsMaterielsDuCahier {
		if champ == "registre" {
			if _, presente := carte["registre"]; !presente {
				absents = append(absents, champ)
			}
			continue
		}
		v, presente := mere[champ]
		if !presente || v == nil {
			absents = append(absents, champ)
		}
	}
	if len(absents) > 0 {
		t.Errorf("%d champs matériels du cahier ne sortent pas de la route : %v", len(absents), absents)
	}

	if n, _ := mere["cartes_total"].(float64); int(n) != 1 {
		t.Errorf("la carte annonce %v cartes GPU, attendu 1", mere["cartes_total"])
	}
	if n, _ := mere["baux_total"].(float64); int(n) != 1 {
		t.Errorf("la carte annonce %v réservations, attendu 1", mere["baux_total"])
	}
	if n, _ := mere["vram_utilisee_mib"].(float64); int(n) != 12288 {
		t.Errorf("la carte annonce %v Mio utilisés, attendu 12288 (lus du battement)", mere["vram_utilisee_mib"])
	}
	if n, _ := mere["vram_libre_mib"].(float64); int(n) != 6000 {
		t.Errorf("la carte annonce %v Mio libres, attendu 6000", mere["vram_libre_mib"])
	}
	taches, _ := mere[cleTachesDuMagasin].(map[string]any)
	if taches == nil {
		t.Fatalf("pas d'objet tâches du magasin : %v", mere[cleTachesDuMagasin])
	}
	if n, _ := taches["total"].(float64); int(n) != 1 {
		t.Errorf("le magasin annonce %v tâches, attendu 1", taches["total"])
	}
	if m, _ := mere[cleMoteurs].([]any); len(m) != 1 {
		t.Errorf("la carte rassemble %v moteurs actifs, attendu 1", len(m))
	}
}

// TestLeNoeudJamaisBattuADuMaterielVide : la vue lit n.materiel sur TOUTES les
// lignes. Un nœud sans mesure doit donc rendre l'objet, vide — sinon le JS
// tomberait sur undefined et la ligne matérielle disparaîtrait sans un bruit.
// Et le vide ne doit RIEN inventer : pas de zéro volé à une mesure absente.
func TestLeNoeudJamaisBattuADuMaterielVide(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	if _, e := enregistreNoeudDuRegistre(noeudDeTest("jamais-battu", roleAgent)); e != nil {
		t.Fatal(e.Code)
	}

	carte := carteDuRegistre(t)
	mat := materielDe(t, carte, "jamais-battu")

	if liste, ok := mat[cleCartes].([]any); !ok || len(liste) != 0 {
		t.Errorf("un nœud muet rend %v cartes, attendu une liste vide", mat[cleCartes])
	}
	if _, presente := mat[cleVram]; presente {
		t.Errorf("un nœud muet rend une VRAM (%v) : l'absence doit rester absence", mat[cleVram])
	}
	if _, presente := mat[cleBaux]; !presente {
		t.Error("un nœud muet ne rend pas la liste de ses baux : la vue ne peut pas distinguer « zéro » de « je ne sais pas »")
	}
	if taches, ok := mat[cleTaches].(map[string]any); !ok || taches["total"] != float64(0) {
		t.Errorf("un nœud muet rend %v pour ses tâches, attendu total 0", mat[cleTaches])
	}

	mere := carteMere(carte)
	if mere == nil {
		t.Fatal("la carte d'un cluster sans mesure ne rend pas son agrégat matériel")
	}
	if n, _ := mere["cartes_total"].(float64); int(n) != 0 {
		t.Errorf("l'agrégat annonce %v cartes pour un cluster jamais battu, attendu 0", mere["cartes_total"])
	}
	if _, presente := mere["vram_libre_mib"]; presente {
		t.Errorf("l'agrégat annonce une VRAM libre (%v) sans aucune carte mesurée", mere["vram_libre_mib"])
	}
	if n, _ := mere[cleNoeudsMesures].(float64); int(n) != 0 {
		t.Errorf("l'agrégat dit %v nœuds mesurés, attendu 0", mere[cleNoeudsMesures])
	}
}

// TestLeBailDUnNoeudPorteLeJobEtSonEcheance : « réservations » ne veut pas dire
// un nombre. La vue doit pouvoir dire quel job tient le bail, et s'il court
// encore après son échéance — la phrase du cahier (:709) se lit là.
func TestLeBailDUnNoeudPorteLeJobEtSonEcheance(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	carte, jobID := carteAvecNoeudBattu(t, "porteur", []*int{intPtr(8000)})

	mat := materielDe(t, carte, "porteur")
	baux, ok := mat[cleBaux].([]any)
	if !ok || len(baux) != 1 {
		t.Fatalf("le nœud rendu %v, attendu un bail", mat[cleBaux])
	}
	bail, _ := baux[0].(map[string]any)
	if bail["job_id"] != jobID {
		t.Errorf("le bail porte le job %v, attendu %s", bail["job_id"], jobID)
	}
	if bail["etat_job"] != jobReserve {
		t.Errorf("le bail rend le job %v, attendu %s", bail["etat_job"], jobReserve)
	}
	if expire, _ := bail["bail_expire"].(bool); expire {
		t.Error("un bail tout juste accordé se dit expiré")
	}
	if v, _ := bail["vram_reservee_mib"].(float64); int(v) == 0 {
		t.Error("le bail ne rend pas la VRAM qu'il retient : la vue ne peut pas dire ce qui est engagé")
	}
	if gpu, _ := bail["gpu_id"].(string); gpu == "" {
		t.Error("le bail ne dit pas sur quelle carte il porte")
	}
}

// TestLeBailExpireSeDitExpire : le balayage ne détruit pas un moteur qui court
// (cahier :709), donc la vue DOIT le dire — sinon l'humain ne verrait jamais le
// bail qui a débordé. Le contrat refuse d'écrire une échéance passée : elle se
// laisse advenir (horlogeAvancee).
func TestLeBailExpireSeDitExpire(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "debordant", []*int{intPtr(6000)}, nil)
	jobID := jobEnFileAuMagasin(t, 4096, 600)
	rid := reservationPosee(t, jobID, "debordant", "carte-0", jobEnCours, 300)
	horlogeAvancee(t, rid, -60)

	carte := carteDuRegistre(t)
	mat := materielDe(t, carte, "debordant")
	baux, _ := mat[cleBaux].([]any)
	if len(baux) != 1 {
		t.Fatalf("%v baux rendus, attendu 1", len(baux))
	}
	bail, _ := baux[0].(map[string]any)
	if expire, _ := bail["bail_expire"].(bool); !expire {
		t.Error("un bail dont l'échéance est passée ne se dit pas expiré : la vue ne montre pas le déborder")
	}
	if bail["etat_job"] != jobEnCours {
		t.Errorf("le job d'un bail expiré se rend %v, attendu %s : la vue ne doit pas avoir tué ce qui court", bail["etat_job"], jobEnCours)
	}
}

// TestLesCartesSeDetaillentEtLeurVRAMSomme : « GPU » et « VRAM » se lisent carte
// par carte (le cahier interdit de supposer toutes les cartes identiques), et
// l'agrégat les somme. Un seul total ne dirait pas laquelle est saturée.
func TestLesCartesSeDetaillentEtLeurVRAMSomme(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "deux-fois", []*int{intPtr(5000), intPtr(3000)}, nil)

	carte := carteDuRegistre(t)
	mat := materielDe(t, carte, "deux-fois")
	cartes, ok := mat[cleCartes].([]any)
	if !ok || len(cartes) != 2 {
		t.Fatalf("%v cartes rendues, attendu 2", mat[cleCartes])
	}
	unDesCartes, _ := cartes[0].(map[string]any)
	if unDesCartes["vram_totale_mib"] == nil || unDesCartes["vram_utilisee_mib"] == nil {
		t.Errorf("une carte ne rend pas sa VRAM totale et utilisée : %v", unDesCartes)
	}
	if unDesCartes["gpu_id"] == nil {
		t.Error("une carte ne rend pas son identifiant : la vue ne peut pas la nommer")
	}

	vram, _ := mat[cleVram].(map[string]any)
	if vram == nil {
		t.Fatalf("pas d'objet VRAM pour le nœud : %v", mat[cleVram])
	}
	if n, _ := vram["vram_totale_mib"].(float64); int(n) != 32768 {
		t.Errorf("la somme des VRAM totales rend %v, attendu 32768 (deux cartes de 16384)", vram["vram_totale_mib"])
	}
	if n, _ := vram["vram_libre_mib"].(float64); int(n) != 8000 {
		t.Errorf("la somme des VRAM libres rend %v, attendu 8000 (5000 + 3000)", vram["vram_libre_mib"])
	}

	mere := carteMere(carte)
	if n, _ := mere["cartes_total"].(float64); int(n) != 2 {
		t.Errorf("l'agrégat annonce %v cartes, attendu 2", mere["cartes_total"])
	}
	if n, _ := mere["vram_libre_mib"].(float64); int(n) != 8000 {
		t.Errorf("l'agrégat annonce %v Mio libres, attendu 8000", mere["vram_libre_mib"])
	}
}

// TestLesTachesSeComptentParEtatReel : le magasin nomme ses états en français
// (« réservé », « en-file »…). Les compter par un état inventé rendrait un
// tableau faux et vert.
func TestLesTachesSeComptentParEtatReel(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "file-1", []*int{intPtr(9000)}, nil)
	noeudVivantEtBattu(t, "file-2", []*int{intPtr(9000)}, nil)
	reserve := jobEnFileAuMagasin(t, 2048, 600)
	if _, e := placeLeJob(reserve); e != nil {
		t.Fatalf("placer : %s", e.Code)
	}
	enFile := jobEnFileAuMagasin(t, 2048, 600)
	if j, vu := jobDuMagasin(enFile); !vu || j.Etat != jobEnFile {
		t.Fatalf("le job en file n'est pas dans l'état attendu : %v", j.Etat)
	}

	carte := carteDuRegistre(t)
	mere := carteMere(carte)
	taches, _ := mere[cleTachesDuMagasin].(map[string]any)
	if taches == nil {
		t.Fatalf("pas d'objet tâches : %v", mere[cleTachesDuMagasin])
	}
	if n, _ := taches["total"].(float64); int(n) != 2 {
		t.Errorf("le magasin rend %v tâches, attendu 2", taches["total"])
	}
	parEtat, _ := taches[cleParEtat].(map[string]any)
	if n, _ := parEtat[jobReserve].(float64); int(n) != 1 {
		t.Errorf("%v tâches à l'état %q, attendu 1 — le compte se fait-il sur les vrais mots du contrat ?", parEtat[jobReserve], jobReserve)
	}
	if n, _ := parEtat[jobEnFile].(float64); int(n) != 1 {
		t.Errorf("%v tâches à l'état %q, attendu 1", parEtat[jobEnFile], jobEnFile)
	}

	mat := materielDe(t, carte, "file-1")
	tachesDuNoeud, _ := mat[cleTaches].(map[string]any)
	if tachesDuNoeud == nil {
		t.Fatalf("le nœud ne rend pas ses tâches : %v", mat[cleTaches])
	}
	if n, _ := tachesDuNoeud["total"].(float64); int(n) != 1 {
		t.Errorf("le nœud annonce %v tâches, attendu 1 (son bail)", tachesDuNoeud["total"])
	}

	// Le job resté en file n'est la tâche d'AUCUN nœud : personne ne le tient.
	// Compter le magasin entier par nœud gonflerait la vue.
	matDuVoisin := materielDe(t, carte, "file-2")
	tachesDuVoisin, _ := matDuVoisin[cleTaches].(map[string]any)
	if tachesDuVoisin == nil {
		t.Fatalf("le second nœud ne rend pas ses tâches")
	}
	if n, _ := tachesDuVoisin["total"].(float64); int(n) != 0 {
		t.Errorf("le nœud sans bail annonce %v tâches, attendu 0 : un job en file ne se rattache à personne", tachesDuVoisin["total"])
	}
}

// TestLesMoteursActifsSeRassemblentSansDouble : deux postes portant le MÊME
// moteur ne font pas deux moteurs. Le battement de test déclare le même partout,
// c'est l'appareil qui compte.
func TestLesMoteursActifsSeRassemblentSansDoublon(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	noeudVivantEtBattu(t, "miroir-a", []*int{intPtr(4000)}, nil)
	noeudVivantEtBattu(t, "miroir-b", []*int{intPtr(4000)}, nil)

	carte := carteDuRegistre(t)
	mere := carteMere(carte)
	moteurs, _ := mere[cleMoteurs].([]any)
	if len(moteurs) != 1 {
		t.Errorf("le cluster rassemble %v moteurs pour deux postes au même moteur : %v", len(moteurs), moteurs)
	}
	if n, _ := mere["moteurs_total"].(float64); int(n) != len(moteurs) {
		t.Errorf("moteurs_total rend %v, la liste en porte %d", mere["moteurs_total"], len(moteurs))
	}
	if nom, _ := moteurs[0].(string); nom == "" {
		t.Error("le moteur rassemblé n'a pas de nom")
	}
	if n, _ := mere[cleNoeudsMesures].(float64); int(n) != 2 {
		t.Errorf("l'agrégat dit %v nœuds mesurés, attendu 2", mere[cleNoeudsMesures])
	}
}

// TestLaVueLitLeMaterielQueLaRouteRend : la couture JS/Go. Trois lectures, une
// par objet de l'écran, parce que le JS passe la carte par des noms différents
// selon l'endroit : « d » pour la carte entière, « n » pour une ligne, « m » pour
// l'agrégat reçu en paramètre, « mat » pour le matériel d'un nœud. Un regex collé
// à « d. » ne verrait jamais l'agrégat, et rougirait pour une raison fausse.
func TestLaVueLitLeMaterielQueLaRouteRend(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	carte, _ := carteAvecNoeudBattu(t, "coude", []*int{intPtr(7000)})
	vue := sourceJs(t, "13c-cluster.js")

	for _, m := range regexp.MustCompile(`\b[nd]\.(materiel)\b`).FindAllStringSubmatch(vue, -1) {
		if m[1] != cleMateriel {
			t.Fatalf("la vue lit %q, attendu %q", m[1], cleMateriel)
		}
	}
	if !regexp.MustCompile(`\b[nd]\.materiel\b`).MatchString(vue) {
		t.Errorf("la vue ne lit plus l'objet %q : ni la tête de liste ni la ligne du nœud ne s'afficheraient", cleMateriel)
	}

	ligne := ligneDe(t, carte, "coude")
	if _, presente := ligne[cleMateriel]; !presente {
		t.Fatalf("la carte ne rend pas %q pour un nœud battu", cleMateriel)
	}
	mere := carteMere(carte)
	if mere == nil {
		t.Fatalf("la carte ne rend pas son agrégat %q", cleMateriel)
	}

	// L'agrégat, lu par la vue sous le nom « m » : chaque clé que le JS nomme
	// doit sortir de la carte sous ce nom exact.
	clesDeLAgregat := regexp.MustCompile(`\bm\.(cartes_total|baux_total|moteurs_total|vram_libre_mib|vram_utilisee_mib|taches_du_magasin|cpu_nommes|cpu_coeurs_logiques|cpu_modeles_total)\b`)
	vues := map[string]bool{}
	for _, m := range clesDeLAgregat.FindAllStringSubmatch(vue, -1) {
		vues[m[1]] = true
	}
	if len(vues) < 7 {
		t.Errorf("la vue ne lit plus que %d clés de l'agrégat sur 9 : %v", len(vues), vues)
	}
	for cle := range vues {
		if _, presente := mere[cle]; !presente {
			t.Errorf("la vue lit m.%s, que l'agrégat ne rend pas", cle)
		}
	}

	// Le matériel du nœud, lu sous le nom « mat ».
	clesDuMaterielDuNoeud := regexp.MustCompile(`\bmat\.(cartes|vram|baux|taches|moteurs|cpu)\b`)
	mat := materielDe(t, carte, "coude")
	comptees := 0
	for _, m := range clesDuMaterielDuNoeud.FindAllStringSubmatch(vue, -1) {
		comptees++
		if _, presente := mat[m[1]]; !presente {
			t.Errorf("la vue lit mat.%s, que le matériel du nœud ne rend pas", m[1])
		}
	}
	if comptees < 6 {
		t.Errorf("la vue ne lit plus que %d des six volets du matériel d'un nœud", comptees)
	}
}
