package aidros

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	slugMoeAvant    = "moe-ajean"
	slugMoeNeuf     = "moe-aidros"
	marqueurSlugMoe = ".renommage-slug-projet"

	champProjetAvant = `"project":"` + slugMoeAvant + `"`
	champProjetNeuf  = `"project":"` + slugMoeNeuf + `"`
)

func migreSlugProjetMoe() (int, error) {
	marqueur := filepath.Join(AidrosHome(), marqueurSlugMoe)
	poseMarqueur := os.WriteFile(marqueur, []byte("en cours\n"), 0o600) == nil
	n, err := renommeSlugProjetMoe()
	if poseMarqueur {
		if rmErr := os.Remove(marqueur); rmErr != nil && !os.IsNotExist(rmErr) && err == nil {
			err = fmt.Errorf("marqueur %s retiré difficilement : %w", marqueurSlugMoe, rmErr)
		}
	}
	return n, err
}

func renommeSlugProjetMoe() (int, error) {
	avant := projectMemoryDir(slugMoeAvant)
	neuf := projectMemoryDir(slugMoeNeuf)
	_, errAvant := os.Lstat(avant)
	_, errNeuf := os.Lstat(neuf)
	if errAvant == nil && errNeuf == nil {
		return 0, fmt.Errorf("les deux dossiers %s et %s existent : la base n'a pas été touchée, vide l'un des deux puis relance", slugMoeAvant, slugMoeNeuf)
	}
	n := 0
	if errAvant == nil {
		if err := deplaceDossier(avant, neuf); err != nil {
			return 0, fmt.Errorf("dossier %s → %s : %w", slugMoeAvant, slugMoeNeuf, err)
		}
		if _, err := os.Lstat(avant); err == nil {
			return 0, fmt.Errorf("dossier %s encore en place après la fusion dans %s : rien n'a été déplacé dans la base, à rejouer à la main", slugMoeAvant, slugMoeNeuf)
		}
		n++
	}
	if n == 0 && !basePorteLeSlugMoeAvant() {
		return 0, nil
	}

	rn, err := migreRegistreProjetMoe()
	n += rn
	if err != nil {
		return n, err
	}

	rn, err = migreClesSuiviProjetMoe()
	n += rn
	if err != nil {
		return n, err
	}

	rn, err = migreChampsProjetMoe()
	n += rn
	return n, err
}

func basePorteLeSlugMoeAvant() bool {
	if getStr(bkState, stActiveProjectKey) == slugMoeAvant {
		return true
	}
	for _, p := range listProjects() {
		if p.Slug == slugMoeAvant {
			return true
		}
	}
	for _, cle := range allKeys(bkTracker) {
		if cle == slugMoeAvant || strings.HasPrefix(cle, slugMoeAvant+"/") {
			return true
		}
	}
	for _, bucket := range []string{bkChatHist, bkChatMeta, bkTasks} {
		for _, cle := range allKeys(bucket) {
			if strings.Contains(string(getBytes(bucket, cle)), champProjetAvant) {
				return true
			}
		}
	}
	return false
}

func migreRegistreProjetMoe() (int, error) {
	n := 0
	list := listProjects()
	trouve := false
	for i := range list {
		if list[i].Slug != slugMoeAvant {
			continue
		}
		if trouve {
			return n, fmt.Errorf("deux projets portent le slug %s : registre à trier à la main", slugMoeAvant)
		}
		trouve = true
		list[i].Slug = slugMoeNeuf
	}
	if trouve {
		if err := saveProjects(list); err != nil {
			return n, fmt.Errorf("registre des projets : %w", err)
		}
		n++
	}
	if getStr(bkState, stActiveProjectKey) == slugMoeAvant {
		if err := setActiveProject(slugMoeNeuf); err != nil {
			return n, fmt.Errorf("projet actif : %w", err)
		}
		n++
	}
	return n, nil
}

func migreClesSuiviProjetMoe() (int, error) {
	n := 0
	var cles []string
	for _, cle := range allKeys(bkTracker) {
		if cle == slugMoeAvant || strings.HasPrefix(cle, slugMoeAvant+"/") {
			cles = append(cles, cle)
		}
	}
	for _, cle := range cles {
		brut := getBytes(bkTracker, cle)
		if len(brut) == 0 {
			continue
		}
		cible := slugMoeNeuf + strings.TrimPrefix(cle, slugMoeAvant)
		if len(getBytes(bkTracker, cible)) > 0 {
			if err := putBytes(bkTracker, cle, nil); err != nil {
				return n, err
			}
			n++
			continue
		}
		if err := putBytes(bkTracker, cible, brut); err != nil {
			return n, err
		}
		if string(getBytes(bkTracker, cible)) != string(brut) {
			_ = putBytes(bkTracker, cible, nil)
			return n, errCleRecopieeDifferente(bkTracker, cle)
		}
		if err := putBytes(bkTracker, cle, nil); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func migreChampsProjetMoe() (int, error) {
	n := 0
	for _, bucket := range []string{bkChatHist, bkChatMeta, bkTasks} {
		c, err := remplaceChampProjetDansBucket(bucket)
		n += c
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func remplaceChampProjetDansBucket(bucket string) (int, error) {
	n := 0
	for _, cle := range allKeys(bucket) {
		brut := getBytes(bucket, cle)
		if len(brut) == 0 {
			continue
		}
		if !looksEncrypted(brut) {
			if !strings.Contains(string(brut), champProjetAvant) {
				continue
			}
			transforme := strings.ReplaceAll(string(brut), champProjetAvant, champProjetNeuf)
			if err := putBytes(bucket, cle, []byte(transforme)); err != nil {
				return n, err
			}
			n++
			continue
		}
		clair, ok := getStoreBytes(bucket, cle)
		if !ok {
			return n, fmt.Errorf("%s/%s est chiffré et la mémoire est verrouillée : à rejouer déverrouillée", bucket, cle)
		}
		if !strings.Contains(string(clair), champProjetAvant) {
			continue
		}
		transforme := strings.ReplaceAll(string(clair), champProjetAvant, champProjetNeuf)
		if err := putStoreBytes(bucket, cle, []byte(transforme)); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
