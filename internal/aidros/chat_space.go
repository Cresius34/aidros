package aidros

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

type aidrosSpaceKey struct{}

func withAidrosSpace(ctx context.Context) context.Context {
	return context.WithValue(ctx, aidrosSpaceKey{}, true)
}

func isAidrosSpace(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(aidrosSpaceKey{}).(bool)
	return v
}

const (
	aidrosWSNom    = "aidros-workspace"
	jeanWSNomAvant = "jean-workspace"
)

func dossierTravailMode() string {
	ws := agentWorkspace()
	if ws == "" {
		return ""
	}
	return filepath.Dir(ws)
}

func aidrosWorkspace() string {
	parent := dossierTravailMode()
	if parent == "" {
		return ""
	}
	nouveau := filepath.Join(parent, aidrosWSNom)
	if !isDir(nouveau) {
		if ancien := filepath.Join(parent, jeanWSNomAvant); isDir(ancien) {
			return ancien
		}
	}
	return nouveau
}

const (
	aidrosScriptsNom    = "aidros-scripts"
	jeanScriptsNomAvant = "jean-scripts"
)

func aidrosScriptsDir() string {
	nouveau := filepath.Join(AidrosHome(), aidrosScriptsNom)
	if !isDir(nouveau) {
		if ancien := filepath.Join(AidrosHome(), jeanScriptsNomAvant); isDir(ancien) {
			return ancien
		}
	}
	return nouveau
}

func spaceWorkspace(ctx context.Context) string {
	if isAidrosSpace(ctx) {
		return aidrosWorkspace()
	}
	return agentWorkspace()
}

func scriptsDirFor(jean bool) string {
	if jean {
		return aidrosScriptsDir()
	}
	return scriptsDir()
}

func otherSpaceDirs(ctx context.Context) []string {
	if isAidrosSpace(ctx) {
		return []string{agentWorkspace(), scriptsDir()}
	}
	return []string{aidrosWorkspace(), aidrosScriptsDir()}
}

func spaceExempt(path string) bool {
	return underDir(path, filepath.Join(agentWorkspace(), "uploads"))
}

func spaceRefusal(ctx context.Context, d string) string {
	if isAidrosSpace(ctx) {
		return fmt.Sprintf("[refusé] %s appartient aux projets Aidros, pas à ce mode. Travaille dans ton propre espace (%s, scripts dans %s).", d, aidrosWorkspace(), aidrosScriptsDir())
	}
	return fmt.Sprintf("[refusé] %s appartient au mode %s, pas à ce projet.", d, nomDeLAssistant)
}

func guardSpacePath(ctx context.Context, path string) string {
	if spaceExempt(path) {
		return ""
	}
	for _, d := range otherSpaceDirs(ctx) {
		if d != "" && underDir(path, d) {
			return spaceRefusal(ctx, d)
		}
	}
	return ""
}

func guardSpaceCommand(ctx context.Context, command string) string {
	lc := strings.ToLower(command)
	if isAidrosSpace(ctx) && hasParentRef(command) {
		return fmt.Sprintf("[refusé] pas de « .. » dans tes commandes : utilise des chemins absolus dans ton espace (%s, scripts dans %s).", aidrosWorkspace(), aidrosScriptsDir())
	}
	up := strings.ToLower(normPath(filepath.Join(agentWorkspace(), "uploads")))
	for _, d := range otherSpaceDirs(ctx) {
		if d == "" {
			continue
		}
		nd := strings.ToLower(normPath(d))
		if strings.Contains(strings.ReplaceAll(lc, up, ""), nd) {
			return spaceRefusal(ctx, d)
		}
	}
	return ""
}

func hasParentRef(command string) bool {
	f := func(r rune) bool {
		return r == '/' || r == '\\' || r == ' ' || r == '\t' || r == '\n' || r == '"' || r == '\'' || r == ';' || r == '&' || r == '|' || r == '=' || r == '(' || r == ')' || r == '<' || r == '>'
	}
	for _, seg := range strings.FieldsFunc(command, f) {
		if seg == ".." {
			return true
		}
	}
	return false
}
