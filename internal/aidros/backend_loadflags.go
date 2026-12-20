package aidros

import (
	"os"
	"path/filepath"
	"strings"
)

func loadFlagsNeedMigration() bool {
	cfg := ReadConfig()
	if !containsAny(splitArgs(cfg["EXTRA_ARGS"]), "--mlock", "--no-mmap") {
		return false
	}
	return backendUsesLoadMode()
}

func migrateLoadFlags() (string, error) {
	cfg := ReadConfig()
	args := splitArgs(cfg["EXTRA_ARGS"])
	if !containsAny(args, "--mlock", "--no-mmap") {
		return cfg["EXTRA_ARGS"], nil
	}
	joined := joinArgs(translateLoadMode(args, true))
	if err := SetConfigKey("EXTRA_ARGS", joined); err != nil {
		return "", err
	}
	if id := activePresetID(); id != "" {
		_ = migratePresetLoadFlags(id)
	}
	return joined, nil
}

func migratePresetLoadFlags(id string) error {
	path := filepath.Join(presetsDir(), id+".env")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	m := parseEnv(string(b))
	args := splitArgs(m["EXTRA_ARGS"])
	if !containsAny(args, "--mlock", "--no-mmap") {
		return nil
	}
	m["EXTRA_ARGS"] = joinArgs(translateLoadMode(args, true))
	return os.WriteFile(path, []byte(formatEnv(m)), 0o644)
}

func joinArgs(args []string) string {
	parts := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, " \t") && !strings.ContainsRune(a, '"') {
			parts[i] = `"` + a + `"`
		} else {
			parts[i] = a
		}
	}
	return strings.Join(parts, " ")
}
