package aidros

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	fournisseurModelesMoteur = "moteur-v1-modeles"
	fournisseurModelesPreset = "preset-externe"

	cheminDesModelesDuMoteur = "/v1/models"

	timeoutDuReleveDesModeles = 3 * time.Second
	cacheDuReleveDesModeles   = 10 * time.Second
	plafondDeLaReponseModeles = 1 << 20
)

type identificationDuModele struct {
	ID string `json:"id"`
}

type annonceDesModeles struct {
	Modeles     []string
	Fournisseur string
}

func (a annonceDesModeles) vu() bool { return len(a.Modeles) > 0 }

var (
	modelesMu    sync.Mutex
	modelesCache annonceDesModeles
	modelesAt    time.Time
)

func modelesChargesDuNoeud() annonceDesModeles {
	modelesMu.Lock()
	defer modelesMu.Unlock()
	if !modelesAt.IsZero() && time.Since(modelesAt) < cacheDuReleveDesModeles {
		return modelesCache
	}
	modelesCache = modelesDuMoteurAuBase("http://127.0.0.1:" + parallelLocalEnginePort())
	modelesAt = time.Now()
	return modelesCache
}

func modelesDuMoteurAuBase(base string) annonceDesModeles {
	client := &http.Client{Timeout: timeoutDuReleveDesModeles}
	liste, err := listeDesModelesAuClient(client, base)
	if err != nil || len(liste) == 0 {
		return annonceDesModeles{}
	}
	return annonceDesModeles{Modeles: liste, Fournisseur: fournisseurModelesMoteur}
}

func listeDesModelesAuClient(client *http.Client, base string) ([]string, error) {
	req, err := http.NewRequest(http.MethodGet, strings.TrimRight(base, "/")+cheminDesModelesDuMoteur, nil)
	if err != nil {
		return nil, err
	}
	if k := readAPIKey(); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("/v1/models : HTTP %d", resp.StatusCode)
	}
	var annonce struct {
		Data []identificationDuModele `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, plafondDeLaReponseModeles)).Decode(&annonce); err != nil {
		return nil, err
	}
	return triDesModelesAnnonces(annonce.Data), nil
}

func triDesModelesAnnonces(annonces []identificationDuModele) []string {
	modeles := make([]string, 0, len(annonces))
	vus := map[string]bool{}
	for _, m := range annonces {
		id := strings.TrimSpace(m.ID)
		if id == "" || vus[id] {
			continue
		}
		vus[id] = true
		modeles = append(modeles, id)
	}
	sort.Strings(modeles)
	return modeles
}

func modeleDuPresetActif() annonceDesModeles {
	ep := resolveChatEndpoint()
	if !ep.External {
		return annonceDesModeles{}
	}
	nom := strings.TrimSpace(ep.Model)
	if nom == "" {
		return annonceDesModeles{}
	}
	return annonceDesModeles{Modeles: []string{nom}, Fournisseur: fournisseurModelesPreset}
}

func modelesDuBattement() annonceDesModeles {
	if annonce := modelesChargesDuNoeud(); annonce.vu() {
		return annonce
	}
	return modeleDuPresetActif()
}
