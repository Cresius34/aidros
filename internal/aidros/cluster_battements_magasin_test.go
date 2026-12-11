package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func intPtr(v int) *int { return &v }

func battementDeTest(id string, vramLibres []*int) NodeHeartbeat {
	ram := 8192
	lat := 7
	gpus := make([]GPUResource, 0, len(vramLibres))
	for i, v := range vramLibres {
		gpus = append(gpus, GPUResource{
			SchemaVersion:   schemaVersion,
			GpuID:           id + "-gpu" + string(rune('0'+i)),
			NodeID:          id,
			Fournisseur:     "amd-smi",
			Nom:             "R9700",
			VramTotaleMiB:   16384,
			VramUtiliseeMiB: 12288,
			VramLibreMiB:    v,
		})
	}
	return NodeHeartbeat{
		SchemaVersion: schemaVersion,
		NodeID:        id,
		Date:          "2026-12-09T18:00:00Z",
		Sante:         santeAgentVivant,
		Gpu:           gpus,
		Cpu: &CPUResource{
			SchemaVersion:   schemaVersion,
			NodeID:          id,
			Fournisseur:     "registre-hardware+go-runtime",
			Nom:             "AMD Ryzen 9 7950X3D 16-Core Processor",
			JeuInstructions: "AMD64",
			CoeursLogiques:  32,
			FrequenceMHz:    intPtr(4200),
			CoeursPhysiques: intPtr(16),
			ChargePct:       intPtr(37),
		},
		RamLibreMiB:   &ram,
		LatenceMs:     &lat,
		MoteursActifs: []string{"strata-0.1.72-hip"},
	}
}

// TestLeBattementRicheSeRangeEtSeRelit : la mesure arrive et RESTE. C'est le point
// de ce fichier — avant, le Hub datait la vie et jetait le corps.
func TestLeBattementRicheSeRangeEtSeRelit(t *testing.T) {
	testHome(t)

	entree := battementDeTest("poste-riche", []*int{intPtr(4096)})
	if e := consigneBattementDuNoeud(entree); e != nil {
		t.Fatalf("ranger un battement riche : %s — %s", e.Code, e.Message)
	}

	relu, vu := battementConserve("poste-riche")
	if !vu {
		t.Fatal("le battement rangé ne se relit pas : la mesure serait perdue après son propre envoi")
	}
	if relu.NodeID != "poste-riche" {
		t.Errorf("le battement conservé porte %q", relu.NodeID)
	}
	if len(relu.Gpu) != 1 || relu.Gpu[0].VramLibreMiB == nil || *relu.Gpu[0].VramLibreMiB != 4096 {
		t.Errorf("la VRAM libre n'est pas conservée : %+v", relu.Gpu)
	}
	if relu.RamLibreMiB == nil || *relu.RamLibreMiB != 8192 {
		t.Errorf("la RAM libre n'est pas conservée : %v", relu.RamLibreMiB)
	}
	if relu.LatenceMs == nil || *relu.LatenceMs != 7 {
		t.Errorf("la latence réseau n'est pas conservée : %v", relu.LatenceMs)
	}
	if len(relu.MoteursActifs) != 1 {
		t.Errorf("les moteurs actifs ne sont pas conservés : %v", relu.MoteursActifs)
	}
}

// TestUnBattementSansIdentifiantRefuseAvecUnCodeNomme : ranger sous personne est
// impossible ; l'erreur est nommée, la mesure n'est pas silencieusement perdue.
func TestUnBattementSansIdentifiantRefuseAvecUnCodeNomme(t *testing.T) {
	testHome(t)

	e := consigneBattementDuNoeud(battementDeTest("", []*int{intPtr(1024)}))
	if e == nil || e.Code != "battement_sans_identifiant" {
		t.Errorf("un battement sans node_id : %+v, attendu le code battement_sans_identifiant", e)
	}
}

// TestUnNoeudSansBattementRendLabsencePasUnZero : le scheduler doit savoir qu'il
// ne sait pas. Un zéro muet ferait placer une charge sur une machine sans carte.
func TestUnNoeudSansBattementRendLabsencePasUnZero(t *testing.T) {
	testHome(t)

	if _, vu := battementConserve("jamais-battu"); vu {
		t.Error("un nœud jamais battu se relit comme s'il avait un battement")
	}
	if _, vu := battementConserve(""); vu {
		t.Error("un identifiant vide se relit comme s'il portait un battement")
	}
}

// TestLaVRAMLibreLaPlusPetiteGagneEtLesAbsentesSontSautees : une carte dont le
// fournisseur ne rend pas la valeur libre ne compte pas comme libre à zéro.
func TestLaVRAMLibreLaPlusPetiteGagneEtLesAbsentesSontSautees(t *testing.T) {
	hb := battementDeTest("multi", []*int{intPtr(6000), nil, intPtr(2048), intPtr(9000)})

	min, cartes, mesure := vramLibreMinDuBattement(hb)
	if !mesure {
		t.Fatal("aucune mesure alors que trois cartes en rendent une")
	}
	if min != 2048 {
		t.Errorf("VRAM libre minimale = %d, attendu 2048", min)
	}
	if cartes != 3 {
		t.Errorf("%d cartes comptées, attendu 3 (la carte sans valeur libre est sautée, pas comptée à zéro)", cartes)
	}

	aucune := battementDeTest("aveugle", []*int{nil, nil})
	if _, _, mesure := vramLibreMinDuBattement(aucune); mesure {
		t.Error("des cartes sans valeur libre rendent une mesure : l'absence devient un zéro")
	}

	// Un seul zéro rendu est une mesure réelle, pas une absence : il doit gagner.
	zero := battementDeTest("saturee", []*int{intPtr(0), intPtr(5000)})
	if min, _, mesure := vramLibreMinDuBattement(zero); !mesure || min != 0 {
		t.Errorf("la carte saturée (0 libre) doit être le minimum mesuré : min=%d mesure=%v", min, mesure)
	}
}

// TestLeRegistreConserveEnfinLaVRAMParLePatch : la preuve par la ROUTE, pas
// seulement par la fonction. C'est exactement le geste de l'Agent (PATCH au Hub
// avec un battement riche) ; avant ce fichier le Hub datait la vie et jetait le
// corps, donc le scheduler n'avait aucune VRAM à comparer.
func TestLeRegistreConserveEnfinLaVRAMParLePatch(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}

	if _, e := enregistreNoeudDuRegistre(noeudDeTest("poste-patch", roleAgent)); e != nil {
		t.Fatal(e.Code)
	}

	corps, err := json.Marshal(battementDeTest("poste-patch", []*int{intPtr(3072)}))
	if err != nil {
		t.Fatal(err)
	}

	requete := httptest.NewRequest(http.MethodPatch, "/api/cluster/registry?node_id=poste-patch", strings.NewReader(string(corps)))
	requete.Header.Set("Content-Type", "application/json")
	rendu := httptest.NewRecorder()
	handleClusterRegistre(rendu, requete)

	if rendu.Code != http.StatusOK {
		t.Fatalf("le PATCH répond %d, attendu 200 : %s", rendu.Code, rendu.Body.String())
	}

	var corpsRep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &corpsRep); err != nil {
		t.Fatalf("la réponse du PATCH est illisible : %v", err)
	}
	if garde, _ := corpsRep["mesure_gardee"].(bool); !garde {
		t.Errorf("le PATCH ne confirme pas avoir gardé la mesure : %v", corpsRep)
	}
	if avis, _ := corpsRep["avis_mesure"].(string); avis != "" {
		t.Errorf("le PATCH signale un souci de mesure : %s", avis)
	}

	relu, vu := battementConserve("poste-patch")
	if !vu {
		t.Fatal("après le PATCH, le Hub n'a rien gardé : c'est le défaut d'avant ce fichier, la VRAM retombe")
	}
	if len(relu.Gpu) != 1 || relu.Gpu[0].VramLibreMiB == nil || *relu.Gpu[0].VramLibreMiB != 3072 {
		t.Errorf("la VRAM libre envoyée par le PATCH n'est pas conservée : %+v", relu.Gpu)
	}

	// La vie du nœud reste tenue par le même geste (rien de la tranche ne la retire).
	if vie, _ := corpsRep["vie"].(string); vie != vieRegistreVivant {
		t.Errorf("le PATCH ne tient plus la vie du nœud : %v", corpsRep["vie"])
	}
}

// TestLePatchSansCorpsTientLaVieSansInventerDeMesure : un battement qui ne dit
// rien sur la VRAM ne doit pas créer une mesure fausse ; la vie se tient quand même.
func TestLePatchSansCorpsTientLaVieSansInventerDeMesure(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}

	if _, e := enregistreNoeudDuRegistre(noeudDeTest("poste-vide", roleAgent)); e != nil {
		t.Fatal(e.Code)
	}

	requete := httptest.NewRequest(http.MethodPatch, "/api/cluster/registry?node_id=poste-vide", strings.NewReader(""))
	rendu := httptest.NewRecorder()
	handleClusterRegistre(rendu, requete)

	if rendu.Code != http.StatusOK {
		t.Fatalf("le PATCH sans corps répond %d, attendu 200", rendu.Code)
	}
	var corpsRep map[string]any
	if err := json.Unmarshal(rendu.Body.Bytes(), &corpsRep); err != nil {
		t.Fatal(err)
	}
	if garde, presente := corpsRep["mesure_gardee"]; presente && garde == true {
		t.Error("un PATCH sans corps prétend avoir gardé une mesure")
	}
	if _, vu := battementConserve("poste-vide"); vu {
		t.Error("un PATCH sans corps a inventé un battement")
	}
}

// TestLeRegistreLitLeCorpsDuBattement : la route ne doit pas redevenir un simple
// horodatage. Le filet relit le fichier du registre, comme la règle du dépôt pour
// les autres règles : changer le PATCH sans le filet rougit.
func TestLeRegistreLitLeCorpsDuBattement(t *testing.T) {
	handler, err := os.ReadFile("cluster_registre.go")
	if err != nil {
		t.Fatalf("le fichier du registre est illisible : %v", err)
	}
	for _, attendu := range []string{
		"consigneBattementDuNoeud(hb)",
		"json.Unmarshal(brut, &hb)",
		"mesureGardee = true",
	} {
		if !strings.Contains(string(handler), attendu) {
			t.Errorf("le PATCH ne joue plus %s : le Hub retomberait sur « dater la vie et jeter la VRAM »", attendu)
		}
	}
}

// TestLaCarteExposeLaVRAMConservee : la vue matérielle du cahier (VRAM disponible,
// moteurs actifs) ne peut afficher que ce que la carte rend. Un nœud battu rend sa
// VRAM lue ; un nœud non battu ne la rend pas (absence, pas zéro).
func TestLaCarteExposeLaVRAMConservee(t *testing.T) {
	testHome(t)
	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}

	if _, e := enregistreNoeudDuRegistre(noeudDeTest("carte-battue", roleAgent)); e != nil {
		t.Fatal(e.Code)
	}
	if _, e := enregistreNoeudDuRegistre(noeudDeTest("carte-muette", roleAgent)); e != nil {
		t.Fatal(e.Code)
	}
	if e := consigneBattementDuNoeud(battementDeTest("carte-battue", []*int{intPtr(5120)})); e != nil {
		t.Fatal(e.Code)
	}

	carte := carteRegistre()
	lignes, ok := carte["registre"].([]map[string]any)
	if !ok {
		t.Fatalf("la carte ne rend pas ses lignes : %T", carte["registre"])
	}
	parID := map[string]map[string]any{}
	for _, l := range lignes {
		if id, _ := l["node_id"].(string); id != "" {
			parID[id] = l
		}
	}

	battue, vu := parID["carte-battue"]
	if !vu {
		t.Fatal("le nœud battu a disparu de la carte")
	}
	if v, presente := battue["vram_libre_mib"]; !presente || v != 5120 {
		t.Errorf("la carte ne rend pas la VRAM libre conservée : %v (présente=%v)", v, presente)
	}
	if c, _ := battue["gpu_compte"].(int); c != 1 {
		if c64, _ := battue["gpu_compte"].(int64); c64 != 1 {
			t.Errorf("la carte rend %v GPU pour le nœud battu, attendu 1", battue["gpu_compte"])
		}
	}
	if _, presente := battue["moteurs_actifs"]; !presente {
		t.Error("la carte ne rend pas les moteurs actifs du nœud battu : la vue matérielle serait muette")
	}

	muette, vu := parID["carte-muette"]
	if !vu {
		t.Fatal("le nœud non battu a disparu de la carte")
	}
	if v, presente := muette["vram_libre_mib"]; presente {
		t.Errorf("la carte rend une VRAM pour un nœud jamais battu : %v (l'absence doit rester absence)", v)
	}
}
