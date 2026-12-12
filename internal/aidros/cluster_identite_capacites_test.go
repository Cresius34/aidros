package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLaRouteDuNoeudRendLesCapacitesPubliees(t *testing.T) {
	testHome(t)
	n, err := noeudDuJour()
	if err != nil {
		t.Fatal(err)
	}
	caps, e := publieCapacitesDuNoeud(n.NodeID)
	if e != nil {
		t.Fatal(e.Message)
	}
	if len(caps) == 0 {
		t.Fatal("l'Agent ne publie aucune capacite : le test n'aurait rien a verifier")
	}

	rec := httptest.NewRecorder()
	handleClusterNode(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/node", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("la route rend %d", rec.Code)
	}
	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("la reponse n'est pas du JSON : %v", err)
	}
	lues, ok := rendu["capacites"].([]any)
	if !ok {
		t.Fatalf("la cle capacites n'est pas une liste : %v", rendu["capacites"])
	}
	if len(lues) != len(caps) {
		t.Fatalf("la route rend %d capacites, l'Agent en a publie %d : %v", len(lues), len(caps), lues)
	}
	vues := map[string]bool{}
	for _, c := range lues {
		s, ok := c.(string)
		if !ok {
			t.Fatalf("une capacite publiee n'est pas une chaine : %v", c)
		}
		vues[s] = true
	}
	for _, attendu := range []string{"cpu", "ram"} {
		if !vues[attendu] {
			t.Errorf("la route omet la capacite %q : %v", attendu, lues)
		}
	}
}
