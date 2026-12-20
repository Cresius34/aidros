//go:build unix

package aidros

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

func lisProcesseurDuSysteme() infoProcesseurLu {
	if runtime.GOOS == "darwin" {
		return processeurParSysctl()
	}
	return processeurDepuisProcfs()
}

func processeurDepuisProcfs() infoProcesseurLu {
	brut, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return infoProcesseurLu{}
	}
	lu := infoProcesseurLu{Fournisseur: fournisseurProcesseurLinux}
	physiques := map[string]bool{}
	bloc := map[string]string{}

	fermeLeBloc := func() {
		if len(bloc) == 0 {
			return
		}
		if p, vu := bloc["physical id"]; vu {
			if c, vu := bloc["core id"]; vu {
				physiques[p+"/"+c] = true
			}
		}
		clear(bloc)
	}

	for _, ligne := range strings.Split(string(brut), "\n") {
		cle, valeur, separable := strings.Cut(ligne, ":")
		if !separable {
			fermeLeBloc()
			continue
		}
		cle = strings.TrimSpace(cle)
		valeur = strings.TrimSpace(valeur)
		if cle == "processor" {
			fermeLeBloc()
			lu.CoeursLogiquesLus++
			continue
		}
		bloc[cle] = valeur
		switch cle {
		case "model name":
			if lu.Nom == "" {
				lu.Nom = valeur
			}
		case "vendor_id":
			if lu.Vendeur == "" {
				lu.Vendeur = valeur
			}
		case "cpu MHz":
			if lu.FrequenceMHz == 0 {
				if mhz, err := strconv.ParseFloat(valeur, 64); err == nil && mhz > 0 && mhz <= 1_000_000 {
					lu.FrequenceMHz = int(mhz)
				}
			}
		case "flags", "Features":
			if lu.Identifiant == "" && aLeDrapeur(valeur, "lm") {
				lu.Identifiant = "x86-64"
			}
		}
	}
	fermeLeBloc()

	if n := len(physiques); n > 0 {
		lu.CoeursPhysiquesLus = n
	}
	return lu
}

func aLeDrapeur(drapeurs, cherche string) bool {
	for _, d := range strings.Fields(drapeurs) {
		if d == cherche {
			return true
		}
	}
	return false
}

func processeurParSysctl() infoProcesseurLu {
	lu := infoProcesseurLu{Fournisseur: fournisseurProcesseurDarwin}
	lu.Nom = strings.TrimSpace(valeurSysctl("machdep.cpu.brand_string"))
	lu.Vendeur = strings.TrimSpace(valeurSysctl("machdep.cpu.vendor"))
	if n, err := strconv.Atoi(strings.TrimSpace(valeurSysctl("hw.ncpu"))); err == nil {
		lu.CoeursLogiquesLus = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(valeurSysctl("hw.physicalcpu"))); err == nil {
		lu.CoeursPhysiquesLus = n
	}
	if hz, err := strconv.ParseInt(strings.TrimSpace(valeurSysctl("hw.cpufrequency")), 10, 64); err == nil && hz > 1_000_000 {
		lu.FrequenceMHz = int(hz / 1_000_000)
	}
	if strings.TrimSpace(valeurSysctl("hw.optional.arm64")) == "1" {
		lu.Identifiant = "arm64"
	}
	return lu
}

func valeurSysctl(cle string) string {
	out, err := exec.Command("sysctl", "-n", cle).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

var (
	tempsStatVerrou    sync.Mutex
	dernierTempsStat   releveTempsSysteme
	dernierTempsStatVu bool
)

func voieDuReleveDeCharge() string { return fournisseurProcesseurProcStat }

func chargeProcesseurDuSysteme() *int {
	ligne, ok := premiereLigneDe("/proc/stat", "cpu ")
	if !ok {
		return nil
	}
	brut, ok := compteursDeLigneStat(ligne)
	if !ok {
		return nil
	}

	tempsStatVerrou.Lock()
	defer tempsStatVerrou.Unlock()

	if !dernierTempsStatVu {
		dernierTempsStat, dernierTempsStatVu = brut, true
		return nil
	}
	pas := releveTempsSysteme{
		Inactif: brut.Inactif - dernierTempsStat.Inactif,
		Noyau:   brut.Noyau - dernierTempsStat.Noyau,
		Utilis:  brut.Utilis - dernierTempsStat.Utilis,
	}
	dernierTempsStat = brut
	return pourcentageDOccupation(&pas)
}

func compteursDeLigneStat(ligne string) (releveTempsSysteme, bool) {
	champs := strings.Fields(ligne)
	if len(champs) < 9 {
		return releveTempsSysteme{}, false
	}
	nombres := make([]uint64, 0, 8)
	for _, c := range champs[1:9] {
		n, err := strconv.ParseUint(c, 10, 64)
		if err != nil {
			return releveTempsSysteme{}, false
		}
		nombres = append(nombres, n)
	}
	user, nice, system, idle, iowait, irq, softirq, steal := nombres[0], nombres[1], nombres[2], nombres[3], nombres[4], nombres[5], nombres[6], nombres[7]
	return releveTempsSysteme{
		Inactif: idle + iowait,
		Noyau:   system + irq + softirq + steal + idle + iowait,
		Utilis:  user + nice,
	}, true
}

func premiereLigneDe(chemin, prefixe string) (string, bool) {
	brut, err := os.ReadFile(chemin)
	if err != nil {
		return "", false
	}
	for _, ligne := range strings.Split(string(brut), "\n") {
		if strings.HasPrefix(ligne, prefixe) {
			return ligne, true
		}
	}
	return "", false
}
