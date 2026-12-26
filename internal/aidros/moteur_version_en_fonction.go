package aidros

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type processusMoteurLu struct {
	PID       int    `json:"pid"`
	ParentPID int    `json:"parent"`
	Chemin    string `json:"path"`
}

func portDuPresetMoteur(c map[string]string) int {
	if port, err := strconv.Atoi(strings.TrimSpace(c["PORT"])); err == nil && port > 0 {
		return port
	}
	return LLMPort()
}

func versionMoteurEnFonction(port int) (string, string, string) {
	if port <= 0 {
		return "", "", ""
	}
	pid, _ := pidOnPort(port)
	if pid <= 0 {
		return "", "", ""
	}
	return versionDuProcessusMoteur(pid, processusMoteurDuPoste())
}

func processusMoteurDuPoste() []processusMoteurLu {
	if runtime.GOOS == "windows" {
		return processusMoteurWindows()
	}
	return processusMoteurUnix()
}

func processusMoteurWindows() []processusMoteurLu {
	script := `$rows = Get-CimInstance Win32_Process | ForEach-Object { [pscustomobject]@{ pid = [int]$_.ProcessId; parent = [int]$_.ParentProcessId; path = [string]$_.ExecutablePath } }; ConvertTo-Json -InputObject @($rows) -Compress`
	out, err := hideCmd(exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)).Output()
	if err != nil {
		return nil
	}
	var rows []processusMoteurLu
	if err := json.Unmarshal(out, &rows); err == nil {
		return rows
	}
	var row processusMoteurLu
	if err := json.Unmarshal(out, &row); err == nil {
		return []processusMoteurLu{row}
	}
	return nil
}

func processusMoteurUnix() []processusMoteurLu {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	rows := make([]processusMoteurLu, 0, len(entries))
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		base := filepath.Join("/proc", entry.Name())
		stat, err := os.ReadFile(filepath.Join(base, "stat"))
		if err != nil {
			continue
		}
		closeParen := strings.LastIndexByte(string(stat), ')')
		if closeParen < 0 {
			continue
		}
		fields := strings.Fields(string(stat)[closeParen+1:])
		if len(fields) < 2 {
			continue
		}
		parent, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		chemin, _ := os.Readlink(filepath.Join(base, "exe"))
		rows = append(rows, processusMoteurLu{
			PID:       pid,
			ParentPID: parent,
			Chemin:    chemin,
		})
	}
	return rows
}

func versionDuProcessusMoteur(root int, rows []processusMoteurLu) (string, string, string) {
	if root <= 0 {
		return "", "", ""
	}
	if len(rows) == 0 {
		return "", "", "processus du poste illisibles : version du moteur en fonctionnement indéterminée"
	}
	descendants := map[int]bool{root: true}
	for changed := true; changed; {
		changed = false
		for _, p := range rows {
			if descendants[p.ParentPID] && !descendants[p.PID] {
				descendants[p.PID] = true
				changed = true
			}
		}
	}
	seen := map[string]bool{}
	chemins := []string{}
	for _, p := range rows {
		if !descendants[p.PID] || !estExecutableMoteurStrata(p.Chemin) || seen[p.Chemin] {
			continue
		}
		seen[p.Chemin] = true
		chemins = append(chemins, p.Chemin)
	}
	if len(chemins) == 0 {
		return "", "", "aucun exécutable Strata identifiable dans l'arborescence du port : version du moteur en fonctionnement indéterminée"
	}
	if len(chemins) > 1 {
		return "", chemins[0], "plusieurs exécutables Strata sont rattachés au port ; la version en fonctionnement est ambiguë"
	}
	chemin := chemins[0]
	meta, err := strataReadConfig(filepath.Join(filepath.Dir(chemin), "BUILD.json"))
	if err != nil {
		return "", chemin, "BUILD.json absent ou illisible à côté du moteur en fonctionnement"
	}
	version := fmt.Sprint(meta["version"])
	if version == "" || version == "<nil>" {
		return "", chemin, "BUILD.json sans version pour le moteur en fonctionnement"
	}
	return version, chemin, ""
}

func estExecutableMoteurStrata(chemin string) bool {
	nom := strings.ToLower(filepath.Base(chemin))
	nom = strings.TrimSuffix(nom, ".exe")
	if nom == "strata" {
		return true
	}
	if !strings.HasPrefix(nom, "strata-") {
		return false
	}
	for _, exclu := range []string{"strata-device", "strata-vision", "strata-vision-hip", "strata-control"} {
		if nom == exclu {
			return false
		}
	}
	return true
}
