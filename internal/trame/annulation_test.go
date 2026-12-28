package trame

import (
	"testing"
	"time"
)

func TestLAttenteDuNoeudEstAnnulablePendantLeBloquant(t *testing.T) {
	typesDeBasePosés(t)
	trame := trameSimple([]Noeud{{ID: "a", Type: "attendre", Reglages: map[string]any{"secondes": 2}}}, nil)
	opts := optsTest()
	attenteCommencee := make(chan struct{})
	annule := make(chan struct{})
	liberer := make(chan struct{})
	defer close(liberer)
	opts.Endort = func(duree time.Duration) {
		close(attenteCommencee)
		select {
		case <-time.After(duree):
		case <-liberer:
		}
	}
	opts.Annulee = func() bool {
		select {
		case <-annule:
			return true
		default:
			return false
		}
	}
	go func() {
		<-attenteCommencee
		time.Sleep(20 * time.Millisecond)
		close(annule)
	}()
	debut := time.Now()
	x := Tisser(trame, nil, opts)
	if x.Etat != Annulee {
		t.Fatalf("l'annulation pendant l'attente doit couper la passe, elle rend %s : %+v", x.Etat, x.Erreur)
	}
	if time.Since(debut) >= time.Second {
		t.Errorf("l'attente bloquante de 2 secondes n'a pas ete coupee a l'annulation")
	}
	if len(x.Etapes) != 1 || x.Etapes[0].Etat != Annulee {
		t.Errorf("l'etape d'attente doit rendre l'etat annulee, elle rend %+v", x.Etapes)
	}
	if x.Resultat != nil {
		t.Errorf("une passe annulee ne doit pas rendre un resultat, elle rend %v", x.Resultat)
	}
}
