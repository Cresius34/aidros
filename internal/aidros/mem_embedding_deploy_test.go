package aidros

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPresetCheminAbsentNeEcrasePasLEncodeur(t *testing.T) {
	home := testHome(t)
	if err := os.MkdirAll(filepath.Join(home, "moteur"), 0o700); err != nil {
		t.Fatal(err)
	}
	moteur := filepath.Join(home, "moteur", "llama-server.exe")
	if err := os.WriteFile(moteur, []byte("llama-server"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := saveEmbeddingConfig(embeddingConfig{Enabled: true, Bin: moteur, Model: filepath.Join(modelsDir(), "embeddinggemma-2-Q8_0.gguf"), Port: 18081, Threads: 8}); err != nil {
		t.Fatal(err)
	}

	partout := map[string]string{"MEMORY_SYSTEM": "hybrid"}
	for _, cle := range []string{"MEMORY_EMBED_BIN", "MEMORY_EMBED_MODEL"} {
		partout[cle] = filepath.Join("..", "encoder", "llama-server.exe")
	}
	if got := readEmbeddingConfigWith(partout).Bin; got != moteur {
		t.Fatalf("un preset qui désigne un binaire absent a écrasé l'encodeur : %s au lieu de %s", got, moteur)
	}

	cheminVivant := filepath.Join(home, "encodeur-vivant.exe")
	if err := os.WriteFile(cheminVivant, []byte("llama-server"), 0o600); err != nil {
		t.Fatal(err)
	}
	vivant := map[string]string{"MEMORY_SYSTEM": "hybrid", "MEMORY_EMBED_BIN": cheminVivant}
	if got := readEmbeddingConfigWith(vivant).Bin; got != cheminVivant {
		t.Fatalf("un preset qui désigne un binaire présent devrait l'imposer : %s", got)
	}

	moteurs := map[string]string{"MEMORY_SYSTEM": "hybrid", "MEMORY_EMBED_PROVIDER": "transformers", "MEMORY_EMBED_BIN": cheminVivant}
	if got := readEmbeddingConfigWith(moteurs); got.Provider != "transformers" || got.Bin != cheminVivant {
		t.Fatalf("fournisseur et chemin du preset perdus : %+v", got)
	}
}

func readEmbeddingConfigWith(cfg map[string]string) embeddingConfig {
	return embeddingPresetConfig(readEmbeddingDefaults(), cfg)
}

func TestEncodeurPretUniquementSiLeBinaireEstLa(t *testing.T) {
	home := testHome(t)
	vivant := filepath.Join(home, "llama-server.exe")
	if err := os.WriteFile(vivant, []byte("llama-server"), 0o600); err != nil {
		t.Fatal(err)
	}
	if embeddingEncoderReady(embeddingConfig{Bin: filepath.Join(home, "absent.exe")}) {
		t.Fatal("un encodeur au binaire absent déclaré prêt")
	}
	if !embeddingEncoderReady(embeddingConfig{Bin: vivant}) {
		t.Fatal("un encodeur au binaire présent déclaré indisponible")
	}
	if !embeddingEncoderReady(embeddingConfig{Provider: "transformers", Model: home}) {
		t.Fatal("la voie Transformers ne dépend pas de llama-server")
	}
}
