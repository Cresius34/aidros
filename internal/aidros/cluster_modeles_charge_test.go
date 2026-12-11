package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Sans ce geste, le cache de dix secondes du relevé traverserait deux tests
// d'un même paquet : la réponse du premier serait lue comme celle du second.
func cacheDesModelesVide() {
	modelesMu.Lock()
	modelesCache = annonceDesModeles{}
	modelesAt = time.Time{}
	modelesMu.Unlock()
}

func moteurDeTest(t *testing.T, corps string, code int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != cheminDesModelesDuMoteur {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(corps))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestModelesAnnoncesParLeMoteurAttaignentLeBattement(t *testing.T) {
	testHome(t)
	cacheDesModelesVide()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"FLASH NEXT SWIFT 1.5 IQ3_S"},{"id":"FLASH NEXT SWIFT 1.5 IQ3_S"},{"id":""},{"id":"   "},{"id":"autre/modele"}]}`))
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetConfigKey("PORT", u.Port()); err != nil {
		t.Fatal(err)
	}

	annonce := modelesDuMoteurAuBase(srv.URL)
	if annonce.Fournisseur != fournisseurModelesMoteur {
		t.Errorf("le fournisseur du relevé est %q, attendu %q", annonce.Fournisseur, fournisseurModelesMoteur)
	}
	if len(annonce.Modeles) != 2 {
		t.Fatalf("le relevé rend %d modèles (%v), attendu 2 : le doublon et les deux identifiants vides doivent disparaître", len(annonce.Modeles), annonce.Modeles)
	}
	if annonce.Modeles[0] != "FLASH NEXT SWIFT 1.5 IQ3_S" || annonce.Modeles[1] != "autre/modele" {
		t.Errorf("les modèles ne sont pas triés ou pas entiers : %v", annonce.Modeles)
	}

	hb, e := battementDuNoeud("modeleur")
	if e != nil {
		t.Fatal(e.Code)
	}
	if len(hb.Modeles) != 2 {
		t.Fatalf("le battement rend %d modèles, attendu 2 : la valeur lue ne sort pas au battement", len(hb.Modeles))
	}
	if hb.FournisseurModeles != fournisseurModelesMoteur {
		t.Errorf("le battement prête un fournisseur %q, attendu %q", hb.FournisseurModeles, fournisseurModelesMoteur)
	}

	mat := carteDuNoeud(hb.NodeID, hb)
	lues, ok := mat[cleModeles].([]string)
	if !ok {
		t.Fatalf("la vue ne rend pas %q sous une liste de noms : %v", cleModeles, mat[cleModeles])
	}
	if len(lues) != 2 || lues[0] != "FLASH NEXT SWIFT 1.5 IQ3_S" {
		t.Errorf("la vue rend %v, attendu les deux noms du moteur", lues)
	}
	fournis, ok := mat[cleModelesFournis].([]string)
	if !ok || len(fournis) != 1 || fournis[0] != fournisseurModelesMoteur {
		t.Errorf("la vue ne nomme pas son fournisseur : %v", mat[cleModelesFournis])
	}
}

func TestMoteurSansReponseLaisseLabsence(t *testing.T) {
	testHome(t)
	cacheDesModelesVide()

	if err := SetConfigKey("PORT", "1"); err != nil {
		t.Fatal(err)
	}

	for _, cas := range []struct {
		nom   string
		corps string
		code  int
	}{
		{"moteur muet en 503", `{}`, 503},
		{"reponse sans data", `{"object":"list"}`, 200},
		{"data vide", `{"data":[]}`, 200},
		{"data illisible", `{"data":"pas une liste"}`, 200},
		{"aucun identifiant", `{"data":[{"id":""},{"id":"   "}]}`, 200},
	} {
		t.Run(cas.nom, func(t *testing.T) {
			annonce := modelesDuMoteurAuBase(moteurDeTest(t, cas.corps, cas.code))
			if annonce.vu() {
				t.Errorf("le relevé rend %v sur %q : l'absence est devenue une valeur", annonce.Modeles, cas.nom)
			}
			if annonce.Fournisseur != "" {
				t.Errorf("le relevé prête un fournisseur %q sans modèle : %q", annonce.Fournisseur, cas.nom)
			}
		})
	}

	hb, e := battementDuNoeud("modeleur-muet")
	if e != nil {
		t.Fatal(e.Code)
	}
	if len(hb.Modeles) != 0 {
		t.Errorf("le battement rend %v alors que personne n'a répondu", hb.Modeles)
	}
	if hb.FournisseurModeles != "" {
		t.Errorf("le battement nomme un fournisseur %q sans modèle", hb.FournisseurModeles)
	}
	mat := carteDuNoeud(hb.NodeID, hb)
	if _, presente := mat[cleModeles]; presente {
		t.Errorf("la vue rend %q vide : un nœud sans modèle doit garder sa ligne sans la clé", cleModeles)
	}
	if _, presente := mat[cleModelesFournis]; presente {
		t.Errorf("la vue rend %q vide", cleModelesFournis)
	}
}

func TestPresetDistantNommeSonModeleSansLePreterAuMoteur(t *testing.T) {
	testHome(t)
	cacheDesModelesVide()

	if err := SetConfigKey("PORT", "1"); err != nil {
		t.Fatal(err)
	}
	if err := WriteConfig(map[string]string{
		"EXTERNAL":       "1",
		"EXTERNAL_URL":   "https://api.exemple.test/v1",
		"EXTERNAL_MODEL": "modele-du-voisin",
	}); err != nil {
		t.Fatal(err)
	}

	annonce := modelesDuBattement()
	if len(annonce.Modeles) != 1 || annonce.Modeles[0] != "modele-du-voisin" {
		t.Fatalf("le preset distant rend %v, attendu son seul modèle", annonce.Modeles)
	}
	if annonce.Fournisseur != fournisseurModelesPreset {
		t.Errorf("le relevé se dit %q, attendu %q : un modèle lu dans la config n'a pas été chargé par le moteur", annonce.Fournisseur, fournisseurModelesPreset)
	}

	cacheDesModelesVide()
	if err := WriteConfig(map[string]string{"EXTERNAL": "1", "EXTERNAL_URL": "https://api.exemple.test/v1"}); err != nil {
		t.Fatal(err)
	}
	if annonce := modeleDuPresetActif(); annonce.vu() {
		t.Errorf("un preset distant sans modèle nommé rend %v : le nom s'invente", annonce.Modeles)
	}

	cacheDesModelesVide()
	if err := WriteConfig(map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if annonce := modeleDuPresetActif(); annonce.vu() {
		t.Errorf("un preset local rend %v par la voie distante", annonce.Modeles)
	}
}

func TestModelesDuBattementTraversentLeJSON(t *testing.T) {
	testHome(t)
	cacheDesModelesVide()

	hb := NodeHeartbeat{
		SchemaVersion:      schemaVersion,
		NodeID:             "noeud-lointain",
		Date:               "2026-12-11T09:00:00Z",
		Sante:              santeAgentVivant,
		Modeles:            []string{"modele-du-voisin"},
		FournisseurModeles: fournisseurModelesPreset,
	}
	brut, err := json.Marshal(hb)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(brut), `"modeles":["modele-du-voisin"]`) {
		t.Errorf("le JSON du battement ne porte pas la clé modeles : %s", brut)
	}
	if !strings.Contains(string(brut), `"fournisseur_modeles":"`+fournisseurModelesPreset+`"`) {
		t.Errorf("le JSON du battement ne nomme pas son fournisseur : %s", brut)
	}

	var relu NodeHeartbeat
	if err := json.Unmarshal(brut, &relu); err != nil {
		t.Fatal(err)
	}
	if len(relu.Modeles) != 1 || relu.Modeles[0] != "modele-du-voisin" {
		t.Errorf("le battement relué rend %v : la voie du Hub perd la donnée en route", relu.Modeles)
	}
	mat := carteDuNoeud(relu.NodeID, relu)
	if lues, ok := mat[cleModeles].([]string); !ok || len(lues) != 1 {
		t.Errorf("la vue d'un battement relué ne rend pas ses modèles : %v", mat[cleModeles])
	}

	hbVide := NodeHeartbeat{SchemaVersion: schemaVersion, NodeID: "muet", Date: "2026-12-11T09:00:00Z", Sante: santeAgentVivant}
	brutVide, err := json.Marshal(hbVide)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(brutVide), "modeles") {
		t.Errorf("un battement sans modèle écrit une clé modeles : %s", brutVide)
	}
}

func TestAgregatDuClusterRassembleLesModelesChargez(t *testing.T) {
	lignes := []map[string]any{
		{cleMateriel: map[string]any{cleModeles: []string{"zeta", "alpha"}, cleModelesFournis: []string{fournisseurModelesMoteur}}},
		{cleMateriel: map[string]any{cleModeles: []string{"alpha", " omicron "}, cleModelesFournis: []string{fournisseurModelesPreset}}},
		{cleMateriel: map[string]any{cleModeles: []string{"  "}}},
		{cleMateriel: map[string]any{}},
		{},
	}

	agregat := materielDuCluster(lignes)
	lues, ok := agregat[cleModeles].([]string)
	if !ok {
		t.Fatalf("l'agrégat ne rend pas %q : %v", cleModeles, agregat[cleModeles])
	}
	if strings.Join(lues, ",") != "alpha,omicron,zeta" {
		t.Errorf("l'agrégat rend %v, attendu alpha,omicron,zeta triés et sans doublon", lues)
	}
	if n, ok := agregat[cleModelesTotal].(int); !ok || n != 3 {
		t.Errorf("%q = %v, attendu 3", cleModelesTotal, agregat[cleModelesTotal])
	}
	fournis, ok := agregat[cleModelesFournis].([]string)
	if !ok || strings.Join(fournis, ",") != fournisseurModelesMoteur+","+fournisseurModelesPreset {
		t.Errorf("l'agrégat ne nomme pas ses deux fournisseurs : %v", agregat[cleModelesFournis])
	}
	if n, ok := agregat["modeles_noeuds"].(int); !ok || n != 2 {
		t.Errorf("%q = %v, attendu 2 (le troisième nœud n'a qu'un nom vide)", "modeles_noeuds", agregat["modeles_noeuds"])
	}

	agregatVide := materielDuCluster([]map[string]any{{cleMateriel: map[string]any{}}})
	if n, ok := agregatVide[cleModelesTotal].(int); !ok || n != 0 {
		t.Errorf("un cluster sans modèle rend %q = %v, attendu 0", cleModelesTotal, agregatVide[cleModelesTotal])
	}
	if _, presente := agregatVide[cleModelesFournis]; presente {
		t.Errorf("un cluster sans modèle nomme un fournisseur : %v", agregatVide[cleModelesFournis])
	}
}

func TestCapaciteDesModelesSePublieAvecSonTemoignage(t *testing.T) {
	testHome(t)
	cacheDesModelesVide()

	if err := SetConfigKey("PORT", "1"); err != nil {
		t.Fatal(err)
	}
	if err := WriteConfig(map[string]string{
		"EXTERNAL":       "1",
		"EXTERNAL_URL":   "https://api.exemple.test/v1",
		"EXTERNAL_MODEL": "modele-pret",
	}); err != nil {
		t.Fatal(err)
	}

	caps := capacitesDuNoeud("noeud-de-test")
	var trouve *WorkerCapability
	for i := range caps {
		if caps[i].CapabiliteID == "modeles" {
			trouve = &caps[i]
		}
	}
	if trouve == nil {
		t.Fatalf("l'Agent ne publie aucune capacité « modeles » : %d capacités, aucun identifiant « modeles »", len(caps))
	}
	if trouve.Modele != "modele-pret" {
		t.Errorf("la capacité rend Modele=%q, attendu le modèle annoncé", trouve.Modele)
	}
	if trouve.Moteur != fournisseurModelesPreset {
		t.Errorf("la capacité rend Moteur=%q, attendu le fournisseur du relevé", trouve.Moteur)
	}
	if trouve.Assurance == "" || trouve.DeclareLe == "" || trouve.NodeID == "" {
		t.Errorf("la capacité est publiée à moitié : assurance %q, date %q, nœud %q", trouve.Assurance, trouve.DeclareLe, trouve.NodeID)
	}
	if e := clusterCapabiliteAssuree(*trouve); e != nil {
		t.Errorf("la capacité des modèles est refusée par le contrat : %s", e.Code)
	}
	if !strings.Contains(trouve.Avis, cheminDesModelesDuMoteur) {
		t.Errorf("l'avis ne nomme pas la voie jouée (%s) : %q", cheminDesModelesDuMoteur, trouve.Avis)
	}

	cacheDesModelesVide()
	if err := WriteConfig(map[string]string{}); err != nil {
		t.Fatal(err)
	}
	for _, c := range capacitesDuNoeud("noeud-de-test") {
		if c.CapabiliteID == "modeles" {
			t.Errorf("sans modèle annoncé, la capacité « modeles » est publiée quand même : %q", c.Modele)
		}
	}
}

func TestLeRepasseurRefuseUnJobIllisibleAvantDeLePlacer(t *testing.T) {
	testHome(t)

	sansOperation := jobNeuf("", "req-forme", "idem-forme")
	if e := validationDuJob(sansOperation); e == nil || e.Code != codeJobSansOperation {
		t.Fatalf("validationDuJob sur un job sans opération rend %v, attendu %q", e, codeJobSansOperation)
	}

	prioriteNegative := jobNeuf("tester", "req-priorite", "idem-priorite")
	prioriteNegative.Priorite = -1
	if e := validationDuJob(prioriteNegative); e == nil || e.Code != codeJobReglageRefuse {
		t.Fatalf("validationDuJob sur une priorité négative rend %v, attendu %q", e, codeJobReglageRefuse)
	}

	if _, e := placeLeJob("importe-quoi"); e == nil || e.Code != "registre_eteint" {
		t.Fatalf("placeLeJob registre éteint rend %v : le geste ne peut plus être joué jusqu'au magasin", e)
	}

	if e := activeRegistre(true); e != nil {
		t.Fatal(e)
	}
	j := jobNeuf("", "req-place", "idem-place")
	j.JobID = identifiantDuJob("job")
	j.Etat = jobEnFile
	if e := ecrireLeJob(j); e != nil {
		t.Fatal(e.Code)
	}
	if _, e := placeLeJob(j.JobID); e == nil || e.Code != codeJobSansOperation {
		t.Errorf("placeLeJob sur un job en file sans opération rend %v, attendu %q : la validation du magasin n'est pas branchée au geste du répasseur", e, codeJobSansOperation)
	}

	j.Target = map[string]string{cleOperation: "tester"}
	if e := ecrireLeJob(j); e != nil {
		t.Fatal(e.Code)
	}
	if _, e := placeLeJob(j.JobID); e == nil || e.Code == codeJobSansOperation {
		t.Errorf("placeLeJob sur un job bien formé rend %v : la validation refuse ce qui est correct", e)
	}
}
