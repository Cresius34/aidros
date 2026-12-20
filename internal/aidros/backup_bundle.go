package aidros

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

var backupMagic = []byte("AJBK2")

const backupBodyAAD = "ajean-backup-body"

func buildBundleTar() ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	addDir := func(prefix, dir string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				return err
			}
			hdr := &tar.Header{Name: prefix + "/" + e.Name(), Mode: 0o600, Size: int64(len(b))}
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			if _, err := tw.Write(b); err != nil {
				return err
			}
		}
		return nil
	}

	if roots, err := os.ReadDir(projectsRoot()); err == nil {
		for _, d := range roots {
			if !d.IsDir() {
				continue
			}
			if err := addDir("memory/"+d.Name(), filepath.Join(projectsRoot(), d.Name())); err != nil {
				return nil, err
			}
		}
	}
	if err := addDir("presets", presetsDir()); err != nil {
		return nil, err
	}
	cfg, _ := json.Marshal(ReadConfig())
	if err := tw.WriteHeader(&tar.Header{Name: "config.json", Mode: 0o600, Size: int64(len(cfg))}); err != nil {
		return nil, err
	}
	if _, err := tw.Write(cfg); err != nil {
		return nil, err
	}

	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildBackupBlob(v *keyVault, dek, tarData []byte) ([]byte, error) {
	kv, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	body, err := gcmSeal(dek, tarData, []byte(backupBodyAAD))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.Write(backupMagic)
	var lenbuf [4]byte
	binary.BigEndian.PutUint32(lenbuf[:], uint32(len(kv)))
	out.Write(lenbuf[:])
	out.Write(kv)
	out.Write(body)
	return out.Bytes(), nil
}

func openBackupBlob(blob []byte, secret string) ([]byte, error) {
	if !bytes.HasPrefix(blob, backupMagic) {
		return nil, fmt.Errorf("format de sauvegarde non reconnu")
	}
	rest := blob[len(backupMagic):]
	if len(rest) < 4 {
		return nil, fmt.Errorf("blob tronqué")
	}
	n := binary.BigEndian.Uint32(rest[:4])
	rest = rest[4:]
	if int(n) > len(rest) {
		return nil, fmt.Errorf("entête tronqué")
	}
	var v keyVault
	if err := json.Unmarshal(rest[:n], &v); err != nil {
		return nil, fmt.Errorf("entête illisible : %w", err)
	}
	body := rest[n:]
	dek, _, err := v.unlockWith(secret)
	if err != nil {
		dek, _, err = v.unlockWith(normalizeRecovery(secret))
	}
	if err != nil {
		return nil, fmt.Errorf("clé incorrecte")
	}
	return gcmOpen(dek, body, []byte(backupBodyAAD))
}

func restoreBundleTar(tarData []byte) error {
	if _, err := snapshotMemory("avant-restauration-relais"); err != nil {
		return fmt.Errorf("snapshot de sécurité impossible, restauration annulée : %w", err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(tarData))
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	var cfgJSON []byte
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		name := path.Clean("/" + strings.ReplaceAll(hdr.Name, "\\", "/"))[1:]
		if strings.Contains(name, "..") {
			continue
		}
		base := path.Base(name)
		switch {
		case name == "config.json":
			cfgJSON = b
		case strings.HasPrefix(name, "memory/"):
			rel := strings.TrimPrefix(name, "memory/")
			if !strings.Contains(rel, "/") {
				rel = defaultProjectSlug + "/" + rel
			}
			dst := filepath.Join(projectsRoot(), filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := memWriteFileVerified(dst, b, 0o600); err != nil {
				return err
			}
		case strings.HasPrefix(name, "presets/"):
			if err := os.MkdirAll(presetsDir(), 0o755); err != nil {
				return err
			}
			if err := memWriteFileVerified(filepath.Join(presetsDir(), base), b, 0o600); err != nil {
				return err
			}
		}
	}
	if len(cfgJSON) > 0 {
		var cfg map[string]string
		if json.Unmarshal(cfgJSON, &cfg) == nil {
			_ = WriteConfig(cfg)
		}
	}
	return nil
}
