package aidros

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

func scriptsPathIn(root, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("nom de script vide")
	}
	if strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`) {
		return "", fmt.Errorf("nom de script invalide (commence par un séparateur) : %s", name)
	}
	if i := strings.IndexAny(name, "\"'`$;&|<>*?\\\n\r"); i >= 0 {
		return "", fmt.Errorf("nom de script invalide (caractère interdit %q) : %s", name[i:i+1], name)
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("nom de script invalide (pas de chemin absolu ni de ../) : %s", name)
	}
	full := filepath.Join(root, clean)
	if !underDir(full, root) {
		return "", fmt.Errorf("nom de script hors du dossier scripts : %s", name)
	}
	return full, nil
}

func scriptExistsIn(root, name string) error {
	full, err := scriptsPathIn(root, name)
	if err != nil {
		return err
	}
	fi, err := os.Stat(full)
	if err != nil {
		return fmt.Errorf("script introuvable : %s", name)
	}
	if fi.IsDir() {
		return fmt.Errorf("%s est un dossier, pas un script", name)
	}
	return nil
}

func listScripts() ([]scriptInfo, error) { return listScriptsIn(scriptsDir()) }

func listScriptsIn(root string) ([]scriptInfo, error) {
	var out []scriptInfo
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return nil
		}
		size := int64(0)
		if fi, ferr := d.Info(); ferr == nil {
			size = fi.Size()
		}
		out = append(out, scriptInfo{Name: filepath.ToSlash(rel), Size: size})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, err
}

type scriptInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

func toolOnlyDirs() []string { return []string{memoryDir(), aidrosDir(), appsDir()} }

func toolOnlyLabel() string {
	return "l'outil memory (ou, en mode Jean, l'outil jean) ou, pour les apps, l'outil app"
}

func guardToolOnlyPath(path string) string {
	for _, d := range toolOnlyDirs() {
		if underDir(path, d) {
			return fmt.Sprintf("[refusé] pas d'accès direct au dossier %s. Utilise %s.", d, toolOnlyLabel())
		}
	}
	return ""
}

func guardToolOnlyCommand(command string) string {
	lc := strings.ToLower(command)
	for _, d := range toolOnlyDirs() {
		if strings.Contains(lc, strings.ToLower(normPath(d))) {
			return fmt.Sprintf("[refusé] pas d'accès direct au dossier %s via le shell. Utilise %s.", d, toolOnlyLabel())
		}
	}
	return ""
}

func underDir(path, dir string) bool {
	a := normPath(path)
	b := normPath(dir)
	if a == b {
		return true
	}
	return strings.HasPrefix(a, b+string(filepath.Separator))
}

func normPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}
