package aidros

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func lcJobLogPath() string {
	_, lire := journalMoteurSous(aidrosEngineLogNom, ajeanEngineLogAvant)
	return lire
}

func lcJobLogEcrire() string {
	ecrire, _ := journalMoteurSous(aidrosEngineLogNom, ajeanEngineLogAvant)
	return ecrire
}

type lcPersisted struct {
	Action    string `json:"action"`
	Phase     string `json:"phase"`
	Running   bool   `json:"running"`
	Err       string `json:"error"`
	StartedAt int64  `json:"started_at"`
	EndedAt   int64  `json:"ended_at"`
}

var (
	lcLastSave    time.Time
	lcRestoreOnce sync.Once
)

func lcSave(force bool) {
	if lcCur == nil {
		return
	}
	if !force && time.Since(lcLastSave) < 2*time.Second {
		return
	}
	lcLastSave = time.Now()
	b, err := json.Marshal(lcPersisted{
		Action: lcCur.Action, Phase: lcCur.Phase,
		Running: lcCur.Running, Err: lcCur.Err,
		StartedAt: lcCur.StartedAt, EndedAt: lcCur.EndedAt,
	})
	if err == nil {
		_ = putBytes(bkState, "engine_job", b)
	}
}

func lcSaveLine(line string) {
	f, err := os.OpenFile(lcJobLogEcrire(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line + "\n")
	_ = f.Close()
}

func lcResetLog() {
	for _, p := range journalMoteurDesDeuxNoms(aidrosEngineLogNom, ajeanEngineLogAvant) {
		_ = os.Remove(p)
	}
}

func lcDismiss() bool {
	lcMu.Lock()
	defer lcMu.Unlock()
	if lcCur == nil {
		return true
	}
	if lcCur.Running {
		return false
	}
	lcCur = nil
	_ = putBytes(bkState, "engine_job", nil)
	lcResetLog()
	return true
}

func lcRestore() {
	_ = putBytes(bkState, "build_job", nil)
	_ = os.Remove(filepath.Join(AidrosHome(), "ajean-build.log"))

	var p lcPersisted
	if !getJSON(bkState, "engine_job", &p) || p.Action == "" {
		return
	}
	j := &lcJob{
		Action: p.Action, Phase: p.Phase,
		Running: false, Err: p.Err,
		StartedAt: p.StartedAt, EndedAt: p.EndedAt,
	}
	if p.Running {
		j.Err = "interrompu : Aidros a redémarré pendant l'installation du moteur"
		j.Phase = "interrompu"
		j.EndedAt = time.Now().Unix()
	}
	if logb, err := os.ReadFile(lcJobLogPath()); err == nil {
		lines := strings.Split(strings.TrimRight(string(logb), "\n"), "\n")
		if len(lines) == 1 && lines[0] == "" {
			lines = nil
		}
		if len(lines) > lcMaxLines {
			j.base = len(lines) - lcMaxLines
			lines = lines[j.base:]
		}
		j.lines = lines
	}
	if p.Running {
		j.lines = append(j.lines, "✗ interrompu : Aidros a redémarré (l'installation ne survit pas au redémarrage)")
	}
	lcMu.Lock()
	if lcCur == nil {
		lcCur = j
	}
	lcMu.Unlock()
}
