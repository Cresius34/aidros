package aidros

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Après un redémarrage, une mémoire modifiée depuis la dernière consolidation
// doit suffire à la programmer, sans échange avec Jean.
func TestAidrosConsolidateArmAtStart(t *testing.T) {
	testHome(t)
	_ = os.MkdirAll(aidrosDir(), 0o700)
	stop := func() {
		aidrosReflect.mu.Lock()
		if aidrosConsolidateTimer.t != nil {
			aidrosConsolidateTimer.t.Stop()
			aidrosConsolidateTimer.t = nil
		}
		aidrosReflect.mu.Unlock()
	}
	defer stop()
	stop()

	// Rien de modifié : rien de programmé.
	aidrosMarkConsolidated()
	aidrosConsolidateArmAtStart()
	if aidrosConsolidateTimer.t != nil {
		t.Fatal("consolidation programmée alors que la mémoire n'a pas bougé")
	}

	// Profil modifié après la dernière consolidation : programmée.
	p := filepath.Join(aidrosDir(), aidrosProfileFile)
	if err := os.WriteFile(p, []byte("- aime le thé\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	_ = os.Chtimes(p, later, later)
	aidrosConsolidateArmAtStart()
	if aidrosConsolidateTimer.t == nil {
		t.Fatal("consolidation non programmée après un redémarrage")
	}
}

// Sans tour Jean depuis le démarrage, la consolidation garde les outils de Jean.
func TestAidrosTurnCapsDefault(t *testing.T) {
	aidrosReflect.mu.Lock()
	saved, savedT := aidrosReflect.caps, aidrosReflect.temp
	aidrosReflect.caps, aidrosReflect.temp = Caps{}, 0
	caps, temp := aidrosTurnCapsLocked()
	aidrosReflect.caps, aidrosReflect.temp = saved, savedT
	aidrosReflect.mu.Unlock()
	if !caps.Aidros || caps.Mem != MemOff || temp != 0.7 {
		t.Fatalf("réglages par défaut inattendus : jean=%v mem=%v temp=%v", caps.Aidros, caps.Mem, temp)
	}
}
