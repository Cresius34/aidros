package aidros

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func validProjectSlug(slug string) bool {
	if slug == "" || slug == "." || slug == ".." || filepath.IsAbs(slug) || filepath.VolumeName(slug) != "" {
		return false
	}
	return !strings.ContainsAny(slug, `/\\:`)
}

func resolveProjectMemoryPath(path string) (string, error) {
	q := path
	rest := ""
	for {
		fi, lerr := os.Lstat(q)
		if lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			r, err := filepath.EvalSymlinks(q)
			if err != nil {
				return "", err
			}
			return filepath.Join(r, rest), nil
		}
		r, err := filepath.EvalSymlinks(q)
		if err == nil {
			return filepath.Join(r, rest), nil
		}
		if lerr == nil || !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(q)
		if parent == q {
			return "", err
		}
		rest = filepath.Join(filepath.Base(q), rest)
		q = parent
	}
}

func projectMemoryPathWithin(root, path string) (string, error) {
	if !underDir(path, root) || normPath(path) == normPath(root) {
		return "", fmt.Errorf("chemin hors du dossier mémoire")
	}
	resolvedRoot, err := resolveProjectMemoryPath(root)
	if err != nil {
		return "", err
	}
	resolvedPath, err := resolveProjectMemoryPath(path)
	if err != nil {
		return "", err
	}
	if !underDir(resolvedPath, resolvedRoot) || normPath(resolvedPath) == normPath(resolvedRoot) {
		return "", fmt.Errorf("chemin hors du dossier mémoire")
	}
	return resolvedPath, nil
}

func projectMemoryDirChecked(slug string) (string, error) {
	if slug == "" {
		slug = defaultProjectSlug
	}
	if !validProjectSlug(slug) {
		return "", fmt.Errorf("slug de projet invalide")
	}
	root := projectsRoot()
	dir := filepath.Join(root, slug)
	if !underDir(dir, root) || normPath(dir) == normPath(root) {
		return "", fmt.Errorf("slug de projet hors de la racine mémoire")
	}
	home, err := resolveProjectMemoryPath(AidrosHome())
	if err != nil {
		return "", err
	}
	resolvedRoot, err := resolveProjectMemoryPath(root)
	if err != nil {
		return "", err
	}
	if !underDir(resolvedRoot, home) || normPath(resolvedRoot) == normPath(home) {
		return "", fmt.Errorf("racine mémoire hors du dossier Aidros")
	}
	resolvedDir, err := resolveProjectMemoryPath(dir)
	if err != nil {
		return "", err
	}
	if !underDir(resolvedDir, resolvedRoot) || normPath(resolvedDir) == normPath(resolvedRoot) {
		return "", fmt.Errorf("dossier du projet hors de la racine mémoire")
	}
	return resolvedDir, nil
}
