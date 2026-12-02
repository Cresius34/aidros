package aidros

import (
	"strings"
	"sync"
	"time"
)

const rocmWindowsMessage = "sans ROCm : le moteur s'installera en Vulkan. La variante ROCm couvre cette carte ; l'installer (installeur AMD ROCm, hors Aidros), puis « Réparer » en imposant ROCm."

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
	avis := rocmWindowsProposer(strataWindowsCards(), rocmWindowsInstalle(), false)
	rocmWindowsAvisCache.At, rocmWindowsAvisCache.Avis, rocmWindowsAvisCache.Known = time.Now(), avis, true
	return avis
}
