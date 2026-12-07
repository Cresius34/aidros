package aidros

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEngineHostDefautEtBascule(t *testing.T) {
	testHome(t)
	// Clé absente : c'est le défaut de backend_serve.go qui s'applique, soit toutes
	// les interfaces. Annoncer « fermé » ici serait un mensonge.
	if h := engineHost(); h != hostAllInterfaces {
		t.Fatalf("HOST absent → %q ; attendu %q", h, hostAllInterfaces)
	}
	if !lanExposed() {
		t.Fatal("HOST absent devrait compter comme exposé")
	}
	if _, err := setLANExposure(false); err != nil {
		t.Fatal(err)
	}
	if lanExposed() || ReadConfig()["HOST"] != hostLocalOnly {
		t.Fatalf("fermeture sans effet : HOST=%q", ReadConfig()["HOST"])
	}
	if _, err := setLANExposure(true); err != nil {
		t.Fatal(err)
	}
	if !lanExposed() || ReadConfig()["HOST"] != hostAllInterfaces {
		t.Fatalf("ouverture sans effet : HOST=%q", ReadConfig()["HOST"])
	}
}

// Un build portable neuf n'a pas de clé HOST : son moteur écoute en boucle
// locale (normalizeParallelConfig écrit HOST=127.0.0.1 à chaque écriture de la
// configuration). L'annoncer « exposé au réseau » serait un mensonge.
func TestEngineHostDefautDuPortable(t *testing.T) {
	testHome(t)
	avant := BuildFlavor
	BuildFlavor = "embedding-test"
	t.Cleanup(func() { BuildFlavor = avant })
	if h := engineHost(); h != hostLocalOnly {
		t.Fatalf("portable neuf, HOST absent → %q ; attendu %q", h, hostLocalOnly)
	}
	if lanExposed() {
		t.Fatal("un portable neuf compte comme exposé alors que son moteur est en boucle locale")
	}
	if _, err := setLANExposure(true); err != nil {
		t.Fatal(err)
	}
	if !lanExposed() || engineHost() != hostAllInterfaces {
		t.Fatalf("ouverture sans effet sur le portable : %q", engineHost())
	}
}

// « localhost » écrit à la main vaut boucle locale, au même titre que 127.0.0.1.
func TestLanExposedReconnaitLocalhost(t *testing.T) {
	testHome(t)
	for _, h := range []string{"127.0.0.1", "localhost", "::1", "LOCALHOST"} {
		if err := SetConfigKey("HOST", h); err != nil {
			t.Fatal(err)
		}
		if lanExposed() {
			t.Errorf("HOST=%q compté comme exposé", h)
		}
	}
	for _, h := range []string{"0.0.0.0", "192.168.1.25", "::"} {
		if err := SetConfigKey("HOST", h); err != nil {
			t.Fatal(err)
		}
		if !lanExposed() {
			t.Errorf("HOST=%q compté comme fermé", h)
		}
	}
}

// Une machine volontairement fermée ne doit pas se rouvrir toute seule parce
// qu'on bascule sur un preset écrit avant que HOST existe.
func TestHostSurvitAuChangementDePreset(t *testing.T) {
	testHome(t)
	if _, err := setLANExposure(false); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "vieux.env")
	if err := os.WriteFile(p, []byte("MODEL=\"x.gguf\"\nCTX=4096\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := applyPresetFile(p); err != nil {
		t.Fatal(err)
	}
	if ReadConfig()["HOST"] != hostLocalOnly {
		t.Fatalf("HOST perdu à la bascule : %q", ReadConfig()["HOST"])
	}
	// Mais un preset qui revendique HOST garde le dernier mot.
	if err := os.WriteFile(p, []byte("MODEL=\"x.gguf\"\nHOST=\"0.0.0.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := applyPresetFile(p); err != nil {
		t.Fatal(err)
	}
	if ReadConfig()["HOST"] != hostAllInterfaces {
		t.Fatalf("le preset n'a pas pu imposer HOST : %q", ReadConfig()["HOST"])
	}
}

func TestHandleNetwork(t *testing.T) {
	testHome(t)
	rr := httptest.NewRecorder()
	handleNetwork(rr, httptest.NewRequest("POST", "/api/network", strings.NewReader(`{"exposed":false}`)))
	if rr.Code != 200 {
		t.Fatalf("HTTP %d : %s", rr.Code, rr.Body)
	}
	var out struct {
		OK     bool      `json:"ok"`
		Status netStatus `json:"status"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || out.Status.Exposed || out.Status.Host != hostLocalOnly {
		t.Fatalf("état inattendu : %+v", out.Status)
	}
	if out.Status.Port == 0 || !strings.Contains(out.Status.URL, "/v1") {
		t.Fatalf("endpoint mal formé : %+v", out.Status)
	}

	// Le 7/12/2026, mesuré sur le poste de service : la carte API donnait
	// http://192.168.1.71:18080/v1 pendant que le moteur tenait 127.0.0.1:18080.
	// L'adresse annoncée ne répondait pas — le Go rendait localIP() sans jamais
	// lire engineHost(). Un moteur calé sur la boucle locale doit être annoncé
	// SUR LA BOUCLE LOCALE, sinon l'humain colle une adresse qui refuse la
	// connexion et le seul diagnostic possible est un netstat.
	if !strings.Contains(out.Status.URL, "http://"+hostLocalOnly+":") {
		t.Errorf("moteur éteint sur le réseau et endpoint qui annonce une adresse réseau : %s — cette adresse refuse la connexion, le moteur n'écoute qu'ici", out.Status.URL)
	}

	// Et l'inverse : allumé, l'adresse ne doit plus être la boucle locale.
	if _, err := setLANExposure(true); err != nil {
		t.Fatal(err)
	}
	if st := networkStatus(); !st.Exposed || strings.Contains(st.URL, "http://"+hostLocalOnly+":") {
		t.Errorf("moteur exposé sur le réseau et endpoint qui annonce encore la boucle locale : %+v", st)
	}
	if _, err := setLANExposure(false); err != nil {
		t.Fatal(err)
	}
}
