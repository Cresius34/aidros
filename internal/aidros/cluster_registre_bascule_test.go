package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestInterrupteurDuRegistreJoueLesDeuxSens : la bascule de la carte du réseau,
// dans les deux sens, avec ce que l'interface envoie VRAIMENT.
//
// Le 7/12 au soir, deux trous mesurés sur le service 18090 :
//   - POST /api/cluster/registry?activer=1, sans corps : 400
//     {"code":"noeud_illisible","recu":"EOF"}. La route exige une entrée de
//     registre, l'interrupteur n'en envoie aucune : la demande d'allumage
//     échouait APRÈS avoir allumé, et l'interface affichait sa propre erreur.
//   - Aucune porte pour ÉTEINDRE. activeRegistre sait faire les deux, mais en
//     production un seul appelant la nommait, toujours avec vrai.
//
// Un test qui enverrait un corps d'inscription sur la voie d'allumage ne verrait
// pas le premier défaut : c'est l'ABSENCE de corps qui le déclenche. Les deux
// voies sont donc jouées comme le JS les joue.
func TestInterrupteurDuRegistreJoueLesDeuxSens(t *testing.T) {
	testHome(t)

	rec := httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodPost, "/api/cluster/registry?activer=1", strings.NewReader("")))
	if rec.Code != http.StatusOK {
		t.Errorf("la demande d'allumage sans corps rend %d (%s), attendu 200 : l'interrupteur de la carte du réseau échoue sur sa propre demande", rec.Code, rec.Body.String())
	}
	if registreEteint() {
		t.Error("la demande d'allumage sans corps n'a pas allumé le registre")
	}

	rec = httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodPost, "/api/cluster/registry?arreter=1", strings.NewReader("")))
	if rec.Code != http.StatusOK {
		t.Fatalf("la demande d'extinction rend %d (%s), attendu 200 : le registre ne pourrait pas s'éteindre", rec.Code, rec.Body.String())
	}
	if !registreEteint() {
		t.Error("la demande d'extinction a rendu 200 sans éteindre le registre")
	}

	rec = httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/registry", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("le registre éteint rend %d au GET, attendu 503 : l'extinction serait un mot sans effet sur la carte", rec.Code)
	}

	rec = httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodPost, "/api/cluster/registry?activer=1&arreter=1", strings.NewReader("")))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("une demande qui allume et éteint à la fois rend %d, attendu 422 : les deux ordres se contredisent", rec.Code)
	}
	if !registreEteint() {
		t.Error("la demande contradictoire a quand même agi : le registre doit rester dans son état d'avant")
	}

	rec = httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodPost, "/api/cluster/registry", strings.NewReader("")))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("un POST sans corps sur un registre éteint rend %d, attendu 503 : la voie d'inscription doit rester gardée", rec.Code)
	}
	if registreEteint() == false {
		t.Error("un POST sans corps a allumé un registre éteint sans le demander")
	}
}

// TestInscriptionAvecCorpsGardeSaVoie : mon correctif du corps vide ne doit pas
// avoir déplacé l'inscription d'un nœud, qui passe par le MÊME chemin. Le corps
// est lu une fois et décodé de la même façon : le test du 5/12 le prouvait, il
// est rejoué ici sous la forme que j'ai changée (Unmarshal sur une lecture, et
// non NewDecoder), pour que la preuve porte sur le code d'aujourd'hui.
func TestInscriptionAvecCorpsGardeSaVoie(t *testing.T) {
	testHome(t)

	rec := httptest.NewRecorder()
	corps, err := json.Marshal(noeudDeTest("noeud-corps-plein", roleAgent))
	if err != nil {
		t.Fatal(err)
	}
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodPost, "/api/cluster/registry?activer=1", strings.NewReader(string(corps))))
	if rec.Code != http.StatusOK {
		t.Fatalf("l'inscription avec corps rend %d (%s)", rec.Code, rec.Body.String())
	}
	if !getJSON(bkNoeuds, cleNoeud+":noeud-corps-plein", &ClusterNode{}) {
		t.Error("le POST qui allume n'inscrit plus le nœud qu'il reçoit : mon correctif du corps vide a déplacé l'inscription")
	}

	rec = httptest.NewRecorder()
	handleClusterRegistre(rec, httptest.NewRequest(http.MethodPost, "/api/cluster/registry", strings.NewReader("{ pas du JSON")))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("un corps illisible rend %d, attendu 400 : le décodage ne serait plus gardé", rec.Code)
	}
}
