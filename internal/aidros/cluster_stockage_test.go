package aidros

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLesQuatreClassesDeStockageSeparees(t *testing.T) {
	testHome(t)

	inventaire := inventaireStockageCluster()
	if len(inventaire) != 4 {
		t.Fatalf("%d classes d'inventaire, attendu 4 : le cahier en nomme quatre", len(inventaire))
	}

	vues := map[string]StockageClasse{}
	chemins := map[string]string{}
	for _, c := range inventaire {
		vues[c.Classe] = c
		if autres, deja := chemins[c.Chemin]; deja {
			t.Errorf("%s et %s sont au même chemin %q : les deux classes ne sont pas séparées", autres, c.Classe, c.Chemin)
		}
		chemins[c.Chemin] = c.Classe
	}

	for _, classe := range []string{classeDonneesLocales, classeEtatCentral, classeMemoiresProjets, classeArtefacts} {
		c, ok := vues[classe]
		if !ok {
			t.Errorf("la classe %q n'est pas dans l'inventaire", classe)
			continue
		}
		if c.Chemin == "" {
			t.Errorf("%s ne nomme aucun chemin", classe)
		}
		if c.Support == "" {
			t.Errorf("%s ne nomme aucun support", classe)
		}
	}

	if v := vues[classeArtefacts]; !v.Partage {
		t.Error("les artefacts sont la classe à partager, l'inventaire les dit locaux")
	}
	if v := vues[classeArtefacts]; v.PlafondOct != int64(plafondArtefactPartage) {
		t.Errorf("le plafond des artefacts est %d, le contrat en écrit un autre", v.PlafondOct)
	}
	for _, classe := range []string{classeDonneesLocales, classeEtatCentral, classeMemoiresProjets} {
		if vues[classe].Partage {
			t.Errorf("%s est marquée partagée : seule la classe des artefacts se partage", classe)
		}
	}

	if v := vues[classeEtatCentral]; v.Support != supportBbolt {
		t.Errorf("l'état central est sur %q, « Conserve bbolt là où il est adapté » n'est pas tenu", v.Support)
	}
	if v := vues[classeMemoiresProjets]; v.Support != supportDossier {
		t.Errorf("les mémoires de projets sont sur %q, elles restent des fichiers lisibles à la main", v.Support)
	}
	if db := dbPath(); vues[classeEtatCentral].Chemin != db {
		t.Errorf("l'état central est annoncé sous %q, le magasin est %q", vues[classeEtatCentral].Chemin, db)
	}
}

func TestBboltJamaisSurUnCheminReseau(t *testing.T) {
	testHome(t)

	if e := bboltJamaisPartage(""); e == nil || e.Code != "chemin_manquant" {
		t.Error("un chemin vide doit être refusé, et le dire")
	} else if e.Recu == "" || e.Attendu == "" {
		t.Error("le refus ne nomme ni ce qu'il a reçu ni ce qu'il attend")
	}

	for _, chemin := range []string{`\\serveur\partage\bddtchat.db`, `//serveur/partage/bddtchat.db`, `\\NAS\aidros\cluster.db`} {
		e := bboltJamaisPartage(chemin)
		if e == nil {
			t.Errorf("%q est accepté comme magasin : deux machines sur ce fichier se marchent sur le verrou", chemin)
			continue
		}
		if e.Code != "bbolt_sur_chemin_reseau" {
			t.Errorf("%q refusé sous %q", chemin, e.Code)
		}
		if e.Recu != chemin {
			t.Errorf("le refus ne nomme pas le chemin en cause : recu=%q", e.Recu)
		}
	}

	local := filepath.Join(AidrosHome(), nomBase)
	if e := bboltJamaisPartage(local); e != nil {
		t.Errorf("le magasin local %q est refusé : %s — %s", local, e.Code, e.Message)
	}
}

func TestUrlDuHubRefuseCeQuiNestPasUneAdresse(t *testing.T) {
	testHome(t)

	cas := []struct {
		entre   string
		attendu string
	}{
		{"", "url_du_hub_manquante"},
		{"   ", "url_du_hub_manquante"},
		{"ftp://hub.local:18090", "protocole_du_hub_inattendu"},
		{"hub.local:18090", "protocole_du_hub_inattendu"},
		{"http://", "hote_du_hub_manquant"},
		{"http://cle:sk-abc123@hub.local:18090", "secret_dans_l_url_du_hub"},
	}
	for _, c := range cas {
		_, e := urlDuHub(c.entre)
		if e == nil {
			t.Errorf("%q est accepté comme adresse de Hub", c.entre)
			continue
		}
		if e.Code != c.attendu {
			t.Errorf("%q refusé sous %q, attendu %q : %s", c.entre, e.Code, c.attendu, e.Message)
		}
		if e.Recu == "" || e.Attendu == "" {
			t.Errorf("le refus de %q ne nomme ni ce qu'il a reçu ni ce qu'il attend", c.entre)
		}
	}

	for _, c := range []struct{ entre, voulu string }{
		{"http://hub.local:18090", "http://hub.local:18090"},
		{"https://hub.link/", "https://hub.link"},
		{"  https://hub.link  ", "https://hub.link"},
	} {
		got, e := urlDuHub(c.entre)
		if e != nil {
			t.Errorf("%q refusé : %s — %s", c.entre, e.Code, e.Message)
			continue
		}
		if got != c.voulu {
			t.Errorf("%q rendu %q, attendu %q", c.entre, got, c.voulu)
		}
	}
}

func TestRouteStockageEnregistreeEtGardee(t *testing.T) {
	source, err := os.ReadFile("web_server.go")
	if err != nil {
		t.Fatalf("la table de routage est illisible : %v", err)
	}
	trouvable := false
	for _, l := range strings.Split(string(source), "\n") {
		if strings.Contains(l, `api("/api/cluster/storage"`) {
			trouvable = true
			if !strings.Contains(l, "handleClusterStorage") {
				t.Errorf("la route /api/cluster/storage ne pointe pas sur handleClusterStorage : %s", strings.TrimSpace(l))
			}
		}
	}
	if !trouvable {
		t.Fatal(`/api/cluster/storage n'est pas déclarée par api() : l'inventaire serait du code mort`)
	}

	sourceHandler, err := os.ReadFile("cluster_stockage.go")
	if err != nil {
		t.Fatalf("le fichier du stockage est illisible : %v", err)
	}
	if !strings.Contains(string(sourceHandler), "bboltJamaisPartage(c.Chemin)") {
		t.Error(`la route ne joue pas bboltJamaisPartage sur chaque magasin : la règle du cahier serait un symbole mort, comme backup_bundle.go`)
	}
}

func TestInventaireStockageRenduParLApi(t *testing.T) {
	testHome(t)

	rec := httptest.NewRecorder()
	handleClusterStorage(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/storage", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("la route rend %d, attendu 200", rec.Code)
	}

	var rendu map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rendu); err != nil {
		t.Fatalf("la réponse n'est pas du JSON : %v", err)
	}
	lignes, ok := rendu["stockage"].([]any)
	if !ok || len(lignes) != 4 {
		t.Fatalf("la réponse rend %d classes, attendu 4 : %s", len(lignes), rec.Body.String())
	}
	if partage, ok := rendu["bbolt_partage"].(bool); !ok || partage {
		t.Error("la réponse doit dire que bbolt ne se partage pas")
	}

	brut := rec.Body.String()
	if !strings.Contains(brut, classeArtefacts) || !strings.Contains(brut, classeEtatCentral) {
		t.Errorf("une classe manque à la réponse : %s", brut)
	}
	partagees := 0
	bbolt := 0
	for _, l := range lignes {
		m, ok := l.(map[string]any)
		if !ok {
			continue
		}
		if avis, _ := m["avis"].(string); avis != "" {
			t.Errorf("%s est annoncé refusé : %s", m["classe"], avis)
		}
		if support, _ := m["support"].(string); support == supportBbolt {
			bbolt++
		}
		if partage, _ := m["partage"].(bool); partage {
			partagees++
			if classe, _ := m["classe"].(string); classe != classeArtefacts {
				t.Errorf("%s est dite partagée : seule la classe des artefacts se partage", classe)
			}
		}
	}
	if partagees != 1 {
		t.Errorf("%d classes dites partagées, attendu 1", partagees)
	}
	if bbolt != 2 {
		t.Errorf("%d classes dites sur bbolt, attendu 2 : « Conserve bbolt là où il est adapté »", bbolt)
	}
}
