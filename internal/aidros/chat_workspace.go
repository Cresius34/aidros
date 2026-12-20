package aidros

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	workspaceEnv      = "AIDROS_WORKSPACE"
	workspaceEnvAvant = "AJEAN_WORKSPACE"
)

var (
	workspaceOnce sync.Once
	workspacePath string
)

func agentWorkspace() string {
	workspaceOnce.Do(func() {
		for _, dir := range workspaceCandidates() {
			if dir == "" {
				continue
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				continue
			}
			f, err := os.CreateTemp(dir, ".probe-*")
			if err != nil {
				continue
			}
			name := f.Name()
			f.Close()
			os.Remove(name)
			workspacePath = dir
			return
		}
		workspacePath, _ = os.Getwd()
	})
	return workspacePath
}

func workspaceCandidates() []string {
	var c []string
	for _, nom := range []string{workspaceEnv, workspaceEnvAvant} {
		if v := strings.TrimSpace(os.Getenv(nom)); v != "" {
			c = append(c, v)
		}
	}
	c = append(c, workspaceDir())
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		c = append(c, filepath.Join(home, "aidros", "workspace"))
	}
	c = append(c, filepath.Join(os.TempDir(), "ajean-workspace"))
	return c
}

func resolveSpacePath(ctx context.Context, p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return p
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(p[1:], "/")))
		}
	}
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(spaceWorkspace(ctx), filepath.FromSlash(p))
}
