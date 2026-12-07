package aidros

// L'adresse que la carte du Pont propose à l'humain.
//
// Le défaut, vu sur la capture de l'humain le 7/12 : la carte affiche
// « http://127.0.0.1:18190/v1 » sous « adresse à coller chez l'autre Aidros ».
// Or l'autre machine ne peut pas joindre 127.0.0.1 : c'est SA propre boucle
// locale. La route, elle, rend bien les deux adresses — mesuré sur l'instance
// en service : {"urls":["http://127.0.0.1:18190/v1","http://192.168.1.71:18190/v1"]}.
// Le Go les ordonne « locale d'abord » (parallel_bridge.go:689), et le JS
// prenait urls[0]. Ce filet garde le geste du JS, pas l'ordre du Go : l'ordre
// local-d'abord sert aussi au refus « une instance ne se parle pas à elle-même »
// (parallel_bridge.go:430) et à l'affichage console, qui parcourent la liste.

import (
	"regexp"
	"strings"
	"testing"
)

func TestLAdresseDuPontEstCelleDeLaMachine(t *testing.T) {
	vue := sourceJs(t, "13b-bridge.js")

	if !strings.Contains(vue, "function adresseLocale(") {
		t.Fatal("adresseLocale n'est plus définie dans le JS du Pont : la carte n'a plus de quoi reconnaître une adresse locale")
	}

	corps := corpsFonction(t, vue, "function adresseLocale(")
	for _, motif := range []string{"127.", "localhost", "::1"} {
		if !strings.Contains(corps, motif) {
			t.Errorf("adresseLocale ne nomme pas %q : cette adresse reste locale, la carte l'afficherait comme joignable par la machine voisine", motif)
		}
	}

	ligne := regexp.MustCompile(`(?m)^\s*url\.value\s*=.*$`).FindString(vue)
	if ligne == "" {
		t.Fatal("le JS du Pont n'affecte plus #bridge-url : la carte afficherait une adresse vide")
	}
	if !strings.Contains(ligne, "adresseLocale") {
		t.Errorf("la carte prend l'adresse sans écarter la locale : %s — un voisin qui colle 127.0.0.1 se parle à lui-même", strings.TrimSpace(ligne))
	}

	if n := strings.Count(vue, "d.urls[0]"); n > 1 {
		t.Errorf("d.urls[0] employé %d fois : le repli sur la locale ne doit rester que le dernier recours, jamais le premier choix", n)
	}
	if !strings.Contains(vue, "|| adresses[0] || ''") {
		t.Error("le repli « une seule adresse, locale » a disparu : une machine sans adresse réseau verrait une case vide au lieu de son adresse de bouclage")
	}
}
