package aidros

import (
	"context"
	"fmt"
	"os"
)

// cmdAidrosSleepTest : banc d'essai du sommeil, sur une COPIE de la mémoire
// (lancer avec AJEAN_HOME pointant sur la copie). Pas de planification, pas de
// bascule de preset : le moteur déjà chargé sert.
//
//	ajean jean-sleep-test v1|v2          fait dormir Jean et affiche le bilan
//	ajean jean-sleep-test v1|v2 --dump   affiche seulement ce que le modèle lirait
func cmdAidrosSleepTest(args []string) error {
	if len(args) == 0 || (args[0] != "v1" && args[0] != "v2") {
		return fmt.Errorf("usage : aidros jean-sleep-test v1|v2 [--dump]")
	}
	if os.Getenv("AJEAN_HOME") == "" {
		return fmt.Errorf("AJEAN_HOME doit pointer sur une copie, jamais sur la vraie mémoire")
	}
	aidrosSleepV1 = args[0] == "v1"
	if len(args) > 1 && args[1] == "--dump" {
		d, err := aidrosMemoryDump()
		if err != nil {
			return err
		}
		fmt.Println(d)
		for i, g := range aidrosFicheGroups(aidrosFiches(true)) {
			size := 0
			var ns []string
			for _, f := range g {
				size += aidrosFicheLen(f)
				ns = append(ns, f.Name)
			}
			fmt.Fprintf(os.Stderr, "[bench] groupe %d (%d car.) : %v\n", i+1, size, ns)
		}
		fmt.Fprintf(os.Stderr, "[bench] %s : %d groupe(s), %d caractères\n", args[0], aidrosSleepGroups, len([]rune(d)))
		return nil
	}
	aidrosReflect.mu.Lock()
	caps, temp := aidrosTurnCapsLocked()
	aidrosReflect.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), aidrosSleepTimeout())
	defer cancel()
	ctx = context.WithValue(ctx, aidrosReflectKey{}, true)
	sum, err := aidrosConsolidateRun(ctx, cancel, caps, temp)
	if err != nil {
		return err
	}
	fmt.Println(sum)
	return nil
}
