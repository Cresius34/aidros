package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestLesDouzeOperationsAgentSontNommees(t *testing.T) {
	if len(operationsAgentAutorisees) != 12 {
		t.Errorf("%d opérations autorisées, la mission 03 en écrit 12", len(operationsAgentAutorisees))
	}
	vues := map[string]bool{}
	for _, op := range operationsAgentAutorisees {
		if vues[op] {
			t.Errorf("%q est écrit deux fois dans la liste", op)
		}
		vues[op] = true
		if e := operationAgentAcceptee(op); e != nil {
			t.Errorf("%q refusée par ma propre liste : %s — %s", op, e.Code, e.Message)
		}
	}
	for _, op := range []string{operationDemarrerMoteur, operationArreterMoteur, operationBasculerPreset,
		operationChargerModele, operationDechargerModele, operationLancerOperation, operationAnnulerOperation,
		operationRendreResultat, operationPublierArtefact, operationReleverRessources, operationRejoindre, operationPartir} {
		if !vues[op] {
			t.Errorf("%q est constantée mais absente de la liste autorisée", op)
		}
	}
}

func TestAucuneCommandeShellArbitraire(t *testing.T) {
	for _, entre := range []string{
		"rm -rf /home/aidros",
		"ls; whoami",
		"echo sk-abc123 > /tmp/cle",
		"cat secrets.env | grep KEY",
		"git status && git push",
		"node n8n.js",
		"C:\\tools\\go\\bin\\go.exe build ./...",
		"agent.demarrer_moteur; rm -rf /",
		"$(reboot)",
		"`reboot`",
		"agent.partir.",
		"AGENT.PARTIR",
		"agent.suspendre_moteur",
		"executer",
	} {
		e := operationAgentAcceptee(entre)
		if e == nil {
			t.Errorf("%q est acceptée comme opération : la porte du shell arbitraire est ouverte", entre)
			continue
		}
		if e.Recu == "" || e.Attendu == "" {
			t.Errorf("le refus de %q ne nomme ni ce qu'il a reçu ni ce qu'il attend", entre)
		}
		if strings.TrimSpace(entre) == "" {
			if e.Code != codeOperationManquante {
				t.Errorf("%q refusée sous %q, attendu %q", entre, e.Code, codeOperationManquante)
			}
			continue
		}
		if strings.ContainsAny(strings.TrimSpace(entre), caracteresInterditsDansUneOperation) {
			if e.Code != codeCommandeShellRefusee {
				t.Errorf("%q refusée sous %q, la règle du shell arbitraire doit le dire", entre, e.Code)
			}
			continue
		}
		if e.Code != codeOperationInconnue {
			t.Errorf("%q refusée sous %q, attendu %q : rien dans cette chaîne n'est un caractère de shell", entre, e.Code, codeOperationInconnue)
		}
	}

	if e := operationAgentAcceptee("agent.partir "); e != nil {
		t.Errorf("un espace final doit être toléré, comme partout ailleurs dans le dépôt : %s — %s", e.Code, e.Message)
	}
	if e := operationAgentAcceptee(""); e == nil || e.Code != codeOperationManquante {
		t.Error("une opération vide doit être refusée comme manquante")
	}
}

func TestOperationAccepteeRefuseCeQuiRessembleSansEtre(t *testing.T) {
	cas := []struct {
		entre   string
		attendu string
	}{
		{"agent.partir.", codeOperationInconnue},
		{"AGENT.PARTIR", codeOperationInconnue},
		{"agent.suspendre_moteur", codeOperationInconnue},
		{"executer", codeOperationInconnue},
		{"rm -rf /", codeCommandeShellRefusee},
	}
	for _, c := range cas {
		e := operationAgentAcceptee(c.entre)
		if e == nil {
			t.Errorf("%q est acceptée", c.entre)
			continue
		}
		if e.Code != c.attendu {
			t.Errorf("%q refusée sous %q, attendu %q", c.entre, e.Code, c.attendu)
		}
		if !strings.Contains(e.Attendu, operationPartir) {
			t.Errorf("le refus de %q ne rend pas la liste des opérations admises : attendu=%q", c.entre, e.Attendu)
		}
	}
}

func TestPorteeDesOperationsRendueParLApi(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/cluster/operations?operation=rm+-+rf+/", nil)
	req.URL.RawQuery = "operation=" + strings.ReplaceAll("rm -rf /", " ", "+")
	handleClusterOperations(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("la route rend %d", rec.Code)
	}

	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("la réponse n'est pas du JSON : %v", err)
	}
	if shell, _ := rendu["shell_arbitraire"].(bool); shell {
		t.Error("la réponse dit que le shell arbitraire est accepté")
	}
	ops, ok := rendu["operations"].([]any)
	if !ok || len(ops) != 12 {
		t.Fatalf("la réponse rend %d opérations, attendu 12", len(ops))
	}
	if avis, _ := rendu["avis"].(string); !strings.Contains(avis, codeCommandeShellRefusee) {
		t.Errorf("la demande « rm -rf / » n'est pas refusée dans la réponse : avis=%v", rendu["avis"])
	}
	if acceptee, _ := rendu["operation_acceptee"].(bool); acceptee {
		t.Error("« rm -rf / » est dite acceptée")
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/cluster/operations", nil)
	req.URL.RawQuery = "operation=agent.relever_ressources"
	handleClusterOperations(rec, req)
	// json.Unmarshal FUSIONNE dans une map déjà remplie : repartir de zéro, sinon
	// l'avis de la réponse d'avant survit et le filet accuse pour une raison fausse.
	rendu = map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatal(err)
	}
	if acceptee, _ := rendu["operation_acceptee"].(bool); !acceptee {
		t.Errorf("agent.relever_ressources n'est pas acceptée : %s", rec.Body.String())
	}
	if avis, _ := rendu["avis"].(string); avis != "" {
		t.Errorf("une opération admise rend un avis : %s", avis)
	}
}

func TestRouteOperationsEnregistreeEtGardee(t *testing.T) {
	source, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("la table de routage est illisible : %v", err)
	}
	trouvable := false
	for _, l := range strings.Split(string(source), "\n") {
		if strings.Contains(l, `api("/api/cluster/operations"`) {
			trouvable = true
			if !strings.Contains(l, "handleClusterOperations") {
				t.Errorf("la route /api/cluster/operations ne pointe pas sur handleClusterOperations : %s", strings.TrimSpace(l))
			}
		}
	}
	if !trouvable {
		t.Fatal(`/api/cluster/operations n'est pas déclarée par api() : le verrou du shell arbitraire serait un symbole mort`)
	}

	handler, err := os.ReadFile("cluster_operations.go")
	if err != nil {
		t.Fatalf("le fichier des opérations est illisible : %v", err)
	}
	if !strings.Contains(string(handler), "operationAgentAcceptee(demande)") {
		t.Error("la route ne joue pas operationAgentAcceptee sur la demande : le verrou ne serait pas exercé")
	}
}
