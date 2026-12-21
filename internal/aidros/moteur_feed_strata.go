package aidros

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type paquetStrata struct {
	Shape    string   `json:"shape,omitempty"`
	Version  string   `json:"version"`
	Backend  string   `json:"backend"`
	Variant  string   `json:"variant"`
	Platform string   `json:"platform"`
	Format   string   `json:"format"`
	URL      string   `json:"url"`
	SHA256   string   `json:"sha256"`
	Size     int64    `json:"size"`
	Archs    []string `json:"archs"`
	Entry    string   `json:"entry,omitempty"`
}

type sectionStrata struct {
	Version  string         `json:"version,omitempty"`
	Packages []paquetStrata `json:"packages"`
}

type feedStrata struct {
	Engine       sectionStrata `json:"engine"`
	Control      sectionStrata `json:"control"`
	ShapeEngines sectionStrata `json:"shape_engines"`
}

const (
	feedSectionMoteur   = "engine"
	feedSectionForme    = "shape_engines"
	feedSectionControle = "control"

	depotMoteurStrata = "Niko1221/Strata"
)

func lireFeedStrata(brut []byte) (*feedStrata, error) {
	if len(brut) == 0 {
		return nil, errors.New("feed Strata vide")
	}
	if bytes.Equal(bytes.TrimSpace(brut), []byte("null")) {
		return nil, errors.New("feed Strata rendu comme null : aucune section a lire")
	}
	var f feedStrata
	if err := json.Unmarshal(brut, &f); err != nil {
		return nil, fmt.Errorf("feed Strata illisible : %w", err)
	}
	return &f, nil
}

var plateformesStrata = map[string]string{
	"windows/amd64": "windows-x86_64",
	"linux/amd64":   "linux-x86_64",
	"darwin/arm64":  "macos-arm64",
}

func plateformeStrata(goos, goarch string) string {
	return plateformesStrata[goos+"/"+goarch]
}

var strataVariantePaquet = map[string]string{
	"gfx1201": "rx9070",
	"gfx1200": "rx9070",
	"gfx1151": "rdna3",
	"gfx1102": "rdna3",
	"gfx1101": "rdna3",
	"gfx1100": "rdna3",
	"gfx1031": "rdna2",
	"gfx1030": "rdna2",
}

func variantePaquetStrata(arch string) string {
	return strataVariantePaquet[strings.ToLower(strings.TrimSpace(arch))]
}

func resoudreURLStrata(url, tag string) string {
	if strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") {
		return url
	}
	if url == "" || tag == "" {
		return ""
	}
	return "https://github.com/" + depotMoteurStrata + "/releases/download/" + tag + "/" + url
}

func nomPaquetStrata(url string) string {
	u := strings.TrimRight(url, "/")
	if i := strings.LastIndexByte(u, '/'); i >= 0 {
		return u[i+1:]
	}
	return u
}

func paquetsDeSection(f *feedStrata, section string) []paquetStrata {
	if f == nil {
		return nil
	}
	switch section {
	case feedSectionMoteur:
		return f.Engine.Packages
	case feedSectionForme:
		return f.ShapeEngines.Packages
	case feedSectionControle:
		return f.Control.Packages
	}
	return nil
}

func choisirPaquetStrata(f *feedStrata, section, plateforme, backend, variante string) (*paquetStrata, error) {
	if f == nil {
		return nil, errors.New("feed Strata indisponible")
	}
	if plateforme == "" {
		return nil, errors.New("plateforme du poste inconnue : le feed ne peut pas etre interroge")
	}
	tous := paquetsDeSection(f, section)
	if len(tous) == 0 {
		return nil, fmt.Errorf("le feed Strata ne nomme aucun paquet de la section %s", section)
	}
	var vus []string
	for i := range tous {
		p := tous[i]
		if p.Platform != plateforme || p.Backend != backend {
			continue
		}
		if variante != "" && p.Variant != variante {
			vus = append(vus, p.Variant)
			continue
		}
		if p.SHA256 == "" || p.URL == "" {
			return nil, fmt.Errorf("le paquet %s %s du feed n'a ni url ni sha256 : rien a verifier avant de poser", section, p.Version)
		}
		return &tous[i], nil
	}
	if len(vus) > 0 {
		return nil, fmt.Errorf("le feed Strata ne nomme pas le %s %s pour la variante %s (variantes vues : %s)",
			section, backend, variante, strings.Join(vus, ", "))
	}
	return nil, fmt.Errorf("le feed Strata ne nomme aucun paquet %s %s sur %s", section, backend, plateforme)
}

func controlDuFeedStrata(f *feedStrata, plateforme string) (*paquetStrata, string, error) {
	p, err := choisirPaquetStrata(f, feedSectionControle, plateforme, "", "")
	if err != nil {
		return nil, "", err
	}
	return p, f.Control.Version, nil
}
