package aidros

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const scriptTaskTimeout = 10 * time.Minute

var scriptRunning = struct {
	mu     sync.Mutex
	cancel map[string]context.CancelFunc
	name   map[string]string
}{cancel: map[string]context.CancelFunc{}, name: map[string]string{}}

func scriptRunBegin(id, name string, cancel context.CancelFunc) {
	scriptRunning.mu.Lock()
	scriptRunning.cancel[id] = cancel
	scriptRunning.name[id] = name
	scriptRunning.mu.Unlock()
}

func scriptRunEnd(id string) {
	scriptRunning.mu.Lock()
	delete(scriptRunning.cancel, id)
	delete(scriptRunning.name, id)
	scriptRunning.mu.Unlock()
}

func scriptRunningAny() (string, string) {
	scriptRunning.mu.Lock()
	defer scriptRunning.mu.Unlock()
	for id, n := range scriptRunning.name {
		return id, n
	}
	return "", ""
}

func scriptRunStop(id string) bool {
	scriptRunning.mu.Lock()
	c := scriptRunning.cancel[id]
	scriptRunning.mu.Unlock()
	if c != nil {
		c()
		return true
	}
	return false
}

func runScriptTask(t Task) {
	start := time.Now()

	name := strings.TrimSpace(t.Script)
	if name == "" {
		recordTaskEnd(t.ID, start, "", fmt.Errorf("aucun script associé à la tâche"))
		return
	}
	full, err := scriptsPathIn(scriptsDirFor(t.Aidros), name)
	if err != nil {
		recordTaskEnd(t.ID, start, "", err)
		return
	}
	if _, err := os.Stat(full); err != nil {
		recordTaskEnd(t.ID, start, "", fmt.Errorf("script introuvable : %s", name))
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), scriptTaskTimeout)
	defer cancel()
	if t.Aidros {
		ctx = withAidrosSpace(ctx)
	}
	scriptRunBegin(t.ID, t.Name, cancel)
	defer scriptRunEnd(t.ID)

	out := runShell(ctx, scriptRunCommand(full), int(scriptTaskTimeout/time.Second))
	switch {
	case ctx.Err() == context.Canceled:
		recordTaskEnd(t.ID, start, "", context.Canceled)
	case strings.HasPrefix(out, "exit: 0"):
		recordTaskEnd(t.ID, start, out, nil)
	default:
		recordTaskEnd(t.ID, start, "", fmt.Errorf("%s", out))
	}
}

func scriptRunCommand(path string) string {
	q := `"` + path + `"`
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(path), ".ps1") {
		return `powershell -NoProfile -ExecutionPolicy Bypass -File ` + q
	}
	return q
}
