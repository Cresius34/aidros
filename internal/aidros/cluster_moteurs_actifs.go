package aidros

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	cheminSanteDuMoteur = "/health"

	marqueDuServiceEnPlace = "service"

	timeoutDuReleveDeSante  = 2 * time.Second
	cacheDuReleveDeSante    = 10 * time.Second
	plafondDeLaReponseSante = 1 << 16

	prefixeEncodeurMemoire = "encodeur-memoire-"
	prefixeMoteurStrata    = "strata-"
	prefixeMoteurLlama     = "llama-"
)

type santeDuMoteur struct {
	Service string `json:"service"`
}

var (
	santeMu    sync.Mutex
	santeCache santeDuMoteur
	santeRefus string
	santeAt    time.Time
)

func reinitialiseLeReleveDeSante() {
	santeMu.Lock()
	santeCache, santeRefus, santeAt = santeDuMoteur{}, "", time.Time{}
	santeMu.Unlock()
}

func lisSanteDuMoteurAuBase(base string) (santeDuMoteur, string) {
	req, err := http.NewRequest(http.MethodGet, strings.TrimRight(base, "/")+cheminSanteDuMoteur, nil)
	if err != nil {
		return santeDuMoteur{}, "la requete de sante n'a pas pu etre batie"
	}
	if k := readAPIKey(); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
	}
	client := &http.Client{Timeout: timeoutDuReleveDeSante}
	resp, err := client.Do(req)
	if err != nil {
		return santeDuMoteur{}, "aucune reponse du moteur"
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return santeDuMoteur{}, fmt.Sprintf("/health : HTTP %d", resp.StatusCode)
	}
	var etat santeDuMoteur
	if err := json.NewDecoder(io.LimitReader(resp.Body, plafondDeLaReponseSante)).Decode(&etat); err != nil {
		return santeDuMoteur{}, "la reponse de sante du moteur est illisible"
	}
	return etat, ""
}

func santeDuMoteurLocal() (santeDuMoteur, string) {
	santeMu.Lock()
	defer santeMu.Unlock()
	if !santeAt.IsZero() && time.Since(santeAt) < cacheDuReleveDeSante {
		return santeCache, santeRefus
	}
	santeCache, santeRefus = lisSanteDuMoteurAuBase("http://127.0.0.1:" + parallelLocalEnginePort())
	santeAt = time.Now()
	return santeCache, santeRefus
}

func nomDuMoteurAnnonce(etat santeDuMoteur, defaut string) string {
	if nom := texteDuReleve(etat.Service); nom != "" {
		return "moteur-" + nom
	}
	return defaut
}

func nomDuMoteurStrata(cfg map[string]string, millésime string) string {
	nom := prefixeMoteurStrata + millésime
	if backend := texteDuReleve(cfg["MOE_BACKEND"]); backend != "" {
		nom += "-" + backend
	}
	return nom
}

func nomDuMoteurPose() string {
	e := engineInstalled()
	if e == nil {
		return ""
	}
	nom := prefixeMoteurLlama + texteDuReleve(e.Tag)
	if variante := texteDuReleve(e.Variant); variante != "" {
		nom += "-" + variante
	}
	return nom
}

func nomDuMoteurDuPreset(cfg map[string]string) string {
	if isStrataMoe(cfg) {
		if millésime, avis := strataMillésimeDuMoteur(cfg); avis == "" && millésime != "" {
			return nomDuMoteurStrata(cfg, millésime)
		}
		return ""
	}
	if isExternalConfig(cfg) {
		return ""
	}
	return nomDuMoteurPose()
}

func nomDuServiceSysteme(cfg map[string]string) string {
	api := strings.TrimSuffix(completionsURL(extBaseURL(cfg)), "/chat/completions")
	if api == "" {
		return ""
	}
	etat, refus := lisSanteDuMoteurAuBase(strings.TrimSuffix(api, "/v1"))
	if refus != "" {
		return ""
	}
	return nomDuMoteurAnnonce(etat, marqueDuServiceEnPlace)
}

func moteurLocalActif() string {
	cfg := ReadConfig()
	if _, refus := santeDuMoteurLocal(); refus != "" {
		return ""
	}
	return nomDuMoteurDuPreset(cfg)
}

func serviceSystemeActif(cfg map[string]string) string {
	if serviceCmdOf(cfg) == "" {
		return ""
	}
	return nomDuServiceSysteme(cfg)
}

func embeddingEncodeurVivant() bool {
	embeddingServer.Lock()
	defer embeddingServer.Unlock()
	p := embeddingServer.p
	if p == nil {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func encodeurDeLaMemoireVivant() string {
	cfg := readEmbeddingConfig()
	if !cfg.Enabled {
		return ""
	}
	if port, ok := aidrosEmbedEngine.running(); ok {
		return prefixeEncodeurMemoire + strconv.Itoa(port)
	}
	if !embeddingEncodeurVivant() {
		return ""
	}
	if cfg.Port <= 0 {
		return ""
	}
	return prefixeEncodeurMemoire + strconv.Itoa(cfg.Port)
}

func listeDesMoteurs(noms []string) []string {
	vus := map[string]bool{}
	triés := make([]string, 0, len(noms))
	for _, nom := range noms {
		if nom = strings.TrimSpace(nom); nom == "" || vus[nom] {
			continue
		}
		vus[nom] = true
		triés = append(triés, nom)
	}
	sort.Strings(triés)
	return triés
}

func moteursActifsDuNoeud() []string {
	cfg := ReadConfig()
	return listeDesMoteurs([]string{
		serviceSystemeActif(cfg),
		moteurLocalActif(),
		encodeurDeLaMemoireVivant(),
	})
}
