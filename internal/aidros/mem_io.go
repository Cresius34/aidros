package aidros

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var errMemLocked = errors.New("page chiffrée, mémoire verrouillée")

func memEncActive() bool {
	switch strings.ToLower(strings.TrimSpace(ReadConfig()["MEM_ENCRYPTED"])) {
	case "1", "on", "true", "yes", "oui":
		return true
	}
	return false
}

func decodeMemContent(raw []byte) ([]byte, error) {
	if !looksEncrypted(raw) {
		return raw, nil
	}
	dek, err := currentDEK()
	if err != nil {
		return nil, errMemLocked
	}
	return decPage(dek, raw)
}

func memReadPage(name string) ([]byte, error) {
	p, err := safeMemPath(name)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return decodeMemContent(raw)
}

//lint:ignore U1000 débranché CHEZ NOUS à la mémoire par projet, pas par l'amont : en v0.20.1 il était appelé deux fois par chat_memory.go (L98, L138, mesuré), aujourd'hui ces deux lignes appellent memPageTextIn(root, name), qui prend la racine du projet en argument. Cette version sans racine ne peut plus savoir dans quel projet lire ; elle reste pour les appelants hors projet.
func memPageText(name string) (string, bool) {
	b, err := memReadPage(name)
	if err != nil {
		return "", false
	}
	return string(b), true
}

func memPageTextIn(root, name string) (string, bool) {
	if filepath.Base(name) != name {
		return "", false
	}
	fi, err := os.Lstat(filepath.Join(root, name))
	if err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	raw, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		return "", false
	}
	b, err := decodeMemContent(raw)
	return string(b), err == nil
}

func encodeMemContent(plain []byte) ([]byte, error) {
	if !memEncActive() {
		return plain, nil
	}
	dek, err := currentDEK()
	if err != nil {
		return nil, errMemLocked
	}
	return encPage(dek, plain)
}

func writeMemFile(name string, plain []byte) error {
	p, err := safeMemPath(name)
	if err != nil {
		return err
	}
	out, err := encodeMemContent(plain)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if old, err := os.ReadFile(p); err == nil {
		_ = memWriteFileAtomic(p+".bak", old, 0o600)
	}
	return memWriteFileVerified(p, out, 0o600)
}
