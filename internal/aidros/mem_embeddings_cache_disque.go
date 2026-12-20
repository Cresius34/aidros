package aidros

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const dossierCacheMemoire = ".memcache"

const fichierCacheMemoire = "embeddings.json"

const millésimeCacheMemoire = "aidros-memoire-cache-1"

type cacheMemoireSurDisque struct {
	Millésime   string               `json:"millesime"`
	Fingerprint string               `json:"fingerprint"`
	Hashes      map[string]string    `json:"hashes"`
	Vectors     map[string][]float32 `json:"vecteurs"`
	Updated     time.Time            `json:"actualise"`
	Anneau      string               `json:"anneau,omitempty"`
}

const anneauComplet = "index complet"

func anneauAprès(n int) string { return fmt.Sprintf("anneau après %d fragments", n) }

func cheminCacheMemoire(root string) string {
	return filepath.Join(root, dossierCacheMemoire, fichierCacheMemoire)
}

func ecrireCacheMemoire(root string, idx *embeddingIndex, anneau string) error {
	if idx == nil || memLocked() {
		return nil
	}
	if len(idx.Vectors) == 0 {
		return nil
	}
	plaine, err := json.Marshal(cacheMemoireSurDisque{
		Millésime:   millésimeCacheMemoire,
		Fingerprint: idx.Fingerprint,
		Hashes:      idx.Hashes,
		Vectors:     idx.Vectors,
		Updated:     idx.Updated,
		Anneau:      anneau,
	})
	if err != nil {
		return fmt.Errorf("cache mémoire en JSON : %w", err)
	}
	blob, err := encodeMemContent(plaine)
	if err != nil {
		return fmt.Errorf("chiffrement du cache mémoire : %w", err)
	}
	if err := memWriteFileAtomic(cheminCacheMemoire(root), blob, 0o600); err != nil {
		return fmt.Errorf("écriture du cache mémoire : %w", err)
	}
	return nil
}

func lireCacheMemoire(root, fingerprint string) *embeddingIndex {
	if memLocked() {
		return nil
	}
	blob, err := os.ReadFile(cheminCacheMemoire(root))
	if err != nil {
		return nil
	}
	plaine, err := decodeMemContent(blob)
	if err != nil {
		return nil
	}
	var cache cacheMemoireSurDisque
	if err := json.Unmarshal(plaine, &cache); err != nil {
		return nil
	}
	if cache.Millésime != millésimeCacheMemoire || cache.Fingerprint != fingerprint {
		return nil
	}
	if len(cache.Vectors) == 0 || cache.Hashes == nil {
		return nil
	}
	return &embeddingIndex{
		Fingerprint: cache.Fingerprint,
		Hashes:      cache.Hashes,
		Vectors:     cache.Vectors,
		Updated:     cache.Updated,
		Complet:     cache.Anneau == anneauComplet,
	}
}

func effacerCacheMemoire(root string) {
	if err := os.Remove(cheminCacheMemoire(root)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return
	}
}

func effacerCachesMemoireSurDisque() {
	roots, err := os.ReadDir(projectsRoot())
	if err != nil {
		return
	}
	for _, d := range roots {
		if !d.IsDir() {
			continue
		}
		effacerCacheMemoire(filepath.Join(projectsRoot(), d.Name()))
	}
}
