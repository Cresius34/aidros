package aidros

import (
	"math"
	"testing"
	"time"
)

func TestVersEntierDeLaTrameUtiliseLaConversionStricte(t *testing.T) {
	for _, v := range []any{float64(1.5), "1.5", math.NaN(), math.Inf(1), float64(1e30)} {
		if n, ok := versEntierDeLaTrame(v); ok || n != 0 {
			t.Errorf("versEntierDeLaTrame(%v) = %d, %v ; attendu 0, false", v, n, ok)
		}
	}
	if n, ok := versEntierDeLaTrame(float64(2)); !ok || n != 2 {
		t.Errorf("un flottant entier doit rester accepté : %d, %v", n, ok)
	}
}

func TestDelaiDuNoeudNeDepassePasLaDuree(t *testing.T) {
	if d := delaiDuNoeud(map[string]any{cleNoeudDelai: float64(2)}); d != 2*time.Second {
		t.Errorf("deux secondes rend %s, attendu 2s", d)
	}
	for _, v := range []any{float64(1.5), math.NaN(), float64(1e30), nil} {
		if d := delaiDuNoeud(map[string]any{cleNoeudDelai: v}); d != 120*time.Second {
			t.Errorf("délai invalide %v rend %s, attendu le repli de 120s", v, d)
		}
	}
}
