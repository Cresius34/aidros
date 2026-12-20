//go:build !linux && !windows

package aidros

import (
	"fmt"
	"path/filepath"
)

const moeOtherPlatform = "moteur MoE disponible uniquement sous Linux et Windows"

func moeEngineDir() string { return filepath.Join(moeSrcDir(), "engine-cuda12") }

func moePrepareEngine() error { return fmt.Errorf("%s", moeOtherPlatform) }

func moeEnsureEngine() error { return fmt.Errorf("%s", moeOtherPlatform) }

func moeRunInstaller(family, quant string, env moeEnv, pre string) error {
	return fmt.Errorf("%s", moeOtherPlatform)
}

func moeVenvPython(srcDir string) string { return filepath.Join(srcDir, ".venv", "bin", "python") }

func moeWriteLauncher(srcDir, py string) (string, []string, error) {
	return "", nil, fmt.Errorf("%s", moeOtherPlatform)
}

func moeAlias(target, name string) string { return target }
