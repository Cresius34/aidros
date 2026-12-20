package aidros

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

type aidrosPaths struct {
	Home      string `json:"home"`
	Database  string `json:"database"`
	Exe       string `json:"exe"`
	Installed string `json:"installed"`
	Workspace string `json:"workspace"`
	Scripts   string `json:"scripts"`
	Memory    string `json:"memory"`
	Presets   string `json:"presets"`
	Models    string `json:"models"`
	Backends  string `json:"backends"`
}

const (
	nomProduit      = "aidros"
	nomVieuxProduit = "ajean"
)

func exeName(nom string) string {
	if runtime.GOOS == "windows" {
		return nom + ".exe"
	}
	return nom
}

func installedExePath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(binDir(), exeName(nomProduit))
	}
	return "/usr/local/bin/" + nomProduit
}

func aliasAvecCote(canonique string) string {
	return filepath.Join(filepath.Dir(canonique), exeName(nomVieuxProduit))
}

func currentPaths() aidrosPaths {
	exe, _ := os.Executable()
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return aidrosPaths{
		Home:      AidrosHome(),
		Database:  dbPath(),
		Exe:       exe,
		Installed: installedExePath(),
		Workspace: agentWorkspace(),
		Scripts:   scriptsDir(),
		Memory:    memoryDir(),
		Presets:   presetsDir(),
		Models:    modelsDir(),
		Backends:  backendsDir(),
	}
}

func cmdWhere(args []string) error {
	p := currentPaths()
	fmt.Printf("Emplacements Aidros\n\n")
	for _, row := range [][2]string{
		{"données (AJEAN_HOME)", p.Home},
		{"base", p.Database},
		{"binaire en cours", p.Exe},
		{"binaire installé", p.Installed},
		{"travail de l'agent", p.Workspace},
		{"scripts", p.Scripts},
		{"mémoire", p.Memory},
		{"presets", p.Presets},
		{"modèles", p.Models},
		{"backends", p.Backends},
	} {
		fmt.Printf("  %-20s %s\n", row[0], row[1])
	}
	if p.Exe != p.Installed {
		fmt.Printf("\n%s tu exécutes une copie qui n'est PAS le binaire installé.\n", dim("[info]"))
		fmt.Printf("  Les mises à jour depuis l'application ne modifient que la copie lancée.\n")
	}
	return nil
}

func handlePaths(w http.ResponseWriter, r *http.Request) {
	sendJSON(w, 200, currentPaths())
}
