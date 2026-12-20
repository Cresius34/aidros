package aidros

import (
	"fmt"
	"os"
	"path/filepath"
)

const marqueurNomsMarque = ".renommage-marque"

const suffixeNomsAvant = ".avant-marque"

type migrationNoms struct {
	depuis  string
	vers    string
	dossier bool
	parent  string
}

func migrationsNomsMarque() []migrationNoms {
	home := AidrosHome()
	m := []migrationNoms{
		{depuis: nomBaseAvant, vers: nomBase, parent: home},
		{depuis: ajeanUnitNameAvant + ".pid", vers: aidrosUnitName + ".pid", parent: home},
		{depuis: ajeanUnitNameAvant + ".log", vers: aidrosUnitName + ".log", parent: home},
		{depuis: jeanScriptsNomAvant, vers: aidrosScriptsNom, dossier: true, parent: home},
		{depuis: ajeanEngineLogAvant, vers: aidrosEngineLogNom, parent: home},
		{depuis: ajeanEngineTestLogAvant, vers: aidrosEngineTestLogNom, parent: home},
		{depuis: jeanDirNomAvant, vers: aidrosDirName, dossier: true, parent: projectsRoot()},
	}
	if parent := filepath.Clean(dossierTravailMode()); parent != "" && parent == filepath.Clean(home) {
		m = append(m, migrationNoms{depuis: jeanWSNomAvant, vers: aidrosWSNom, dossier: true, parent: parent})
	}
	return m
}

func migrateNomsMarque() (int, error) {
	marker := filepath.Join(AidrosHome(), marqueurNomsMarque)
	poseMarqueur := os.WriteFile(marker, []byte("en cours\n"), 0o600) == nil
	n, err := renommeNomsMarque()
	if poseMarqueur {
		if rmErr := os.Remove(marker); rmErr != nil && err == nil {
			err = fmt.Errorf("marqueur %s retiré difficilement : %w", marqueurNomsMarque, rmErr)
		}
	}
	return n, err
}

func renommeNomsMarque() (int, error) {
	n := 0
	var premiereErr error
	for _, m := range migrationsNomsMarque() {
		src := filepath.Join(m.parent, m.depuis)
		if _, err := os.Lstat(src); err != nil {
			continue
		}
		dst := filepath.Join(m.parent, m.vers)
		var err error
		if m.dossier {
			err = deplaceDossier(src, dst)
		} else {
			err = deplaceFichier(src, dst)
		}
		n++
		if err != nil && premiereErr == nil {
			premiereErr = fmt.Errorf("%s → %s : %w", m.depuis, m.vers, err)
		}
	}
	return n, premiereErr
}

func deplaceFichier(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return metDeCote(src)
	}
	if err := os.Rename(src, dst); err != nil {
		metDeCote(src)
		return err
	}
	return nil
}

func deplaceDossier(src, dst string) error {
	if _, err := os.Lstat(dst); err != nil {
		return os.Rename(src, dst)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if _, err := os.Lstat(d); err == nil {
			if cErr := metDeCote(s); cErr != nil {
				return cErr
			}
			continue
		}
		if err := os.Rename(s, d); err != nil {
			return err
		}
	}
	if reste, err := os.ReadDir(src); err == nil && len(reste) == 0 {
		return os.Remove(src)
	}
	return nil
}

func metDeCote(src string) error {
	cote := src + suffixeNomsAvant
	if _, err := os.Lstat(cote); err == nil {
		return nil
	}
	return os.Rename(src, cote)
}
