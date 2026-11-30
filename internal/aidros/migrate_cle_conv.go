package aidros

import (
	"errors"
	"strings"
)

func errCleRecopieeDifferente(bucket, cle string) error {
	return errors.New(bucket + "/" + cle + " déplacé puis relu différent : l'ancien est gardé, le neuf retiré")
}

const cleSecoursConv = jeanConvIDAvant + suffixeNomsAvant

func cleConvEstUneSecours(cle string) bool {
	return cle == cleSecoursConv ||
		strings.HasPrefix(cle, cleSecoursConv+"/") ||
		strings.HasPrefix(cle, cleSecoursConv+".") ||
		strings.HasPrefix(cle, "d|"+cleSecoursConv)
}

func migreCleConversationMarque() (int, error) {
	n, err := deplaceCleArchive(bkChatHist, jeanConvIDAvant, aidrosConvID)
	n2, err2 := deplaceCleArchive(bkChatMeta, jeanConvIDAvant, aidrosConvID)
	n += n2
	if err == nil {
		err = err2
	}
	n3, err3 := renommePrefixeConv(bkChatPages, jeanConvIDAvant+"/", aidrosConvID+"/")
	n += n3
	if err == nil {
		err = err3
	}
	n4, err4 := renommePrefixeConv(bkToolRes, jeanConvIDAvant+".", aidrosConvID+".")
	n += n4
	if err == nil {
		err = err4
	}
	unindexArchive(jeanConvIDAvant)
	return n, err
}

func deplaceCleArchive(bucket, avant, neuf string) (int, error) {
	brut := getBytes(bucket, avant)
	if len(brut) == 0 {
		return 0, nil
	}
	if len(getBytes(bucket, neuf)) > 0 {
		if len(getBytes(bkState, cleSecoursConv)) == 0 {
			if err := putBytes(bkState, cleSecoursConv, brut); err != nil {
				return 0, err
			}
		}
		return 1, putBytes(bucket, avant, nil)
	}
	if err := putBytes(bucket, neuf, brut); err != nil {
		return 0, err
	}
	if string(getBytes(bucket, neuf)) != string(brut) {
		_ = putBytes(bucket, neuf, nil)
		return 0, errCleRecopieeDifferente(bucket, avant)
	}
	if err := putBytes(bucket, avant, nil); err != nil {
		return 1, err
	}
	return 1, nil
}

func renommePrefixeConv(bucket, depuis, vers string) (int, error) {
	var cles []string
	for _, cle := range allKeys(bucket) {
		if strings.HasPrefix(cle, depuis) && !cleConvEstUneSecours(cle) {
			cles = append(cles, cle)
		}
	}
	n := 0
	for _, cle := range cles {
		brut := getBytes(bucket, cle)
		if len(brut) == 0 {
			continue
		}
		cible := vers + strings.TrimPrefix(cle, depuis)
		if len(getBytes(bucket, cible)) > 0 {
			if err := putBytes(bucket, cle, nil); err != nil {
				return n, err
			}
			n++
			continue
		}
		if err := putBytes(bucket, cible, brut); err != nil {
			return n, err
		}
		if string(getBytes(bucket, cible)) != string(brut) {
			_ = putBytes(bucket, cible, nil)
			return n, errCleRecopieeDifferente(bucket, cle)
		}
		if err := putBytes(bucket, cle, nil); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
