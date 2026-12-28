package trame

import (
	"math"
	"strconv"
	"testing"
	"time"
)

func TestVersEntierRefuseLesFractionsEtLesDepassements(t *testing.T) {
	cas := []struct {
		nom       string
		valeur    any
		attendu   int
		attenduOK bool
	}{
		{"entier", 3, 3, true},
		{"flottant entier", float64(3), 3, true},
		{"flottant 32 entier", float32(3), 3, true},
		{"chaîne entière", " 3 ", 3, true},
		{"fraction", float64(3.5), 0, false},
		{"chaîne fraction", "3.5", 0, false},
		{"NaN", math.NaN(), 0, false},
		{"infini", math.Inf(1), 0, false},
		{"dépassement", float64(1e30), 0, false},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			n, ok := VersEntier(c.valeur)
			if ok != c.attenduOK || n != c.attendu {
				t.Errorf("VersEntier(%v) = %d, %v ; attendu %d, %v", c.valeur, n, ok, c.attendu, c.attenduOK)
			}
		})
	}
}

func TestDureeEnSecondesBorneLaMultiplication(t *testing.T) {
	d, ok := DureeEnSecondes(2)
	if !ok || d != 2*time.Second {
		t.Errorf("deux secondes rend %s, %v ; attendu 2s, true", d, ok)
	}
	if _, ok := DureeEnSecondes(-1); ok {
		t.Error("une durée négative doit être refusée")
	}
	if strconv.IntSize == 64 {
		maximum := int64(^uint64(0)>>1) / int64(time.Second)
		if _, ok := DureeEnSecondes(int(maximum + 1)); ok {
			t.Error("une durée au-delà de time.Duration doit être refusée")
		}
	}
}

func TestValiderTrameRefuseUnReglageEntierNonEntier(t *testing.T) {
	typesDeBasePosés(t)
	for _, v := range []any{float64(1.5), math.NaN(), "1.5", nil} {
		trame := trameSimple([]Noeud{{ID: "a", Type: "attendre", Reglages: map[string]any{"secondes": v}}}, nil)
		e := trame.ValiderTrame()
		if e == nil || e.Code != codeReglageIlleisible || e.Champ != "noeuds.reglages.secondes" {
			t.Errorf("réglage %v : refus %+v, attendu codeReglageIlleisible sur noeuds.reglages.secondes", v, e)
		}
	}
}

func TestJouerAttendreRefuseUnDelaiInvalide(t *testing.T) {
	for _, v := range []any{float64(1.5), -1, math.Inf(1)} {
		_, e := jouerAttendre(nil, map[string]any{"secondes": v}, nil)
		if e == nil || e.Code != codeReglageIlleisible {
			t.Errorf("délai %v : erreur %+v, attendu codeReglageIlleisible", v, e)
		}
	}
}
