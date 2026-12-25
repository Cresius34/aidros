package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Filets de l'unite « moteurs actifs » de la MISSION 07 du cahier, jouee sur la
// rubrique INTERFACE (l.721-728) : « Créer une vue matérielle du cluster avec :
// machines ; GPU ; VRAM utilisée ; VRAM disponible ; tâches ; réservations ;
// moteurs actifs. »
//
// Le contrat portait le champ depuis le depot du cluster (contracts.go:263), la
// vue le lisait (cluster_vue_materielle.go:226), le registre le rendait
// (cluster_registre.go:242), l'interface l'affichait (cluster.mat_summary, sept
// langues) et un filet le jouait deja (cluster_vue_materielle_test.go:348) — sur
// une valeur ECRITE par le battement de test. AUCUNE voie de production ne le
// remplissait : mesure 13/12 ~14h, /api/cluster/registry rendait
// « moteurs_actifs » ABSENT de la ligne et « moteurs_total: 0 » dans l'agregat,
// pendant que /api/status rendait « health: true » et /api/embeddings
// « running: true ». Le trou du 10/12 (pilote, architecture), du 11/12 (modeles)
// et du 13/12 au matin (stockage), joue une quatrieme fois : contrat conforme,
// donnee jamais nee.
//
// Ces filets jugent la CHAINE : ce qui repond, ce qui le nomme, le battement qui
// le porte, le magasin qui le garde, la ligne du registre qui le rend, l'agregat
// qui le compte. Juger un seul maillon laisse les autres libres.
//
// ⚠ L'ORDRE des reglages n'est pas un detail : WriteConfig remplace TOUTE la
// config, donc il efface le PORT pose avant lui. Un PORT efface fait retomber
// parallelLocalEnginePort sur 18080 — le port du moteur REEL de ce poste, qui
// repond. Un filet pose a l'envers ne jugerait pas son hypothese : il lirait la
// machine qui le fait tourner.

// moteurDeSante : un faux moteur qui repond a /health, et le PORT de son ecoute
// (le reglage sur la config reste au test, apres son WriteConfig).
func moteurDeSante(t *testing.T, corps string, code int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cheminSanteDuMoteur {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(corps))
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Port()
}

// moteurLlamaPose : le llama.cpp du millésime epingle, pose sous le home du test.
// engineInstalled() ne lit QUE engineDir(enginePin()) et exige tag == enginePin()
// (et l'exe nomme par engine.json) : poser sous un millésime invente, c'eut ete un
// moteur que la voie ne PEUT pas voir — un filet rouge sur du code juste, la leçon
// du 11/12 se rejouait ici.
func moteurLlamaPose(t *testing.T) string {
	t.Helper()
	millésime := enginePin()
	dossier := engineDir(millésime)
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dossier, "llama-server.exe"), []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dossier, engineMarker),
		[]byte(`{"tag":"`+millésime+`","variant":"vulkan","bin":"llama-server.exe"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return millésime
}

// muetDeSante : le port regle sur une ecoute ou personne n'est.
func muetDeSante(t *testing.T) {
	t.Helper()
	if err := SetConfigKey("PORT", "1"); err != nil {
		t.Fatal(err)
	}
}

// presetStrataDeTest : un moteur MoE pose sous le home du test, dans le dossier
// que mon installeur ecrit lui-meme (strata-<millésime>-<backend>), avec son
// BUILD.json. strataMillésimeDuMoteur lit la config du moteur, puis l'exe qu'elle
// nomme, puis le BUILD.json pose a cote de cet exe : les trois doivent exister,
// sinon l'avis sort et le nom ne se forme pas.
func presetStrataDeTest(t *testing.T, millésime, backend string) {
	t.Helper()
	dossier := filepath.Join(AidrosHome(), "moe", "strata-"+millésime+"-"+backend)
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dossier, "strata.exe")
	if err := os.WriteFile(exe, []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	meta := filepath.Join(dossier, "BUILD.json")
	if err := os.WriteFile(meta, []byte(`{"version":"`+millésime+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dossier, "strata-modele.json")
	if err := os.WriteFile(config, []byte(`{"exe":"`+strings.ReplaceAll(exe, `\`, `\\`)+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteConfig(map[string]string{
		"ENGINE":      "moe",
		"MOE_RUNTIME": "strata-windows",
		"MOE_BACKEND": backend,
		"MOE_CONFIG":  config,
	}); err != nil {
		t.Fatal(err)
	}
}

// encodeurDeTest : l'encodeur de la memoire rendu vivant, sans processus. La
// voie llama_cpp lit embeddingServer.p ; celle du tchat long lit
// aidrosEmbedEngine. Les deux sont distinctes, chacune avec son nettoyage.
func encodeurDeTest(t *testing.T, port int) {
	t.Helper()
	if err := putJSON(bkState, "memory_embeddings", embeddingConfig{
		Enabled: true, Port: port, Threads: 8, Provider: "llama_cpp",
	}); err != nil {
		t.Fatal(err)
	}
	fait := make(chan struct{})
	embeddingServer.Lock()
	embeddingServer.p = &embeddingProcess{done: fait}
	embeddingServer.Unlock()
	t.Cleanup(func() {
		embeddingServer.Lock()
		embeddingServer.p = nil
		embeddingServer.Unlock()
		select {
		case <-fait:
		default:
			close(fait)
		}
	})
}

// TestLeMoteurEnServiceSeNommeLuiMeme : le moteur qui repond a /health entre dans
// la liste, nomme par ce que SON dossier pose dit de lui (millésime + backend),
// pas par une etiquette inventee.
func TestLeMoteurEnServiceSeNommeLuiMeme(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	port := moteurDeSante(t, `{"service":"strata","model":"swift-1.5","loaded":true}`, 200)
	presetStrataDeTest(t, "0.1.72", "hip")
	if err := SetConfigKey("PORT", port); err != nil {
		t.Fatal(err)
	}

	moteurs := moteursActifsDuNoeud()
	if len(moteurs) != 1 {
		t.Fatalf("la voie rend %v moteurs, attendu 1 : %v", len(moteurs), moteurs)
	}
	if moteurs[0] != "strata-0.1.72-hip" {
		t.Errorf("le moteur actif est nomme %q, attendu %q", moteurs[0], "strata-0.1.72-hip")
	}
}

// TestUnMoteurQuiNeRepondPasNeDoitAucunNom : le port n'ecoute pas. Ni nom, ni
// zero, ni le millésime epingle avance comme une presence.
func TestUnMoteurQuiNeRepondPasNeDoitAucunNom(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	presetStrataDeTest(t, "0.1.72", "hip")
	muetDeSante(t)

	if moteurs := moteursActifsDuNoeud(); len(moteurs) != 0 {
		t.Errorf("le moteur muet rend %v, attendu aucune entrée", moteurs)
	}
	if nom := moteurLocalActif(); nom != "" {
		t.Errorf("la voie locale nomme %q sans aucune reponse", nom)
	}
}

// TestUnPresetExterneNePretePasUnMoteurLocal : sous un preset API distante, un
// moteur qui repondrait sur le port regle n'est PAS le moteur de ce noeud :
// l'application ne l'a pas lance. Le nommer attribuerait au millésime epingle un
// processus qui n'est pas le sien.
//
// ⚠ Le moteur llama est POSE sous le home du test : sans lui, engineInstalled()
// rend nil et la voie rend vide par une autre raison. Le filet serait vert apres
// le retrait de la garde, donc il ne la jugeait pas (lecon du 10/12 : une garde
// sans morsure).
func TestUnPresetExterneNePretePasUnMoteurLocal(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	moteurLlamaPose(t)
	port := moteurDeSante(t, `{"service":"strata","loaded":true}`, 200)
	if err := WriteConfig(map[string]string{
		"EXTERNAL":       "1",
		"EXTERNAL_URL":   "https://exemple-injoignable.aidros.test/v1",
		"EXTERNAL_MODEL": "modele-lointain",
	}); err != nil {
		t.Fatal(err)
	}
	if err := SetConfigKey("PORT", port); err != nil {
		t.Fatal(err)
	}

	if moteurs := moteursActifsDuNoeud(); len(moteurs) != 0 {
		t.Errorf("un preset externe rend %v : un moteur distant ne s'inscrit pas comme moteur de ce noeud", moteurs)
	}
}

// TestLeMillésimeEpingleNeVautPasPresence : le port regle REPOND, mais aucun
// moteur n'est pose sous le home du test (aucun engine.json). Le millésime
// epingle est une constante du binaire, pas une mesure du disque : le nommer sur
// une reponse sans moteur pose, ce serait preter a cette machine un llama.cpp
// qu'elle n'a pas installe.
//
// ⚠ L'etat est CHOISI pour que la casse « nommer depuis enginePin() » soit
// atteignable : un port muet rendrait vide par une autre raison, et le filet
// survit au retrait de la garde (lecon du 10/12).
func TestLeMillésimeEpingleNeVautPasPresence(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	port := moteurDeSante(t, `{"service":"llamaapi","model":"m","loaded":true}`, 200)
	if err := WriteConfig(map[string]string{"MODEL": "m.gguf"}); err != nil {
		t.Fatal(err)
	}
	if err := SetConfigKey("PORT", port); err != nil {
		t.Fatal(err)
	}
	if e := engineInstalled(); e != nil {
		t.Fatalf("un moteur est pose sous le home du test : %s", e.binPath())
	}
	if moteurs := moteursActifsDuNoeud(); len(moteurs) != 0 {
		t.Errorf("un port qui repond sans moteur pose rend %v : le millésime épinglé a parlé pour le disque", moteurs)
	}
}

// TestLeNomDuMoteurLocalVientDeEngineJson : le preset est un preset llama.cpp, le
// moteur repond. Le nom se lit dans engine.json (tag + variante), la ou mon
// installeur l'ecrit en DERNIER apres sa propre sonde.
func TestLeNomDuMoteurLocalVientDeEngineJson(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	millésime := moteurLlamaPose(t)
	port := moteurDeSante(t, `{"service":"llamaapi","model":"m","loaded":true}`, 200)
	if err := WriteConfig(map[string]string{"MODEL": "m.gguf"}); err != nil {
		t.Fatal(err)
	}
	if err := SetConfigKey("PORT", port); err != nil {
		t.Fatal(err)
	}

	moteurs := moteursActifsDuNoeud()
	if len(moteurs) != 1 {
		t.Fatalf("la voie rend %v moteurs, attendu 1 : %v", len(moteurs), moteurs)
	}
	if attendu := "llama-" + millésime + "-vulkan"; moteurs[0] != attendu {
		t.Errorf("le moteur llama est nomme %q, attendu %q", moteurs[0], attendu)
	}
}

// TestLeMoteurPoseEtMuetNeDoitAucunNom : le llama.cpp EST installe (engine.json
// pose sous le millésime epingle), mais SON PORT ne repond pas — il n'est pas
// lance, ou il charge encore. « Installe » n'est pas « actif » : la rubrique du
// cahier porte le present, pas le disponible, et un poste qui affiche un moteur
// qui n tourne pas ferait placer un job chez lui.
func TestLeMoteurPoseEtMuetNeDoitAucunNom(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	moteurLlamaPose(t)
	if err := WriteConfig(map[string]string{"MODEL": "m.gguf"}); err != nil {
		t.Fatal(err)
	}
	muetDeSante(t)
	if e := engineInstalled(); e == nil {
		t.Fatal("le moteur posé sous le home du test ne se relit pas : l'état du filet est faux")
	}

	if moteurs := moteursActifsDuNoeud(); len(moteurs) != 0 {
		t.Errorf("un moteur installé qui ne répond pas rend %v : « actif » aurait voulu dire « présent »", moteurs)
	}
}

// TestLeMillésimeDuMoteurVientDeSonBuildJson : le moteur pose sous le home du
// test declare 0.1.31, tres loin du millésime epingle par ce binaire. Le nom
// rendu porte ce que LE MOTEUR dit de lui, pas la constante que j'ai epinglee :
// un exe peut servir plusieurs millésimes depuis l'ordre du 21/11 (« changer de
// moteur coutait un rebuild »), donc la liste des moteurs actifs du cluster doit
// suivre le disque, sinon elle nommerait un moteur qui n'est pas la.
func TestLeMillésimeDuMoteurVientDeSonBuildJson(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	port := moteurDeSante(t, `{"service":"strata","loaded":true}`, 200)
	presetStrataDeTest(t, "0.1.31", "hip")
	if err := SetConfigKey("PORT", port); err != nil {
		t.Fatal(err)
	}
	if moteurRepliMuet() == "0.1.31" {
		t.Fatal("le millésime du test égale le repli muet du manifeste : la contre-épreuve ne mordrait plus")
	}

	moteurs := moteursActifsDuNoeud()
	if len(moteurs) != 1 {
		t.Fatalf("la voie rend %v moteurs, attendu 1 : %v", len(moteurs), moteurs)
	}
	if moteurs[0] != "strata-0.1.31-hip" {
		t.Errorf("le moteur est nomme %q, attendu %q : le millésime épinglé a parlé pour le moteur posé",
			moteurs[0], "strata-0.1.31-hip")
	}
}

// TestLeServiceSystemeSeSondeLuiMeme : un preset « Service système » lance un
// processus local, mais sur son propre port. C'est l'API de SA commande qu'il
// faut interroger, jamais le port de l'instance.
func TestLeServiceSystemeSeSondeLuiMeme(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	port := moteurDeSante(t, `{"service":"serveur-maison"}`, 200)
	if err := WriteConfig(map[string]string{
		"EXTERNAL":    "1",
		"SERVICE_CMD": "moteur-maison.exe --port " + port,
	}); err != nil {
		t.Fatal(err)
	}

	moteurs := moteursActifsDuNoeud()
	if len(moteurs) != 1 {
		t.Fatalf("la voie rend %v moteurs, attendu 1 : %v", len(moteurs), moteurs)
	}
	if moteurs[0] != "moteur-serveur-maison" {
		t.Errorf("le service se nomme %q, attendu %q", moteurs[0], "moteur-serveur-maison")
	}
}

// TestLEncodeurDeLaMemoireVivantSeNommeAvecSonPort : la memoire semantique fait
// tourner un llama.cpp pour les vecteurs. Le cahier nomme « EmbeddingGemma et
// autres moteurs : mémoire sémantique » (l.33) parmi les moteurs : un encodeur
// qui tourne est un moteur actif, et son port le distingue.
func TestLEncodeurDeLaMemoireVivantSeNommeAvecSonPort(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	encodeurDeTest(t, 18081)
	if err := WriteConfig(map[string]string{"MEMORY_SYSTEM": "hybrid"}); err != nil {
		t.Fatal(err)
	}
	muetDeSante(t)

	moteurs := moteursActifsDuNoeud()
	if len(moteurs) != 1 {
		t.Fatalf("la voie rend %v moteurs, attendu 1 : %v", len(moteurs), moteurs)
	}
	if moteurs[0] != "encodeur-memoire-18081" {
		t.Errorf("l'encodeur est nomme %q, attendu %q", moteurs[0], "encodeur-memoire-18081")
	}

	embeddingServer.Lock()
	encodeur := embeddingServer.p
	embeddingServer.Unlock()
	close(encodeur.done)
	if moteurs := moteursActifsDuNoeud(); len(moteurs) != 0 {
		t.Errorf("encodeur arrete, la voie rend encore %v", moteurs)
	}
}

// TestLEncodeurEteintNeDoitAucunNom : « hybrid » eteint, ou regle a un port
// jamais ecoute. L'absence reste l'absence.
func TestLEncodeurEteintNeDoitAucunNom(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	encodeurDeTest(t, 18081)
	if err := WriteConfig(map[string]string{"MEMORY_SYSTEM": "classic"}); err != nil {
		t.Fatal(err)
	}
	muetDeSante(t)

	if moteurs := moteursActifsDuNoeud(); len(moteurs) != 0 {
		t.Errorf("memoire en mode classique, la voie rend %v : le reglage a parle pour le processus", moteurs)
	}
}

// TestDeuxSourcesDonnentDeuxNomsTries : la voie, jouee sur un etat machine ou
// DEUX moteurs tournent — le moteur de l'instance repond ET l'encodeur de la
// memoire tourne. Un nom par moteur, dans l'ordre, et chaque nom forme sa propre
// etiquette : les deux sources ne se marchent pas dessus.
func TestDeuxSourcesDonnentDeuxNomsTries(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	encodeurDeTest(t, 18082)
	port := moteurDeSante(t, `{"service":"strata","loaded":true}`, 200)
	presetStrataDeTest(t, "0.1.72", "hip")
	if err := SetConfigKey("MEMORY_SYSTEM", "hybrid"); err != nil {
		t.Fatal(err)
	}
	if err := SetConfigKey("PORT", port); err != nil {
		t.Fatal(err)
	}

	moteurs := moteursActifsDuNoeud()
	attendus := []string{"encodeur-memoire-18082", "strata-0.1.72-hip"}
	if len(moteurs) != len(attendus) {
		t.Fatalf("la voie rend %v moteurs, attendu %v", moteurs, attendus)
	}
	for i := range attendus {
		if moteurs[i] != attendus[i] {
			t.Errorf("entrée %d : %q, attendu %q — %v", i, moteurs[i], attendus[i], moteurs)
		}
	}
}

// TestLeBattementPorteSesMoteursActifs : le contrat est rempli par le battement
// et la donnee traverse le magasin. Sans ce maillon le nom ne quitte jamais la
// machine.
func TestLeBattementPorteSesMoteursActifs(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	port := moteurDeSante(t, `{"service":"strata","loaded":true}`, 200)
	presetStrataDeTest(t, "0.1.72", "hip")
	if err := SetConfigKey("PORT", port); err != nil {
		t.Fatal(err)
	}

	hb, e := battementDuNoeud("moteur-en-service")
	if e != nil {
		t.Fatal(e.Code)
	}
	if len(hb.MoteursActifs) != 1 {
		t.Fatalf("le battement rend %v moteurs, attendu 1 : la rubrique du cahier reste à câbler", hb.MoteursActifs)
	}

	if e := consigneBattementDuNoeud(hb); e != nil {
		t.Fatal(e.Code)
	}
	relu, vu := battementConserve("moteur-en-service")
	if !vu {
		t.Fatal("le battement ne se relit pas dans le magasin")
	}
	if len(relu.MoteursActifs) != 1 || relu.MoteursActifs[0] != hb.MoteursActifs[0] {
		t.Errorf("les moteurs actifs ne traversent pas le magasin : %v contre %v", relu.MoteursActifs, hb.MoteursActifs)
	}
}

// TestLaVueEtLaRouteRendentLeMoteurDuBattement : la vue materielle du cahier,
// jouee jusqu'a la carte du registre. Les sept champs ne se jugent pas sur un
// battement ecrit a la main : celui-ci vient de la voie.
func TestLaVueEtLaRouteRendentLeMoteurDuBattement(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	port := moteurDeSante(t, `{"service":"strata","loaded":true}`, 200)
	presetStrataDeTest(t, "0.1.72", "hip")
	if err := SetConfigKey("PORT", port); err != nil {
		t.Fatal(err)
	}

	hb, e := battementDuNoeud("poste-au-moteur")
	if e != nil {
		t.Fatal(e.Code)
	}
	if _, e := enregistreNoeudDuRegistre(noeudDeTest("poste-au-moteur", roleAgent)); e != nil {
		t.Fatal(e.Code)
	}
	if e := consigneBattementDuNoeud(hb); e != nil {
		t.Fatal(e.Code)
	}

	mat := carteDuNoeud("poste-au-moteur", hb)
	lus, ok := mat[cleMoteurs].([]string)
	if !ok {
		t.Fatalf("la vue ne rend pas %q sous une liste : %v", cleMoteurs, mat[cleMoteurs])
	}
	if len(lus) != 1 || lus[0] != "strata-0.1.72-hip" {
		t.Errorf("la vue rend %v, attendu le moteur du battement", lus)
	}

	carte := carteDuRegistre(t)
	ligne := ligneDe(t, carte, "poste-au-moteur")
	bruts, presente := ligne["moteurs_actifs"]
	if !presente {
		t.Error("la ligne du registre omet « moteurs_actifs » : l'écran n'aurait rien à afficher")
	} else if noms, ok := bruts.([]any); !ok || len(noms) != 1 {
		t.Errorf("la ligne du registre rend %v", bruts)
	}

	mere := carteMere(carte)
	if mere == nil {
		t.Fatal("la carte ne rend pas d'objet matériel de cluster")
	}
	if n, _ := mere["moteurs_total"].(float64); int(n) != 1 {
		t.Errorf("l'agrégat compte %v moteurs, attendu 1 : %v", mere["moteurs_total"], mere[cleMoteurs])
	}
	if noms, _ := mere[cleMoteurs].([]any); len(noms) != 1 || noms[0] != "strata-0.1.72-hip" {
		t.Errorf("l'agrégat rend %v", mere[cleMoteurs])
	}
}

// TestLeRegistreOmetLaListeVide : un noeud sans moteur actif ne rend pas une
// liste vide déguisée en mesure.
func TestLeRegistreOmetLaListeVide(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	muetDeSante(t)

	hb, e := battementDuNoeud("poste-sans-moteur")
	if e != nil {
		t.Fatal(e.Code)
	}
	if len(hb.MoteursActifs) != 0 {
		t.Fatalf("la voie nomme %v alors que rien ne répond", hb.MoteursActifs)
	}
	if _, e := enregistreNoeudDuRegistre(noeudDeTest("poste-sans-moteur", roleAgent)); e != nil {
		t.Fatal(e.Code)
	}
	if e := consigneBattementDuNoeud(hb); e != nil {
		t.Fatal(e.Code)
	}

	carte := carteDuRegistre(t)
	ligne := ligneDe(t, carte, "poste-sans-moteur")
	if brute, presente := ligne["moteurs_actifs"]; presente {
		t.Errorf("la ligne rend %v pour un poste sans moteur : l'absence doit rester l'absence", brute)
	}
	if mere := carteMere(carte); mere != nil {
		if n, _ := mere["moteurs_total"].(float64); int(n) != 0 {
			t.Errorf("l'agrégat compte %v moteurs pour un poste sans moteur", mere["moteurs_total"])
		}
	}
}

// TestLaVueRendUneListeVideEtNonUnNul : la vue rend une LISTE, même vide. Le JS
// de la carte lit la longueur de la liste : un null au lieu de [] casse
// l'affichage du poste, et c'est le genre de détail invisible tant qu'on juge la
// valeur Go et non ce qui part sur le réseau (la leçon du 31/10 : un test qui
// vérifie la table Go et non le JSON reçu ne teste rien).
func TestLaVueRendUneListeVideEtNonUnNul(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	if err := WriteConfig(map[string]string{"CTX": "4096"}); err != nil {
		t.Fatal(err)
	}
	muetDeSante(t)

	brut, err := json.Marshal(carteDuNoeud("poste-sans-moteur", NodeHeartbeat{NodeID: "poste-sans-moteur"}))
	if err != nil {
		t.Fatal(err)
	}
	var rendu map[string]json.RawMessage
	if err := json.Unmarshal(brut, &rendu); err != nil {
		t.Fatal(err)
	}
	moteurs, presente := rendu[cleMoteurs]
	if !presente {
		t.Fatalf("la vue omet %q dans son JSON : %s", cleMoteurs, brut)
	}
	if string(moteurs) != "[]" {
		t.Errorf("la vue rend %q pour un poste sans moteur, attendu [] : le JS lirait la longueur de null", moteurs)
	}
}

// TestLaVoieDesMoteursActifsEstBrancheeAuBattement : un symbole ecrit et jamais
// appele est du code mort, et la rubrique ne sortirait jamais de la route.
func TestLaVoieDesMoteursActifsEstBrancheeAuBattement(t *testing.T) {
	brut, err := os.ReadFile("cluster_agent.go")
	if err != nil {
		t.Fatalf("lire cluster_agent.go : %v", err)
	}
	corps := corpsFonction(t, string(brut), `func battementDuNoeud(nodeID string) (NodeHeartbeat, *ClusterErreur) {`)
	if !strings.Contains(corps, "moteursActifsDuNoeud()") {
		t.Error("battementDuNoeud n'appelle plus moteursActifsDuNoeud : la mesure ne quitterait jamais la machine")
	}
	if !strings.Contains(corps, "hb.MoteursActifs =") {
		t.Error("le battement ne remplit plus le champ du contrat")
	}
}

// TestUnMoteurQuiRepondMalNeDoitAucunNom : le port ecoute et repond, mais en 503
// (le moteur avale sa requete, la rend trop lourde, ou n'est pas un moteur). Un
// code autre que 200 n'est pas une sante : le compter comme tel nommerait un
// moteur en panne comme un moteur actif.
func TestUnMoteurQuiRepondMalNeDoitAucunNom(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	presetStrataDeTest(t, "0.1.72", "hip")
	port := moteurDeSante(t, `{"service":"strata","loaded":true}`, http.StatusServiceUnavailable)
	if err := SetConfigKey("PORT", port); err != nil {
		t.Fatal(err)
	}

	if moteurs := moteursActifsDuNoeud(); len(moteurs) != 0 {
		t.Errorf("un moteur qui repond en 503 rend %v, attendu aucune entrée", moteurs)
	}
}

// TestLeReleveDeSanteEstCache : le battement du cluster se joue toutes les
// secondes (battementDuNoeud). Sans cache, chaque battement frapperait le moteur
// d'une requete de plus : le relevé d'un battement doit nourrir les suivants.
// La Garde de duree (dix secondes) ne se juge pas ici : le delai ne se rejoue
// pas a l'horloge d'un test, et l'ecrire aurait ete dormir dix secondes pour
// verifier un chiffre.
func TestLeReleveDeSanteEstCache(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	var frappe int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == cheminSanteDuMoteur {
			atomic.AddInt32(&frappe, 1)
		}
		_, _ = w.Write([]byte(`{"service":"strata"}`))
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	presetStrataDeTest(t, "0.1.72", "hip")
	if err := SetConfigKey("PORT", u.Port()); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		if moteurs := moteursActifsDuNoeud(); len(moteurs) != 1 {
			t.Fatalf("la voie rend %v moteurs au battement %d : %v", moteurs, i, moteurs)
		}
	}
	if n := atomic.LoadInt32(&frappe); n != 1 {
		t.Errorf("le moteur a ete frappe %d fois pour trois battements : le relevé ne se cache pas", n)
	}
}

// TestUnMoteurLentNeFaitPasAttendreLeBattement : un moteur qui ne repond pas est
// un moteur absent, pas un battement suspendu. Le delai d'attente est la seule
// chose qui empeche la carte du cluster de geler sur un poste dont le moteur
// avale sa requete.
func TestUnMoteurLentNeFaitPasAttendreLeBattement(t *testing.T) {
	testHome(t)
	reinitialiseLeReleveDeSante()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * timeoutDuReleveDeSante)
		_, _ = w.Write([]byte(`{"service":"strata"}`))
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	presetStrataDeTest(t, "0.1.72", "hip")
	if err := SetConfigKey("PORT", u.Port()); err != nil {
		t.Fatal(err)
	}

	depart := time.Now()
	moteurs := moteursActifsDuNoeud()
	duree := time.Since(depart)

	if len(moteurs) != 0 {
		t.Errorf("un moteur qui ne repond pas dans le delai rend %v", moteurs)
	}
	if plafond := timeoutDuReleveDeSante + time.Second; duree > plafond {
		t.Errorf("la voie a attendu %s sur un moteur lent, plafond %s : le delai du client ne mord pas", duree, plafond)
	}
}

// TestLaListeEstTrieeEtSansDoublon : le tri, le dedup et l'entree vide se jugent
// sur la fonction pure, pas sur un etat machine. Les trois voies de la mesure
// portent des prefixes distincts (« moteur- », « llama- »/« strata- »,
// « encodeur-memoire- ») : un doublon ne peut pas naitre de la voie, et une
// garde qu'AUCUN etat ne peut mordre ne doit pas etre comptee comme testee (la
// lecon du 10/12). La fonction est donc jouee pour elle-meme.
func TestLaListeEstTrieeEtSansDoublon(t *testing.T) {
	tiers := listeDesMoteurs([]string{
		"encodeur-memoire-18081",
		"",
		"  ",
		"strata-0.1.72-hip",
		"encodeur-memoire-18081",
		"moteur-serveur-maison",
		" llama-b12257-vulkan ",
	})

	attendus := []string{
		"encodeur-memoire-18081",
		"llama-b12257-vulkan",
		"moteur-serveur-maison",
		"strata-0.1.72-hip",
	}
	if len(tiers) != len(attendus) {
		t.Fatalf("la liste rend %v, attendu %v", tiers, attendus)
	}
	for i := range attendus {
		if tiers[i] != attendus[i] {
			t.Errorf("entrée %d : %q, attendu %q — triée : %v", i, tiers[i], attendus[i], tiers)
		}
	}

	if vide := listeDesMoteurs(nil); vide == nil || len(vide) != 0 {
		t.Errorf("aucun nom rend %v, attendu une liste vide non nulle : la vue la rendrait nulle", vide)
	}
}

// TestLeNomAnnonceNeDevineJamaisUneVersion : ce que le moteur rend passe par la
// meme convention que les autres releves — « n/a », « not supported », une chaine
// vide ne deviennent pas un nom.
func TestLeNomAnnonceNeDevineJamaisUneVersion(t *testing.T) {
	for _, cas := range []struct {
		brut   string
		attend string
	}{
		{"strata", "moteur-strata"},
		{"  serveur-maison  ", "moteur-serveur-maison"},
		{"n/a", marqueDuServiceEnPlace},
		{"not supported", marqueDuServiceEnPlace},
		{"", marqueDuServiceEnPlace},
	} {
		etat := santeDuMoteur{Service: cas.brut}
		if got := nomDuMoteurAnnonce(etat, marqueDuServiceEnPlace); got != cas.attend {
			t.Errorf("service %q : nom %q, attendu %q", cas.brut, got, cas.attend)
		}
	}
}
