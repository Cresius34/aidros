package aidros

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Le mandataire de la surface OpenAI doit faire trois choses, et la troisième
// est un correctif de 2026-11 (403 du moteur sur un nom d'hôte qu'il ne
// connaît pas) : router /v1 vers le moteur, écarter le reste, et présenter au
// moteur un Host local. llm_oai.go est passé de Director à Rewrite le 14/12
// sous la contrainte du millésime Go 1.27 ; ce filet est la raison pour
// laquelle la migration n'est pas un simple renommage.

func TestProxyOaiRouteEtEnTetes(t *testing.T) {
	testHome(t)

	var recuHost, recuXFF, recuAuth, recuChemin string
	moteur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recuHost = r.Host
		recuXFF = r.Header.Get("X-Forwarded-For")
		recuAuth = r.Header.Get("Authorization")
		recuChemin = r.URL.Path
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	}))
	defer moteur.Close()

	u, e := url.Parse(moteur.URL)
	if e != nil {
		t.Fatal(e)
	}
	setConfig(t, "PORT="+u.Port())

	h := oaiHandler()

	req := httptest.NewRequest("POST", "http://voisine.oai.ajean.link/v1/models", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer la-cle-du-client")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("surface OpenAI refusée par le mandataire : %d %s", w.Code, w.Body.String())
	}
	if recuChemin != "/v1/models" {
		t.Errorf("chemin arrivé au moteur : %s, attendu /v1/models", recuChemin)
	}
	// Le Host présenté au moteur est celui du moteur, jamais celui du client :
	// c'est la protection DNS rebinding lue dans llm_oai.go.
	if recuHost != u.Host {
		t.Errorf("Host arrivé au moteur : %s, attendu %s — le moteur refuserait 403", recuHost, u.Host)
	}
	// La clé du client traverse telle quelle : c'est le moteur qui la valide.
	if recuAuth != "Bearer la-cle-du-client" {
		t.Errorf("Authorization modifiée par le mandataire : %q", recuAuth)
	}
	// X-Forwarded-For : posé par SetXForwarded, absent du comportement Director
	// si l'oubli se glissait dans la migration.
	if recuXFF == "" {
		t.Error("X-Forwarded-For absent : le mandataire ne dit plus au moteur qui a demandé")
	}

	// Le reste de la surface reste écarté avant le moteur.
	recuChemin = ""
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, httptest.NewRequest("GET", "http://voisine.oai.ajean.link/api/memory", nil))
	if w2.Code != http.StatusNotFound {
		t.Errorf("/api/memory : %d, attendu 404", w2.Code)
	}
	if recuChemin != "" {
		t.Errorf("/api/memory a atteint le moteur : %s", recuChemin)
	}
}

// Le moteur arrêté : la requête doit SORTIR du mandataire, et l'avis doit nommer
// le moteur. C'est la preuve du routage, la même que cherchait
// TestPontLaissePasserLesImages.
func TestProxyOaiAvisQuandLeMoteurEstAbsence(t *testing.T) {
	testHome(t)
	setConfig(t, "PORT=1")

	w := httptest.NewRecorder()
	oaiHandler().ServeHTTP(w, httptest.NewRequest("GET", "http://voisine.oai.ajean.link/v1/models", nil))

	if !strings.Contains(w.Body.String(), "injoignable") {
		t.Fatalf("le mandataire n'a pas nommé le moteur : %d %s", w.Code, w.Body.String())
	}
	if w.Code != http.StatusBadGateway {
		t.Errorf("code %d, attendu 502", w.Code)
	}
}
