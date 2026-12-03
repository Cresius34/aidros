package aidros

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const rocmWindowsMessage = "sans ROCm : le moteur s'installera en Vulkan. La variante ROCm couvre cette carte ; l'installer (installeur AMD ROCm, hors Aidros), puis « Réparer » en imposant ROCm."

const rocmWindowsDivergenceMessage = "ROCm installé sous une version plus ancienne que celle que le paquet du moteur vise"

var reRocmPaquetVer = regexp.MustCompile(`-rocm-([0-9]+(?:\.[0-9]+)*)`)

func rocmPaquetVersion(name string) string {
	m := reRocmPaquetVer.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	return m[1]
}

func rocmVersionEcarte(vue, vise string) bool {
	v, z := strings.Split(vue, "."), strings.Split(vise, ".")
	n := len(v)
	if len(z) > n {
		n = len(z)
	}
	for i := 0; i < n; i++ {
		a, b := 0, 0
		if i < len(v) {
			a, _ = strconv.Atoi(strings.TrimSpace(v[i]))
		}
		if i < len(z) {
			b, _ = strconv.Atoi(strings.TrimSpace(z[i]))
		}
		if a != b {
			return a < b
		}
	}
	return false
}

func rocmWindowsDivergence(vues []string, paquet string) string {
	vise := rocmPaquetVersion(paquet)
	if vise == "" || len(vues) == 0 {
		return ""
	}
	for _, v := range vues {
		if !rocmVersionEcarte(v, vise) {
			return ""
		}
	}
	return rocmWindowsDivergenceMessage + " : « " + strings.Join(vues, " » et « ") +
		" » installés, le paquet vise ROCm " + vise + ". La variante ROCm est proposée quand même ; " +
		"la sonde l'écarte si la carte ne répond pas."
}

func rocmWindowsPaquetCouvre(arch string) bool {
	return strings.HasPrefix(arch, "gfx11") || strings.HasPrefix(arch, "gfx12")
}

func rocmWindowsProposer(cartes []moeGPU, rocmVu, llamaInstalle bool) string {
	if rocmVu || llamaInstalle {
		return ""
	}
	for _, g := range cartes {
		if g.Backend != "hip" || !rocmWindowsPaquetCouvre(g.HIPArch) {
			continue
		}
		nom := g.Name
		if nom == "" {
			nom = g.HIPArch
		}
		return "carte AMD " + g.HIPArch + " (" + nom + ") " + rocmWindowsMessage
	}
	return ""
}

var rocmWindowsAvisCache struct {
	sync.Mutex
	At    time.Time
	Avis  string
	Known bool
}

func rocmWindowsAProposer() string {
	if engineInstalled() != nil {
		return ""
	}
	rocmWindowsAvisCache.Lock()
	defer rocmWindowsAvisCache.Unlock()
	if rocmWindowsAvisCache.Known && time.Since(rocmWindowsAvisCache.At) < 10*time.Minute {
		return rocmWindowsAvisCache.Avis
	}
	avis := rocmWindowsEcarteLecture()
	if avis == "" {
		avis = rocmWindowsProposer(strataWindowsCards(), rocmWindowsInstalle(), false)
	}
	rocmWindowsAvisCache.At, rocmWindowsAvisCache.Avis, rocmWindowsAvisCache.Known = time.Now(), avis, true
	return avis
}

func rocmWindowsEcarteLecture() string {
	vues := engineMachine().RocmVersions
	if len(vues) == 0 {
		return ""
	}
	m, err := engineAssets()
	if err != nil {
		return ""
	}
	paquet := ""
	for _, a := range m.Assets {
		if strings.Contains(a.Name, "-bin-win-rocm-") {
			paquet = a.Name
			break
		}
	}
	return rocmWindowsDivergence(vues, paquet)
}
