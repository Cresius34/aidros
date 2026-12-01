package aidros

import (
	"strings"
	"testing"
)

// La table des noms de puces etait fausse sur trois lignes, mesuree contre la
// table des cibles AMD de LLVM (AMDGPUUsage) et la table gpu-specs de ROCm :
// gfx1030 est la puce de la RX 6900 XT (RDNA2), elle s'affichait « RX 7000 » ;
// gfx1103/1150/1151/1152 sont des puces integrees (APU), elles s'affichaient
// « RX 7000 » et « RX 9000 », des cartes de bureau. Un nom de carte qu'on
// invente vaut un nom faux : chaque valeur attendue ici est publiee par l'une
// des deux tables, ou est le nom de la FAMILLE quand LLVM rend TBA.
func TestStrataArchNamesSontDesNomsSources(t *testing.T) {
	attendus := map[string]string{
		"gfx1030": "Radeon RX 6800 / 6900",
		"gfx1031": "Radeon RX 6700 XT",
		"gfx1032": "Radeon RX 6000",
		"gfx1033": "Radeon Graphics (RDNA2)",
		"gfx1034": "Radeon RX 6000",
		"gfx1035": "Radeon Graphics (RDNA2)",
		"gfx1036": "Radeon Graphics (RDNA2)",
		"gfx1100": "Radeon RX 7900",
		"gfx1101": "Radeon RX 7800",
		"gfx1102": "Radeon RX 7600",
		"gfx1103": "Radeon Graphics (RDNA3)",
		"gfx1150": "Radeon 890M",
		"gfx1151": "Radeon 8060S",
		"gfx1152": "Radeon 860M",
		"gfx1200": "Radeon RX 9060",
		"gfx1201": "Radeon RX 9000",
	}
	for arch, want := range attendus {
		if got := strataArchNames[arch]; got != want {
			t.Errorf("%s rend %q, attendu %q (table des cibles AMDGPUUsage de LLVM)", arch, got, want)
		}
	}
	// Le nom d'une puce integree ne doit jamais pretendre etre une carte RX de
	// bureau : c'est ce que la jauge affichait sur un APU.
	for _, arch := range []string{"gfx1033", "gfx1035", "gfx1036", "gfx1103", "gfx1150", "gfx1151", "gfx1152"} {
		if n := strataArchNames[arch]; strings.Contains(n, "RX 7000") || strings.Contains(n, "RX 9000") {
			t.Errorf("%s = %q : puce integree (APU selon LLVM), pas une RX de bureau", arch, n)
		}
	}
	// RDNA2 = RX 6000. Ecrire « RX 7000 » la, c'est ce qui faisait lire a Bekka
	// « Radeon RX 7000 » pour sa 6900 XT.
	for _, arch := range []string{"gfx1030", "gfx1031", "gfx1032", "gfx1034"} {
		if n := strataArchNames[arch]; strings.Contains(n, "RX 7000") {
			t.Errorf("%s = %q : RDNA2 = famille RX 6000, RX 7000 est RDNA3", arch, n)
		}
	}
}

// Le chemin rejoue, pas seulement la table : strata-device annonce « gfx1030 »
// nu quand il ne connait pas le nom commercial, et c'est la table qui nomme la
// carte dans la jauge.
func TestParseStrataDevicesNommeLaPuceRDNA2(t *testing.T) {
	devs := parseStrataDevices("device 0: gfx1030\n  arch gfx1030, 16.0 GiB, wave32\n")
	if len(devs) != 1 {
		t.Fatalf("1 device attendu, got %d (%+v)", len(devs), devs)
	}
	if n, _ := devs[0]["name"].(string); n != "Radeon RX 6800 / 6900" {
		t.Errorf("name = %q, attendu le nom RDNA2 publie pour gfx1030", n)
	}
	if n, _ := devs[0]["total_mib"].(int); n != 16384 {
		t.Errorf("total_mib = %v, attendu 16384", devs[0]["total_mib"])
	}
}
