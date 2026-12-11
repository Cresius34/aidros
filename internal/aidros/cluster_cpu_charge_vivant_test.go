//go:build windows || linux

package aidros

import (
	"strings"
	"testing"
	"time"
)

// cluster_cpu_charge_vivant_test.go — la voie de charge, jouée sur la machine
// qui la possède. Contrainte « windows || linux » : la fonction mesurée est
// compilée sous unix (darwin inclus), mais macOS n'a ni /proc/stat ni
// GetSystemTimes — la voie y est absente par construction. Sans cette contrainte
// le filet y rougirait pour une raison sans rapport avec la mesure, comme le
// 2/12 où le garde d'un paquet faisait rougir la branche Linux d'à côté.

// TestLaChargeDeCetteMachineSeMesure : filet VIVANT sur la voie de charge. Le
// filet d'identité appelle cpuDuNoeud UNE fois, donc la charge y est absente par
// construction (le premier relevé d'un process n'a pas de passé) : il ne prouverait
// rien sur GetSystemTimes ni sur /proc/stat. Ici la voie se joue par deux lectures
// réelles, espacées.
//
// Trois tentatives : un autre test de ce paquet a pu consommer la première
// lecture, et les tests ne se jouent pas dans un ordre garanti.
func TestLaChargeDeCetteMachineSeMesure(t *testing.T) {
	var rendue *int
	for essai := 0; essai < 3 && rendue == nil; essai++ {
		if essai > 0 {
			time.Sleep(250 * time.Millisecond)
		}
		rendue = chargeProcesseurDuSysteme()
	}
	if rendue == nil {
		t.Fatalf("la voie de charge %q n'a rien rendu sur cette machine apres trois lectures espacees : la mesure ne mord pas ici", voieDuReleveDeCharge())
	}
	if *rendue < 0 || *rendue > 100 {
		t.Errorf("charge mesuree = %d, hors de 0..100", *rendue)
	}

	// La mesure rendue doit NOMMER sa voie jusque dans le contrat : sans cette
	// lecture, une voieDuReleveDeCharge qui rend une chaîne vide passerait inaperçue
	// — avecSaCharge ne soude alors rien, et l'écran perdrait le fournisseur de la
	// charge sans que personne le voie (la regle des cartes du 10/12).
	var avecCharge *CPUResource
	for essai := 0; essai < 3 && avecCharge == nil; essai++ {
		if essai > 0 {
			time.Sleep(250 * time.Millisecond)
		}
		lu := cpuDuNoeud("machette-charge")
		if lu != nil && lu.ChargePct != nil {
			avecCharge = lu
		}
	}
	if avecCharge == nil {
		t.Fatalf("cpuDuNoeud ne rend pas la charge qu'il vient de mesurer : la seconde lecture ne traverse pas jusqu'au contrat")
	}
	if !strings.Contains(avecCharge.Fournisseur, voieDuReleveDeCharge()) {
		t.Errorf("la charge mesuree ne nomme pas sa voie : fournisseur %q, voie %q",
			avecCharge.Fournisseur, voieDuReleveDeCharge())
	}

	t.Logf("charge du processeur mesuree sur cette machine : %d %% par %q", *rendue, voieDuReleveDeCharge())
}
