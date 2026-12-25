package aidros

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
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
	Notes    string   `json:"notes"`
}

type sectionStrata struct {
	Version  string         `json:"version,omitempty"`
	Packages []paquetStrata `json:"packages"`
}

type feedStrata struct {
	App struct {
		Version string `json:"version"`
	} `json:"app"`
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

type clePaquetManifeste struct {
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	SHA256  string   `json:"sha256"`
	Size    int64    `json:"size"`
	Backend string   `json:"backend"`
	Dir     string   `json:"dir,omitempty"`
	Archs   []string `json:"archs"`
}

type pieceEpinglee struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size,omitempty"`
}

type manifesteAdapte struct {
	Version        string                         `json:"version"`
	EngineVersion  string                         `json:"engine_version"`
	ControlVersion string                         `json:"control_version,omitempty"`
	Control        *pieceEpinglee                 `json:"control,omitempty"`
	Python         *pieceEpinglee                 `json:"python"`
	Pip            *pieceEpinglee                 `json:"pip"`
	Engines        map[string]*clePaquetManifeste `json:"engines"`
}

type embedStrata struct {
	Version string         `json:"version"`
	Python  *pieceEpinglee `json:"python"`
	Pip     *pieceEpinglee `json:"pip"`
	Engines map[string]struct {
		Dir string `json:"dir"`
	} `json:"engines"`
}

type demandeMoteurStrata struct {
	Plateforme string
	Backend    string
	Variante   string
	Arch       string
	ClePaquet  string
	Moteur     string
	Famille    string
}

func choisirFormeStrata(f *feedStrata, plateforme, backend, forme, version, arch string) (*paquetStrata, error) {
	if f == nil {
		return nil, errors.New("feed Strata indisponible")
	}
	var vues []string
	var ecartees []string
	for i := range f.ShapeEngines.Packages {
		p := f.ShapeEngines.Packages[i]
		if p.Shape != forme || p.Platform != plateforme || p.Backend != backend {
			continue
		}
		vues = append(vues, p.Version)
		if arch != "" && !paquetNommeLaCarte(p, arch) {
			ecartees = append(ecartees, p.Version)
			continue
		}
		if version != "" && p.Version != version {
			continue
		}
		if p.SHA256 == "" || p.URL == "" {
			return nil, fmt.Errorf("le paquet %s %s du feed n'a ni url ni sha256 : rien a verifier avant de poser", forme, p.Version)
		}
		return &f.ShapeEngines.Packages[i], nil
	}
	if len(ecartees) > 0 {
		return nil, fmt.Errorf("le feed ne nomme pas la forme %s en %s sur %s pour la carte %s (millésimes vus hors de cette carte : %s)",
			forme, backend, plateforme, arch, strings.Join(ecartees, ", "))
	}
	if len(vues) > 0 {
		return nil, fmt.Errorf("le feed ne nomme pas la forme %s en %s sur %s (millésimes vus : %s)", forme, backend, plateforme, strings.Join(vues, ", "))
	}
	return nil, fmt.Errorf("le feed ne nomme aucune forme %s en %s sur %s", forme, backend, plateforme)
}

func paquetNommeLaCarte(p paquetStrata, arch string) bool {
	arch = strings.ToLower(strings.TrimSpace(arch))
	if arch == "" {
		return true
	}
	for _, a := range p.Archs {
		if strings.ToLower(strings.TrimSpace(a)) == arch {
			return true
		}
	}
	return false
}

var reMotDuFabricant = regexp.MustCompile(`(?i)\b([a-z][a-z0-9.\-]{2,})\s+(?:build|runner|engine)\b`)

func normaliseForme(s string) string {
	b := make([]rune, 0, len(s))
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b = append(b, r)
		}
	}
	return string(b)
}

func formesDuCatalogue(f *feedStrata, plateforme, backend, famille string) []string {
	if f == nil {
		return nil
	}
	norme := normaliseForme(famille)
	var out []string
	for i := range f.ShapeEngines.Packages {
		p := f.ShapeEngines.Packages[i]
		if p.Platform != plateforme || p.Backend != backend {
			continue
		}
		forme := normaliseForme(p.Shape)
		if forme == "" {
			continue
		}
		if strings.HasPrefix(norme, forme) {
			if !contientFormeStrata(out, p.Shape) {
				out = append(out, p.Shape)
			}
			continue
		}
		for _, mot := range reMotDuFabricant.FindAllStringSubmatch(p.Notes, -1) {
			if mot[1] == "" || !strings.HasPrefix(norme, normaliseForme(mot[1])) {
				continue
			}
			if !contientFormeStrata(out, p.Shape) {
				out = append(out, p.Shape)
			}
			break
		}
	}
	return out
}

func contientFormeStrata(formes []string, forme string) bool {
	for _, f := range formes {
		if f == forme {
			return true
		}
	}
	return false
}

func choisirPaquetMoteur(f *feedStrata, d demandeMoteurStrata) (*paquetStrata, error) {
	if d.Famille != "" {
		for _, forme := range formesDuCatalogue(f, d.Plateforme, d.Backend, d.Famille) {
			if p, err := choisirFormeStrata(f, d.Plateforme, d.Backend, forme, d.Moteur, d.Arch); err == nil {
				return p, nil
			}
		}
	}
	if d.Moteur != "" {
		if p := paquetDeLaVersionDemandee(f, feedSectionMoteur, d.Plateforme, d.Backend, d.Arch, d.Moteur); p != nil {
			return p, nil
		}
	}
	return choisirPaquetStrata(f, feedSectionMoteur, d.Plateforme, d.Backend, d.Variante)
}

func paquetDeLaVersionDemandee(f *feedStrata, section, plateforme, backend, arch, version string) *paquetStrata {
	if f == nil || version == "" {
		return nil
	}
	tous := paquetsDeSection(f, section)
	for i := range tous {
		p := tous[i]
		if p.Version != version || p.Platform != plateforme || p.Backend != backend {
			continue
		}
		if !paquetNommeLaCarte(p, arch) {
			continue
		}
		if p.URL == "" || p.SHA256 == "" {
			continue
		}
		return &tous[i]
	}
	return nil
}

func clePaquetInstalleur(backend, toolkit, arch string) (cle, variante string) {
	if backend == "cuda" {
		return "cuda" + toolkit, ""
	}
	v := variantePaquetStrata(arch)
	if v == "" {
		return "hip-rdna3", "auto"
	}
	return "hip-" + v, v
}

const urlFeedStrata = "https://github.com/Niko1221/Strata/releases/latest/download/strata-feed.json"

const dureeCacheFeedStrata = 30 * time.Minute

var cacheFeedStrata struct {
	sync.Mutex
	feed    *feedStrata
	at      time.Time
	enCours bool
}

func lireFeedStrataEnCache() *feedStrata {
	cacheFeedStrata.Lock()
	feed, at, enCours := cacheFeedStrata.feed, cacheFeedStrata.at, cacheFeedStrata.enCours
	cacheFeedStrata.Unlock()
	if feed != nil && time.Since(at) < dureeCacheFeedStrata {
		return feed
	}
	if !enCours {
		cacheFeedStrata.Lock()
		if !cacheFeedStrata.enCours {
			cacheFeedStrata.enCours = true
			go rafraichirFeedStrata()
		}
		cacheFeedStrata.Unlock()
	}
	return feed
}

func rafraichirFeedStrata() {
	f, _ := lireFeedStrataADistance()
	cacheFeedStrata.Lock()
	defer cacheFeedStrata.Unlock()
	cacheFeedStrata.enCours = false
	cacheFeedStrata.at = time.Now()
	if f != nil {
		cacheFeedStrata.feed = f
	}
}

func lireFeedStrataADistance() (*feedStrata, error) {
	req, err := http.NewRequest(http.MethodGet, urlFeedStrata, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "aidros-moteur")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("le catalogue du fabricant a répondu %s", resp.Status)
	}
	brut, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return lireFeedStrata(brut)
}

func archDuMoteurHIP() string {
	for _, c := range strataWindowsCards() {
		if c.Backend == "hip" && c.HIPArch != "" {
			return c.HIPArch
		}
	}
	return ""
}

func derniersDuCatalogue(f *feedStrata, plateforme, backend, arch string) map[string]string {
	out := map[string]string{}
	if f == nil || plateforme == "" {
		return out
	}
	for i := range f.ShapeEngines.Packages {
		p := f.ShapeEngines.Packages[i]
		if p.Version == "" || p.Platform != plateforme || p.Backend != backend {
			continue
		}
		if !paquetNommeLaCarte(p, arch) {
			continue
		}
		forme := normaliseForme(p.Shape)
		if vu, ok := out[forme]; ok && cmpVersion(vu, p.Version) >= 0 {
			continue
		}
		out[forme] = p.Version
	}
	return out
}

func dernierPaquetDuFeed(f *feedStrata, plateforme, backend, arch, forme string) *paquetStrata {
	if f == nil || plateforme == "" {
		return nil
	}
	section := feedSectionMoteur
	if strings.TrimSpace(forme) != "" {
		section = feedSectionForme
	}
	voulu := normaliseForme(forme)
	variante := variantePaquetStrata(arch)
	tous := paquetsDeSection(f, section)
	var meilleur *paquetStrata
	for passe := 0; passe < 2; passe++ {
		for i := range tous {
			p := tous[i]
			if p.Version == "" || p.Platform != plateforme || p.Backend != backend {
				continue
			}
			if strings.TrimSpace(forme) != "" && !formeCorrespond(p.Shape, voulu) {
				continue
			}
			if !paquetNommeLaCarte(p, arch) {
				continue
			}
			if passe == 0 && variante != "" && p.Variant != variante {
				continue
			}
			if meilleur == nil || cmpVersion(meilleur.Version, p.Version) < 0 {
				meilleur = &tous[i]
			}
		}
		if meilleur != nil {
			return meilleur
		}
	}
	return meilleur
}

func formeCorrespond(shapePaquet, formeVoulue string) bool {
	a, b := normaliseForme(shapePaquet), normaliseForme(formeVoulue)
	if a == "" || b == "" {
		return false
	}
	return a == b || strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

func manifesteSelonLeFeed(f *feedStrata, embed []byte, plateforme, backend, toolkit, arch, moteur, famille string) ([]byte, demandeMoteurStrata, string) {
	cle, variante := clePaquetInstalleur(backend, toolkit, arch)
	installeur := demandeMoteurStrata{
		Plateforme: plateforme,
		Backend:    backend,
		Variante:   variante,
		Arch:       strings.ToLower(strings.TrimSpace(arch)),
		ClePaquet:  cle,
		Moteur:     strings.TrimSpace(moteur),
		Famille:    strings.TrimSpace(famille),
	}
	secours := " : l'installeur embarqué pose le paquet de son manifeste"
	if plateforme == "" {
		return embed, installeur, "ce plateau n'est pas dans le catalogue du fabricant" + secours
	}
	if f == nil {
		return embed, installeur, "le catalogue du fabricant est injoignable" + secours
	}
	fait, _, err := manifesteDepuisLeFeed(f, embed, installeur)
	if err != nil {
		return embed, installeur, "le catalogue du fabricant ne nomme pas ce moteur (" + err.Error() + ")" + secours
	}
	return fait, installeur, ""
}

func manifesteDuMoteurDemande(r moeInstallReq) ([]byte, demandeMoteurStrata, string) {
	arch := ""
	if r.Backend == "hip" {
		arch = archDuMoteurHIP()
	}
	f, _ := lireFeedStrataADistance()
	return manifesteSelonLeFeed(f, strataWindowsManifest, plateformeStrata(runtime.GOOS, runtime.GOARCH), r.Backend, r.Toolkit, arch, r.Moteur, r.Family)
}

func millésimesStrataDuFeed(f *feedStrata, plateforme, backend, arch, famille string) []string {
	if f == nil || plateforme == "" {
		return nil
	}
	var out []string
	garde := func(version string) {
		if version == "" {
			return
		}
		for _, v := range out {
			if v == version {
				return
			}
		}
		out = append(out, version)
	}
	if famille != "" {
		for _, forme := range formesDuCatalogue(f, plateforme, backend, famille) {
			for i := range f.ShapeEngines.Packages {
				p := f.ShapeEngines.Packages[i]
				if p.Shape != forme || p.Platform != plateforme || p.Backend != backend {
					continue
				}
				if !paquetNommeLaCarte(p, arch) {
					continue
				}
				if p.URL == "" || p.SHA256 == "" {
					continue
				}
				garde(p.Version)
			}
		}
	}
	for i := range f.Engine.Packages {
		p := f.Engine.Packages[i]
		if p.Platform != plateforme || p.Backend != backend {
			continue
		}
		if !paquetNommeLaCarte(p, arch) {
			continue
		}
		if p.URL == "" || p.SHA256 == "" {
			continue
		}
		garde(p.Version)
	}
	sort.Slice(out, func(i, j int) bool { return cmpVersion(out[i], out[j]) > 0 })
	return out
}

func moteurNommeParLeFeed(f *feedStrata, plateforme, backend, arch, famille, moteur string) bool {
	norme := strings.TrimSpace(moteur)
	if norme == "" {
		return false
	}
	for _, v := range millésimesStrataDuFeed(f, plateforme, backend, arch, famille) {
		if v == norme {
			return true
		}
	}
	return false
}

func leFeedNommeLeMoteurDemande(r moeInstallReq) bool {
	if !r.MoteurSeul || strings.TrimSpace(r.Moteur) == "" {
		return false
	}
	f := lireFeedStrataEnCache()
	if f == nil {
		return false
	}
	backend := r.Backend
	if backend == "" {
		backend = "hip"
	}
	arch := ""
	if backend == "hip" {
		arch = archDuMoteurHIP()
	}
	return moteurNommeParLeFeed(f, plateformeStrata(runtime.GOOS, runtime.GOARCH), backend, arch, r.Family, r.Moteur)
}

func manifesteDepuisLeFeed(f *feedStrata, embed []byte, d demandeMoteurStrata) ([]byte, string, error) {
	if f == nil {
		return nil, "", errors.New("feed Strata indisponible")
	}
	paquet, err := choisirPaquetMoteur(f, d)
	if err != nil {
		return nil, "", err
	}
	if d.Moteur != "" && paquet.Version != d.Moteur {
		return nil, "", fmt.Errorf("le feed nomme le moteur %s pour %s, pas le %s demande", paquet.Version, d.ClePaquet, d.Moteur)
	}
	control, controlVersion, err := controlDuFeedStrata(f, d.Plateforme)
	if err != nil {
		return nil, "", err
	}
	tag := strings.TrimPrefix(strings.TrimSpace(f.App.Version), "v")
	if tag == "" {
		return nil, "", errors.New("le feed ne nomme pas sa release : les paquets sans adresse ne peuvent pas etre descends")
	}
	var e embedStrata
	if err = json.Unmarshal(embed, &e); err != nil {
		return nil, "", fmt.Errorf("le manifeste embarqué est illisible : %w", err)
	}
	if e.Python == nil || e.Pip == nil {
		return nil, "", errors.New("le manifeste embarqué ne nomme ni python ni pip : le feed ne les nomme pas davantage")
	}
	dir := e.Engines[d.ClePaquet].Dir
	if dir == "" && d.Backend == "hip" {
		dir = "engine"
	}
	m := manifesteAdapte{
		Version:        tag,
		EngineVersion:  paquet.Version,
		ControlVersion: controlVersion,
		Control: &pieceEpinglee{
			Name:   nomPaquetStrata(control.URL),
			URL:    resoudreURLStrata(control.URL, "v"+tag),
			SHA256: control.SHA256,
			Size:   control.Size,
		},
		Python: e.Python,
		Pip:    e.Pip,
		Engines: map[string]*clePaquetManifeste{
			d.ClePaquet: {
				Name:    nomPaquetStrata(paquet.URL),
				URL:     resoudreURLStrata(paquet.URL, "v"+tag),
				SHA256:  paquet.SHA256,
				Size:    paquet.Size,
				Backend: paquet.Backend,
				Dir:     dir,
				Archs:   paquet.Archs,
			},
		},
	}
	brut, err := json.MarshalIndent(&m, "", "  ")
	if err != nil {
		return nil, "", err
	}
	return append(brut, '\n'), paquet.Version, nil
}
