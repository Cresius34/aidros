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

// lisProcesseurDuSysteme lit le processeur sur Linux et macOS. Chaque système a
// SA voie, et elles ne se ressemblent pas : le cahier l'écrit noir sur blanc,
// « ne suppose pas qu'une même bibliothèque de détection fonctionne partout ».
func lisProcesseurDuSysteme() infoProcesseurLu {
	if runtime.GOOS == "darwin" {
		return processeurParSysctl()
	}
	return processeurDepuisProcfs()
}

// processeurDepuisProcfs lit /proc/cpuinfo, bloc par bloc : un bloc par
// processeur logique. Les cœurs physiques se comptent comme les COUPLES
// distincts (puce, cœur) publiés par les blocs ; une machine virtuelle qui ne
// publie ni l'un ni l'autre n'en rend aucun, et l'absence se propage.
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
			// Le drapeur « lm » dit « 64 bits long mode ». Comparé jeton par
			// jeton : « lm » ne doit pas être gobé par un drapeur qui le contient.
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

// aLeDrapeur cherche un drapeur dans la liste d'attributs du processeur.
func aLeDrapeur(drapeurs, cherche string) bool {
	for _, d := range strings.Fields(drapeurs) {
		if d == cherche {
			return true
		}
	}
	return false
}

// processeurParSysctl lit macOS par le même outil que la RAM de ce fichier :
// sysctl, sans rien installer et sans élévation.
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

// valeurSysctl rend la valeur d'une cle, ou une chaîne vide si l'outil n'est
// pas là ou ne la connaît pas. L'absence ne s'habille pas en zéro.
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

// voieDuReleveDeCharge nomme la voie qui mesure l'occupation du processeur. Son
// nom n'est consulté que là où la mesure a ÉTÉ rendue (voir cpuDuNoeud) : la
// lecture qui a réussi est celle qui est nommée, sur les deux systèmes. Sur un
// macOS sans /proc/stat, la lecture échoue, la mesure reste absente et ce nom
// n'est jamais prêté.
func voieDuReleveDeCharge() string { return fournisseurProcesseurProcStat }

// chargeProcesseurDuSysteme rend le pourcentage d'occupation, ou nil. La voie est
// la ligne « cpu » de /proc/stat, deux lectures soustraites l'une de l'autre : la
// même convention que top et mpstat.
//
// Les compteurs sont lus CUMULÉS depuis le démarrage, en ticks. Le premier appel
// rend nil faute d'intervalle ; le veilleur du battement (15 s) en fournit une
// seconde.
//
// « guest » et « guest_nice » NE SONT PAS additionnés : le noyau les compte DÉJÀ
// dans « user », les ajouter deux fois gonflerait l'occupation d'une machine qui
// fait tourner des machines virtuelles.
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

// compteursDeLigneStat découpe la ligne « cpu … » de /proc/stat et la range dans
// la MÊME convention que la voie Windows : Noyau COMPREND l'inactivité, pour que
// un seul calcul juge les deux. Les champs sont user, nice, system, idle,
// iowait, irq, softirq, steal — un champ manquant ne devient pas un zéro muet :
// sans les huit premiers, la ligne n'est pas comprise et rien ne se rend.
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

// premiereLigneDe rend la première ligne du fichier qui commence par le préfixe,
// ou faux. La ligne « cpu » (tous cœurs) précède les lignes « cpu0 », « cpu1 »… :
// le préfixe avec l'espace ne prend pas la ligne d'un seul cœur pour celle de la
// machine.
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
