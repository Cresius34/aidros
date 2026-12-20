//go:build linux

package aidros

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

func moeEngineDir() string { return filepath.Join(moeSrcDir(), "engine-cuda12") }

func moePrepareEngine() error {
	if moeEngineInstalled() == moeEngineAsset {
		return nil
	}
	dir := moeEngineDir()
	if _, err := os.Stat(dir); err != nil {
		return err
	}
	zp, err := moeFetch(moeEngineAsset)
	if err != nil {
		return err
	}
	z, err := zip.OpenReader(zp)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		name := filepath.Base(f.Name)
		if name != "strata" && name != "strata-vision" && name != "BUILD.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		tmp := filepath.Join(dir, name+".new")
		w, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err == nil {
			_, err = io.Copy(w, rc)
			if cerr := w.Close(); err == nil {
				err = cerr
			}
		}
		rc.Close()
		if err != nil {
			_ = os.Remove(tmp)
			return err
		}
		if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return os.WriteFile(moeEngineMarker(), []byte(moeEngineAsset+"\n"), 0o644)
}

func moeEnsureEngine() error {
	if moeEngineInstalled() == moeEngineAsset {
		return nil
	}
	dir := moeEngineDir()
	if _, err := os.Stat(dir); err != nil {
		return err
	}
	return moePrepareEngine()
}

func moeRunInstaller(family, quant string, env moeEnv, pre string) error {
	args := []string{"setup.sh", "--setup", "--yes", "--no-start", "--no-browser",
		"--family", family, "--model", quant,
		"--context", "131072", "--vision", "gpu",
		"--cuda", "12", "--prebuilt", pre + string(os.PathSeparator),
		"--data-dir", moeDataDir(),
		"--gpu", strconv.Itoa(env.Main),
	}
	args = append(args, "--low-ram", "off")
	return runStepEnv("installation du moteur", moeSrcDir(),
		"CUDA_DEVICE_ORDER=PCI_BUS_ID\x00PYTHONUNBUFFERED=1", "bash", args...)
}

func moeVenvPython(srcDir string) string { return filepath.Join(srcDir, ".venv", "bin", "python") }

const aidrosLanceurMoteur = "aidros-moe"

func moeWriteLauncher(srcDir, py string) (string, []string, error) {
	p := filepath.Join(moeHome(), aidrosLanceurMoteur)
	body := "#!/bin/sh\n# Aidros MoE : serveur du moteur MoE d'Aidros (lancé par aidros serve)\n" +
		"cd '" + srcDir + "' && exec '" + py + "' '" + filepath.Join(srcDir, "serve", "server.py") + "' --engine strata \"$@\"\n"
	if err := os.WriteFile(p+".new", []byte(body), 0o755); err != nil {
		return "", nil, err
	}
	if err := os.Rename(p+".new", p); err != nil {
		return "", nil, err
	}
	return p, nil, nil
}

func moeAlias(target, name string) string {
	dir := filepath.Join(moeHome(), "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return target
	}
	link := filepath.Join(dir, name)
	tmp := link + ".new"
	_ = os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return target
	}
	if err := os.Rename(tmp, link); err != nil {
		_ = os.Remove(tmp)
		return target
	}
	return link
}
