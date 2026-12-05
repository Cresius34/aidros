package aidros

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReconnexionNoeudApresPerteDeConnexion(t *testing.T) {
	testHome(t)

	if _, e := reconnexionNoeud(); e == nil || e.Code != "noeud_jamais_appaire" {
		t.Error("se reconnecter sans être appairé doit être refusé, et le dire")
	}

	avant, err := noeudDuJour()
	if err != nil {
		t.Fatal(err)
	}
	if _, e := enregistreNoeud(roleAgent, enregistrementEnregistre); e != nil {
		t.Fatal(e.Code)
	}

	relu, e := reconnexionNoeud()
	if e != nil {
		t.Fatalf("la reconnexion d'un Agent enregistré est refusée : %s — %s", e.Code, e.Message)
	}
	if relu.NodeID != avant.NodeID {
		t.Errorf("la reconnexion a changé l'identité : %q puis %q", avant.NodeID, relu.NodeID)
	}
	if relu.DerniereVue == "" {
		t.Error("la reconnexion n'a pas daté la dernière vue")
	}

	if _, e := enregistreNoeud(roleAgent, enregistrementRevoque); e != nil {
		t.Fatal(e.Code)
	}
	if _, e := reconnexionNoeud(); e == nil || e.Code != "noeud_revoque" {
		t.Error("un Agent révoqué doit être refusé à la reconnexion : la révocation est la demande")
	} else if e.Recu == "" {
		t.Error("le refus de reconnexion ne nomme pas le nœud qu'il écarte")
	}
}

func TestSecretsHorsEvenementsEtHorsJournal(t *testing.T) {
	testHome(t)

	jeton := empreinteHasardee(16)
	if jeton == "" {
		t.Fatal("aucun jeton d'exemple : le hasard n'a rien rendu")
	}

	carte := map[string]any{
		"node_id":           empreinteHasardee(16),
		"nom_affiche":       "Cresius",
		"job_id":            "a1b2c3d4",
		"jeton":             jeton,
		"cle":               "sk-abc123",
		"authorization":     "Bearer sk-abc123",
		"token":             jeton,
		"password":          "motdepasse",
		"cle_api":           "sk-abc123",
		"idempotency_key":   "a1b2c3d4",
		"empreinte_sha256":  empreinteHasardee(32),
		"progression_pct":   40,
		"message_erreur":    "le moteur a rendu une erreur, sans clé",
		"note":              "sk-abc123",
		"chemin_du_journal": "data\\logs\\aje an.log",
		"vram_libre_mib":    3673,
	}

	relu := clusterSansSecrets(carte)
	for _, cle := range []string{"node_id", "nom_affiche", "job_id", "idempotency_key", "empreinte_sha256", "progression_pct", "message_erreur", "chemin_du_journal", "vram_libre_mib"} {
		if _, ok := relu[cle]; !ok {
			t.Errorf("%q est public ou mesure : le réducteur l'a dévoré", cle)
		}
	}
	for _, cle := range []string{"jeton", "cle", "authorization", "token", "password", "cle_api", "note"} {
		if relu[cle] != nil {
			t.Errorf("%q est un secret, il a survécu à la réduction", cle)
		}
	}

	brut, err := json.Marshal(relu)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{jeton, "sk-abc123", "motdepasse"} {
		if strings.Contains(string(brut), secret) {
			t.Errorf("un secret (%s) traverse l'événement réduit : %s", secret, brut)
		}
	}
}
