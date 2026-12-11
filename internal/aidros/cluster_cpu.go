package aidros

import (
	"runtime"
	"strings"
	"sync"
)

const (
	fournisseurProcesseurRegistre = "registre-hardware"
	fournisseurProcesseurRuntime  = "go-runtime"
	fournisseurProcesseurLinux    = "proc-cpuinfo"
	fournisseurProcesseurDarwin   = "sysctl-cpu"
)

type infoProcesseurLu struct {
	Nom                string
	Identifiant        string
	Vendeur            string
	FrequenceMHz       int
	Fournisseur        string
	CoeursLogiquesLus  int
	CoeursPhysiquesLus int
}

var (
	processeurDuNoeudUneFois sync.Once
	processeurDuNoeudCache   *CPUResource
)

func cpuDuNoeud(nodeID string) *CPUResource {
	processeurDuNoeudUneFois.Do(func() {
		processeurDuNoeudCache = cpuFabricue(lisProcesseurDuSysteme(), runtime.NumCPU(), runtime.GOARCH)
	})
	if processeurDuNoeudCache == nil {
		return nil
	}
	copie := *processeurDuNoeudCache
	copie.NodeID = nodeID
	return &copie
}

func cpuFabricue(lu infoProcesseurLu, coeursRuntime int, jeuDuRuntime string) *CPUResource {
	nom := strings.TrimSpace(lu.Nom)
	fournisseur := strings.TrimSpace(lu.Fournisseur)
	if nom == "" && fournisseur == "" && coeursRuntime <= 0 {
		return nil
	}

	c := CPUResource{
		SchemaVersion:   schemaVersion,
		Fournisseur:     fournisseur,
		Nom:             nom,
		JeuInstructions: jeuDInstructions(lu.Identifiant),
		Assurance:       assuranceConstruitNonTeste,
	}
	if c.JeuInstructions == "" {
		c.JeuInstructions = jeuDuRuntime
	}
	if coeursRuntime > 0 {
		c.CoeursLogiques = coeursRuntime
		c.Fournisseur = fournisseurSoude(c.Fournisseur, fournisseurProcesseurRuntime)
	}
	if lu.FrequenceMHz > 0 {
		mhz := lu.FrequenceMHz
		c.FrequenceMHz = &mhz
	}
	if lu.CoeursPhysiquesLus > 0 && (c.CoeursLogiques == 0 || lu.CoeursPhysiquesLus < c.CoeursLogiques) {
		physiques := lu.CoeursPhysiquesLus
		c.CoeursPhysiques = &physiques
	}
	c.Avis = avisDuProcesseur(c, fournisseur)
	return &c
}

func jeuDInstructions(identifiant string) string {
	champs := strings.Fields(identifiant)
	if len(champs) == 0 {
		return ""
	}
	return champs[0]
}

func avisDuProcesseur(c CPUResource, voieDuNom string) string {
	if c.CoeursPhysiques != nil {
		return ""
	}
	if voieDuNom == "" {
		return "les cœurs physiques ne sont pas comptés : aucune voie de relevé n'a répondu"
	}
	return "les cœurs physiques ne sont pas comptés : la voie de relevé " + voieDuNom + " ne les rend pas"
}

func fournisseurSoude(deja, source string) string {
	source = strings.TrimSpace(source)
	if source == "" {
		return deja
	}
	deja = strings.TrimSpace(deja)
	if deja == "" {
		return source
	}
	if strings.Contains(deja, source) {
		return deja
	}
	return deja + "+" + source
}
