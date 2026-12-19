package aidros

import (
	"os"
	"runtime"
)

const sousDossierDonnees = "data"

func dataDirs() []string {
	return []string{AidrosHome(), backendsDir(), binDir(), presetsDir(), memoryDir(), modelsDir(), workspaceDir(), scriptsDir()}
}

func defaultConfig() map[string]string {
	host := "0.0.0.0"
	if runtime.GOOS == "windows" {
		host = "127.0.0.1"
	}
	return map[string]string{
		"PORT":   "8080",
		"HOST":   host,
		"CTX":    "32768",
		"BATCH":  "2048",
		"UBATCH": "512",
		"NGL":    "999",
	}
}

func provisionDataDir() error {
	for _, d := range dataDirs() {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if len(ReadConfig()) > 0 {
		return nil
	}
	return WriteConfig(defaultConfig())
}
