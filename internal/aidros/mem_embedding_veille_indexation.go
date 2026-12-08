package aidros

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

const (
	veilleIndexationPas   = time.Minute
	veilleIndexationCalme = 2 * time.Minute
)

var (
	veilleIndexationUneFois sync.Once
	veilleIndexationArret   = make(chan struct{})
	veilleIndexationEcrit   sync.Mutex
	veilleIndexationFiches  = map[string]time.Time{}
)

type etatVeilleIndexation struct {
	encodeurPret bool
	enCours      bool
	indexFrais   bool
	calme        bool
	plancher     time.Time
	traitePour   time.Time
}

func veilleIndexationDoitLancer(e etatVeilleIndexation) bool {
	if !e.encodeurPret || e.enCours || e.indexFrais {
		return false
	}
	if !e.calme {
		return false
	}
	return e.plancher.After(e.traitePour)
}

func plusRecentModTimeMemoire(root string) (time.Time, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return time.Time{}, err
	}
	var dernier time.Time
	for _, e := range entries {
		if e.IsDir() || !canonicalMemoryName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if t := info.ModTime(); t.After(dernier) {
			dernier = t
		}
	}
	return dernier, nil
}

func veilleIndexationTraite(root string) time.Time {
	veilleIndexationEcrit.Lock()
	defer veilleIndexationEcrit.Unlock()
	return veilleIndexationFiches[root]
}

func noterVeilleIndexationTraite(root string, quand time.Time) {
	veilleIndexationEcrit.Lock()
	defer veilleIndexationEcrit.Unlock()
	veilleIndexationFiches[root] = quand
}

func oublierVeilleIndexation() {
	veilleIndexationEcrit.Lock()
	defer veilleIndexationEcrit.Unlock()
	veilleIndexationFiches = map[string]time.Time{}
}

func sonderPourIndexation() bool {
	cfg := readEmbeddingConfig()
	if !cfg.Enabled || memLocked() || !embeddingEncoderReady(cfg) {
		return false
	}
	root, err := filepath.Abs(memoryDir())
	if err != nil {
		return false
	}
	plancher, err := plusRecentModTimeMemoire(root)
	if err != nil {
		return false
	}
	e := etatVeilleIndexation{
		encodeurPret: true,
		plancher:     plancher,
		calme:        time.Since(plancher) >= veilleIndexationCalme,
		traitePour:   veilleIndexationTraite(root),
	}
	embeddingCache.Lock()
	e.enCours = embeddingCache.Job.Running
	cache := embeddingCache.Indexes[root]
	embeddingCache.Unlock()
	if !veilleIndexationDoitLancer(e) {
		return false
	}
	empreinte, err := embeddingFingerprint(cfg)
	if err != nil {
		return false
	}
	docs, err := loadMemoryDocumentsFor(root, cfg)
	if err != nil {
		return false
	}
	e.indexFrais = cache != nil && indexFresh(cache, docs, empreinte)
	if !veilleIndexationDoitLancer(e) {
		return false
	}
	if !queueEmbeddingIndex(root, cfg) {
		return false
	}
	noterVeilleIndexationTraite(root, plancher)
	return true
}

func demarrerVeilleIndexation() {
	if testing.Testing() {
		return
	}
	veilleIndexationUneFois.Do(func() {
		go veillerIndexation(veilleIndexationArret)
	})
}

func veillerIndexation(arret chan struct{}) {
	t := time.NewTicker(veilleIndexationPas)
	defer t.Stop()
	for {
		select {
		case <-arret:
			return
		case <-t.C:
			sonderPourIndexation()
		}
	}
}
