package trame

import (
	"testing"
	"time"
)

func TestLAttenteParDefautEstAnnulable(t *testing.T) {
	typesDeBasePosés(t)
	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			{ID: "a", Type: "attendre", Reglages: map[string]any{"secondes": 2}},
			{ID: "s", Type: "sortie"},
		},
		[]Lien{{De: "e", Vers: "a"}, {De: "a", Vers: "s"}})
	opts := optsTest()
	opts.Endort = nil
	annule := make(chan struct{})
	opts.Annulee = func() bool {
		select {
		case <-annule:
			return true
		default:
			return false
		}
	}
	go func() {
		time.Sleep(20 * time.Millisecond)
		close(annule)
	}()
	debut := time.Now()
	x := Tisser(trame, nil, opts)
	if x.Etat != Annulee {
		t.Fatalf("l'attente par défaut doit être annulable, la passe rend %s", x.Etat)
	}
	if time.Since(debut) >= time.Second {
		t.Error("l'attente par défaut de 2 secondes n'a pas été coupée à l'annulation")
	}
	if x.Resultat != nil {
		t.Errorf("une passe annulée ne doit pas rendre de résultat, elle rend %v", x.Resultat)
	}
}

func TestLErreurAnnulationEstTraiteeSansDependreDuCallback(t *testing.T) {
	typesDeBasePosés(t)
	trame := trameSimple([]Noeud{{ID: "a", Type: "attendre", Reglages: map[string]any{"secondes": 0}}}, nil)
	opts := optsTest()
	opts.Attendre = func(time.Duration, func() bool) bool { return true }
	opts.Annulee = func() bool { return false }
	x := Tisser(trame, nil, opts)
	if x.Etat != Annulee {
		t.Fatalf("l'erreur d'attente annulee doit rendre la passe annulee, elle rend %s", x.Etat)
	}
	if len(x.Etapes) != 1 || x.Etapes[0].Etat != Annulee {
		t.Errorf("l'etape doit porter l'etat annulee, elle rend %+v", x.Etapes)
	}
	if x.Resultat != nil {
		t.Errorf("une passe annulee ne doit pas rendre de resultat, elle rend %v", x.Resultat)
	}
}

func TestLAttenteSansAnnulationResteInchangee(t *testing.T) {
	typesDeBasePosés(t)
	trame := trameSimple(
		[]Noeud{
			{ID: "e", Type: "entree"},
			{ID: "a", Type: "attendre", Reglages: map[string]any{"secondes": 0}},
			{ID: "s", Type: "sortie"},
		},
		[]Lien{{De: "e", Vers: "a"}, {De: "a", Vers: "s"}})
	opts := optsTest()
	appels := 0
	opts.Endort = func(duree time.Duration) {
		appels++
		if duree != 0 {
			t.Errorf("la durée injectée rend %v, attendu 0", duree)
		}
	}
	x := Tisser(trame, "entrée", opts)
	if x.Etat != Achevee {
		t.Fatalf("une attente sans annulation doit achever la passe, elle rend %s", x.Etat)
	}
	if appels != 1 {
		t.Errorf("Endort doit être appelé une fois, il l'a été %d fois", appels)
	}
	if x.Resultat != "entrée" {
		t.Errorf("l'attente sans annulation doit laisser passer l'entrée, elle rend %v", x.Resultat)
	}
}
