package aidros

import (
	"strings"
	"testing"
)

// La table du fabricant, lue dans le nom de son propre paquet Windows :
// « llama-b8407-windows-rocm-7.2.1-gfx110X-gfx115X-gfx120X-x64.zip », page
// rocm.docs.amd.com « Llama.cpp pre-built binaries ». RDNA3 et RDNA4 sont
// couvertes, RDNA2 (gfx1030, la carte de la voisine) ne l'est pas.
func TestROCmWindowsPaquetCouvre(t *testing.T) {
	cas := []struct {
		arch   string
		attend bool
	}{
		{"gfx1201", true},
		{"gfx1200", true},
		{"gfx1100", true},
		{"gfx1101", true},
		{"gfx1102", true},
		{"gfx1150", true},
		{"gfx1151", true},
		{"gfx1152", true},
		{"gfx1030", false},
		{"gfx1031", false},
		{"gfx1032", false},
		{"gfx90c", false},
		{"gfx906", false},
		{"", false},
		{"gfx11", true},
		{"gfx12", true},
		{"GFX1201", false},
		{"gfx120", true},
	}
	for _, c := range cas {
		if got := rocmWindowsPaquetCouvre(c.arch); got != c.attend {
			t.Errorf("%q : rocmWindowsPaquetCouvre = %v, attendu %v", c.arch, got, c.attend)
		}
	}
}

func carte(nom, arch string) moeGPU {
	return moeGPU{Name: nom, HIPArch: arch, Backend: "hip"}
}

// Les trois conditions de la demande, jouées une par une : seule la réunion
// « carte couverte + ROCm absent + moteur pas encore installé » rend une phrase.
func TestROCmWindowsProposer(t *testing.T) {
	r9700 := []moeGPU{carte("Radeon AI PRO R9700", "gfx1201")}
	bekka := []moeGPU{carte("Radeon RX 6900 XT", "gfx1030")}
	muettes := []moeGPU{carte("GeForce RTX 4070", "")}

	cas := []struct {
		nom           string
		cartes        []moeGPU
		rocmVu        bool
		llamaInstalle bool
		attendVide    bool
	}{
		{"carte couverte, rien d'installé", r9700, false, false, false},
		{"ROCm deja vu", r9700, true, false, true},
		{"moteur deja installe", r9700, false, true, true},
		{"les deux", r9700, true, true, true},
		{"carte hors du paquet", bekka, false, false, true},
		{"aucune carte AMD", muettes, false, false, true},
		{"liste vide", nil, false, false, true},
		{"moteur installe et carte hors paquet", bekka, false, true, true},
	}
	for _, c := range cas {
		avis := rocmWindowsProposer(c.cartes, c.rocmVu, c.llamaInstalle)
		if c.attendVide {
			if avis != "" {
				t.Errorf("%s : attendu du vide, obtenu %q", c.nom, avis)
			}
			continue
		}
		if avis == "" {
			t.Errorf("%s : attendu une proposition, obtenu du vide", c.nom)
			continue
		}
		for _, doit := range []string{"gfx1201", "Radeon AI PRO R9700", "Vulkan", "ROCm", "Réparer"} {
			if !strings.Contains(avis, doit) {
				t.Errorf("%s : la proposition doit nommer %q : %q", c.nom, doit, avis)
			}
		}
	}
}

// Un nom de carte vide ne doit pas rendre une phrase creuse : c'est l'arch qui
// parle alors.
func TestROCmWindowsProposerSansNomDeCarte(t *testing.T) {
	avis := rocmWindowsProposer([]moeGPU{carte("", "gfx1100")}, false, false)
	if avis == "" {
		t.Fatal("gfx1100 sans nom de carte doit quand meme etre propose")
	}
	if !strings.Contains(avis, "gfx1100") {
		t.Errorf("l'architecture doit rester nommee : %q", avis)
	}
	if strings.Contains(avis, " ()") {
		t.Errorf("la parenthese vide s'affiche : %q", avis)
	}
}

// Une carte AMD dont l'arch n'est pas resolue (hors de la table DEV_) n'est pas
// une carte couverte : on ne propose pas d'installer ROCm a l'aveugle.
func TestROCmWindowsProposerArchInconnue(t *testing.T) {
	avis := rocmWindowsProposer([]moeGPU{{Name: "Radeon Graphics", HIPArch: "", Backend: "hip"}}, false, false)
	if avis != "" {
		t.Errorf("arch inconnue = pas de proposition, obtenu %q", avis)
	}
}

// La jointure des trois avis de /api/status, sortie de handleStatus pour être
// jouée : avant, la fusion était écrite trois fois en if/else dans le handler,
// sans filet. Un avis vide ne doit pas ajouter de séparateur, et l'ordre
// (application, millésime, ROCm) est celui de l'affichage.
func TestAssembleAvis(t *testing.T) {
	cas := []struct {
		nom    string
		avis   []string
		attend string
	}{
		{"rien", nil, ""},
		{"tous vides", []string{"", "", ""}, ""},
		{"un seul", []string{"", "millésime 0.1.72", ""}, "millésime 0.1.72"},
		{"les trois", []string{"app", "millésime", "rocm"}, "app · millésime · rocm"},
		{"deux sur trois", []string{"app", "", "rocm"}, "app · rocm"},
		{"spaces seulement", []string{"  ", "rocm", "\t"}, "rocm"},
		{"rien apres rocm", []string{"", "", "carte AMD gfx1201 sans ROCm"}, "carte AMD gfx1201 sans ROCm"},
	}
	for _, c := range cas {
		if got := assembleAvis(c.avis...); got != c.attend {
			t.Errorf("%s : assembleAvis(%q) = %q, attendu %q", c.nom, c.avis, got, c.attend)
		}
	}
}

// La carte NVIDIA d'un poste mixte ne doit pas faire proposition, meme aux cotes
// d'une AMD : c'est bien l'AMD qui decide.
func TestROCmWindowsProposerPosteMixte(t *testing.T) {
	mixte := []moeGPU{{Name: "NVIDIA GeForce RTX 4070", Backend: "cuda"}, carte("Radeon RX 7900 XTX", "gfx1100")}
	if avis := rocmWindowsProposer(mixte, false, false); avis == "" {
		t.Error("un poste mixte avec une AMD couverte doit proposer ROCm")
	} else if !strings.Contains(avis, "gfx1100") {
		t.Errorf("la carte proposee doit etre l'AMD : %q", avis)
	}
}

// La phrase est une proposition sobre, pas un ordre, et ne doit jamais promettre
// qu'Aidros installe ROCm : l'installeur est celui d'AMD, hors de nous.
func TestROCmWindowsPropesteresobre(t *testing.T) {
	avis := rocmWindowsProposer([]moeGPU{carte("Radeon RX 9070", "gfx1200")}, false, false)
	for _, interdit := range []string{"je vais installer", "installation lancee", "telechargement", "installe ROCm pour toi"} {
		if strings.Contains(strings.ToLower(avis), strings.ToLower(interdit)) {
			t.Errorf("la proposition promet trop (%q) : %q", interdit, avis)
		}
	}
	if !strings.Contains(avis, "hors Aidros") {
		t.Errorf("la proposition doit dire que l'installeur est hors Aidros : %q", avis)
	}
}
