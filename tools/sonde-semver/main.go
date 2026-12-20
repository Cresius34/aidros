package main

import (
	"fmt"
	"strings"

	"golang.org/x/mod/semver"
)

func ensureV(s string) string {
	s = strings.TrimSpace(s)
	if s != "" && !strings.HasPrefix(s, "v") {
		s = "v" + s
	}
	return s
}

func main() {
	latest := ensureV("v1.0.10")
	fmt.Println("la release amont la plus récente :", latest, "| semver valide =", semver.IsValid(latest))
	fmt.Println()
	for _, c := range []string{
		"0.20.1",
		"1.00",
		"1.0.0",
		"1.0.0.1",
		"1.0.0+rev0", "1.0.0+rev0 Cresius", "1.0.0.0 Cresius", "1.0.0+rev0 Cresius",
	} {
		v := ensureV(c)
		valide := semver.IsValid(v)
		dispo := semver.Compare(latest, v) > 0
		fmt.Printf("Version = %-13s -> %-16s valide=%-5v  l'amont est « disponible » = %v\n",
			c, v, valide, dispo)
	}
	fmt.Println()
	for _, c := range []string{"1.0.0 Cresius", "1.0.0.1 Cresius"} {
		v := ensureV(c)
		fmt.Printf("displayVersion = %-18s -> %-24s valide=%-5v\n", c, v, semver.IsValid(v))
	}

	sondeDizaine()
}

func sondeDizaine() {
	fmt.Println()
	fmt.Println("=== A. LA DIZAINE NUMERIQUE, forme par forme ===")
	for _, c := range []string{
		"v1.0.8", "v1.0.9", "v1.0.10", "v1.0.11",
		"v1.0.010", "v1.0.009",
		"v1.0.100", "v1.10.0", "v1.100.0",
	} {
		fmt.Printf("  %-12s valide=%-5v  Canonical=%q\n", c, semver.IsValid(c), semver.Canonical(c))
	}
	fmt.Println("  le compare-t-il dans l'ordre croissant ?")
	ordre := []string{"v1.0.8", "v1.0.9", "v1.0.10", "v1.0.11", "v1.1.0"}
	for i := 0; i+1 < len(ordre); i++ {
		fmt.Printf("    %-9s < %-9s ? %v\n", ordre[i], ordre[i+1], semver.Compare(ordre[i], ordre[i+1]) < 0)
	}

	fmt.Println()
	fmt.Println("=== B. ce que +revN devient aux yeux du comparateur ===")
	fmt.Println("    sys_update.go:185 ne compare QUE le millésime sans la metadata :")
	for _, c := range []string{"v1.0.0+rev0", "v1.0.0+rev1", "v1.0.0+rev10", "v1.0.0+rev99", "v1.0.0+rev100"} {
		fmt.Printf("  %-16s valide=%-5v  Canonical=%q\n", c, semver.IsValid(c), semver.Canonical(c))
	}
	fmt.Printf("  v1.0.0+rev1  vs v1.0.0+rev10  Compare = %d  (0 = la release d'apres est invisible)\n",
		semver.Compare("v1.0.0+rev1", "v1.0.0+rev10"))

	fmt.Println()
	fmt.Println("=== C. ce que voit la machine qui tourne, selon sa propre forme ===")
	for _, tourne := range []string{"1.0", "1.0.0"} {
		fmt.Printf("  une machine tourne %s :\n", tourne)
		for _, c := range []string{"v1.0.0", "v1.0.0+rev0", "v1.0.1", "v1.0.11", "v1.1.0"} {
			cmp := semver.Compare(c, ensureV(tourne))
			mot := "rien de propose"
			if cmp > 0 {
				mot = "MISE A JOUR proposee"
			}
			if !semver.IsValid(c) {
				mot = "ETIQUETTE REFOUSÉE"
			}
			fmt.Printf("    %-14s Compare = %-3d -> %s\n", c, cmp, mot)
		}
	}
}
