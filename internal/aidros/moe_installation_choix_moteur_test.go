package aidros

import (
	"encoding/json"
	"strings"
	"testing"
)

// Le 21/12/2026, l'installation d'un NemoChonk échouait avant toute tentative : la
// route d'installation ne consultait que la table interne des familles, qui ne nomme
// que swift et qwen. Ces filets tiennent les trois pièces qui réparent ça : le drapeau
// « recommended » que le moteur pose sur sa taille de prédilection (dans un sous-objet
// dont le nom change avec la famille), le verdict de tenue rendu en anglais par le
// moteur, et le millésime que l'installateur doit nommer.

// machineDeTest : la carte et la RAM que TestMoeRecommend fige déjà (5060 Ti 16 Go +
// 3070 8 Go, 47 Go de RAM). Un seul état, pour qu'aucun de ces filets ne dépende du
// poste qui le joue.
func machineDeTest() moeEnv {
	return moeEnv{Supported: true, Main: 1, Helper: 0, RAMGB: 47, DiskFreeGB: 400,
		GPUs: []moeGPU{{Index: 0, VRAMGB: 8, Arch: 86}, {Index: 1, VRAMGB: 16, Arch: 120}}}
}

// TestLaTailleRecommandeeSeLitSousNimporteQuelNom : le moteur désigne sa taille dans un
// sous-objet nommé d'après la famille (mesuré sur le 0.1.87 : « nemochonk », « hy4 »,
// « inkling », « ling32 », « qwen4 »). Un décodage qui ne regarderait qu'une clé fixe
// laisserait la modale sans aucune taille préchoisie pour les familles neuves.
func TestLaTailleRecommandeeSeLitSousNimporteQuelNom(t *testing.T) {
	fixture := `{
	  "families": [
	    {"family": "nemochonk", "sizes": [
	      {"model": "Ultra", "id": "nemochonk-ultra", "on_this_pc": "may run slower",
	        "nemochonk": {"recommended": false, "feasible": true}},
	      {"model": "Compact", "id": "nemochonk-compact", "on_this_pc": "fits",
	        "nemochonk": {"recommended": true, "feasible": true}}
	    ]},
	    {"family": "qwen4-35b-a3b", "sizes": [
	      {"model": "Ultra", "id": "qwen4-ultra", "on_this_pc": "fits",
	        "qwen4": {"recommended": true}}
	    ]},
	    {"family": "swift", "sizes": [
	      {"model": "IQ3_S", "id": "iq3_s", "on_this_pc": "fits",
	        "experimental": true, "nemochonk": {"recommended": true}}
	    ]}
	  ]
	}`
	var cat strataCatalogue
	if err := json.Unmarshal([]byte(fixture), &cat); err != nil {
		t.Fatalf("fixture illisible : %v", err)
	}

	compacte := strataSize(&cat, "nemochonk", "Compact")
	if compacte == nil {
		t.Fatal("la taille Compact est introuvable dans la fixture")
	}
	if !compacte.Recommande {
		t.Error("le drapeau recommended du sous-objet « nemochonk » n'a pas été lu : la modale n'aurait rien à préchoisir")
	}
	ultra := strataSize(&cat, "nemochonk", "Ultra")
	if ultra == nil || ultra.Recommande {
		t.Error("la taille Ultra (recommended false) ressort recommandée : le drapeau n'est pas distingué")
	}

	qwen4 := strataSize(&cat, "qwen4-35b-a3b", "Ultra")
	if qwen4 == nil || !qwen4.Recommande {
		t.Error("le drapeau sous le nom « qwen4 » n'a pas été lu : un décodage à clé fixe ne voit que la première famille")
	}

	swift := strataSize(&cat, "swift", "IQ3_S")
	if swift == nil || !swift.Recommande {
		t.Error("le drapeau lu ne doit pas dépendre du nom de la famille")
	}
}

// TestLaRecommandationVientDuMoteur : sans le catalogue, strataRecoDeLaFamille
// ne peut que retomber sur la table interne, qui ignore les familles neuves. C'est le
// cœur du défaut : le moteur savait, Aidros affichait vide.
func TestLaRecommandationVientDuMoteurQuandIlLaConnaît(t *testing.T) {
	fixture := `{
	  "families": [
	    {"family": "nemochonk", "sizes": [
	      {"model": "Ultra", "id": "nemochonk-ultra", "on_this_pc": "fits", "nemochonk": {"recommended": true}},
	      {"model": "Compact", "id": "nemochonk-compact", "on_this_pc": "fits", "nemochonk": {"recommended": false}}
	    ]},
	    {"family": "qwen", "sizes": [
	      {"model": "IQ3_S", "id": "iq3_s", "on_this_pc": "fits"}
	    ]}
	  ],
	  "recommendation": {"family": "qwen", "model": "IQ3_XXS"}
	}`
	var cat strataCatalogue
	if err := json.Unmarshal([]byte(fixture), &cat); err != nil {
		t.Fatalf("fixture illisible : %v", err)
	}
	env := machineDeTest()

	if got := strataRecoDeLaFamille(&cat, "nemochonk", env); got != "Ultra" {
		t.Errorf("nemochonk : %q, attendu Ultra (la taille que le moteur désigne)", got)
	}

	if got := strataRecoDeLaFamille(&cat, "qwen", env); got != "IQ3_XXS" {
		t.Errorf("qwen : %q, attendu IQ3_XXS (l'avis global du moteur pour ce poste)", got)
	}

	// Sans catalogue, la famille neuve retombe sur la table interne, qui ne la connaît
	// pas : vide, et c'est le comportement d'avant, gardé comme repli.
	if got := strataRecoDeLaFamille(nil, "nemochonk", env); got != "" {
		t.Errorf("sans catalogue, nemochonk : %q, attendu vide (la table interne ne la nomme pas)", got)
	}
	// Une famille que la table interne connaît garde son ancienne recommandation.
	if got := strataRecoDeLaFamille(nil, "swift", env); got != "IQ3_XXS" {
		t.Errorf("sans catalogue, swift : %q, attendu IQ3_XXS (le repli sur la table interne)", got)
	}
}

// TestLeVerdictDuMoteurSeLit : le moteur rend « fits » ou « may run slower » (mesuré :
// une seule famille rend le second). Traiter toute chaîne non vide comme une tenue
// appellerait « utilisable » un modèle que le moteur déclare ne pas tenir.
func TestLeVerdictDuMoteurSeLit(t *testing.T) {
	cas := []struct {
		verdict string
		attendu bool
	}{
		{"fits", true},
		{"may run slower", true},
		{"does not fit", false},
		{"", false},
		{"FITS", true},
	}
	for _, c := range cas {
		if got := strataVerdictDe(c.verdict); got != c.attendu {
			t.Errorf("verdict %q : %v, attendu %v", c.verdict, got, c.attendu)
		}
	}
}

// TestLInstallateurNommeLeMoteurChoisi : le panneau a un sélecteur de moteur. Si la
// route d'installation ne lit pas ce millésime, le bouton installe le moteur épinglé
// sous une étiquette de l'autre : un NemoChonk posé sur le 0.1.84, et l'erreur du
// 21/12 reviendrait sous une autre forme.
func TestLInstallateurNommeLeMoteurChoisi(t *testing.T) {
	goSrc, err := sourceGo("backend_moe.go")
	if err != nil {
		t.Fatalf("lire backend_moe.go : %v", err)
	}
	req := corpsFonction(t, goSrc, "type moeInstallReq struct {")
	if !strings.Contains(req, `json:"moteur,omitempty"`) {
		t.Error("moeInstallReq n'a plus de champ moteur : la route ne saurait pas quel moteur installer")
	}

	install := corpsFonction(t, goSrc, "func handleMoeInstall(")
	if !strings.Contains(install, "moeInstalleCeChoix(req)") {
		t.Error("handleMoeInstall ne passe plus la requête complète à la garde : le moteur choisi serait ignoré")
	}
	if strings.Contains(install, "for _, f := range moeFamilies") {
		t.Error("handleMoeInstall recompare encore la seule table interne : une famille neuve serait refusée avant toute installation")
	}

	juge := corpsFonction(t, goSrc, "func moeInstalleCeChoix(")
	if !strings.Contains(juge, "moeKnowsChoice(req.Family, req.Quant)") {
		t.Error("moeInstalleCeChoix a perdu le repli sur la table interne")
	}
	if !strings.Contains(juge, "strataCatalogueDuMoteurDans(req.Moteur, backend, req.Dossier)") {
		t.Error("moeInstalleCeChoix ne consulte pas le catalogue du moteur demandé : la famille neuve resterait inconnue")
	}

	strata, err := sourceGo("backend_moe_strata.go")
	if err != nil {
		t.Fatalf("lire backend_moe_strata.go : %v", err)
	}
	installe := corpsFonction(t, strata, "func moeStrataInstall(")
	if !strings.Contains(installe, "gardeMoteurDemande(r.Moteur, moteurDuManifeste(manifeste))") {
		t.Error("moeStrataInstall ne confronte plus le moteur choisi au manifeste embarqué : il poserait le millésime épinglé sous une étiquette de l'autre")
	}

	js := sourceJs(t, "10b-moe.js")
	pose := corpsFonction(t, js, "async function moeInstall(")
	if !strings.Contains(pose, "body.moteur=moeMoteur") {
		t.Error("moeInstall n'envoie plus le millésime affiché : la route retomberait sur le moteur épinglé")
	}
}
