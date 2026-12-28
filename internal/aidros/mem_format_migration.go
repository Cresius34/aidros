package aidros

import (
	"bytes"
	"encoding/base64"
	"errors"
)

func (v *keyVault) migrateFormat(dek []byte, secret string) (bool, error) {
	if v == nil {
		return false, errors.New("keyvault absent")
	}
	if err := v.validate(dek); err != nil {
		return false, err
	}
	next := *v
	next.Wraps = append([]vaultWrap(nil), v.Wraps...)
	check, err := base64.StdEncoding.DecodeString(next.Check)
	if err != nil {
		return false, err
	}
	plain, err := gcmOpen(dek, check, nil)
	if err != nil {
		return false, err
	}
	changed := false
	if !bytes.Equal(plain, checkPlain) {
		sealed, err := gcmSeal(dek, checkPlain, nil)
		if err != nil {
			return false, err
		}
		next.Check = base64.StdEncoding.EncodeToString(sealed)
		changed = true
	}
	for i := range next.Wraps {
		w := &next.Wraps[i]
		if !kdfParamsBornes(w.KDF) {
			continue
		}
		salt, err := base64.StdEncoding.DecodeString(w.Salt)
		if err != nil || len(salt) != memSaltLen {
			continue
		}
		box, err := base64.StdEncoding.DecodeString(w.Box)
		if err != nil || len(box) != memNonceLen+memDEKLen+vaultGCMTagLen {
			continue
		}
		for _, candidate := range []string{secret, normalizeRecovery(secret)} {
			kek := deriveKEK(candidate, salt, w.KDF.T, w.KDF.M, w.KDF.P)
			current, err := gcmOpen(kek, box, vaultWrapAAD(w.Kind))
			if err == nil && bytes.Equal(current, dek) {
				break
			}
			legacy, err := gcmOpen(kek, box, vaultWrapAADLegacy(w.Kind))
			if err != nil || !bytes.Equal(legacy, dek) {
				continue
			}
			sealed, err := gcmSeal(kek, dek, vaultWrapAAD(w.Kind))
			if err != nil {
				return false, err
			}
			w.Box = base64.StdEncoding.EncodeToString(sealed)
			changed = true
			break
		}
	}
	if err := next.validate(dek); err != nil {
		return false, err
	}
	if err := next.validateStructure(); err != nil {
		return false, err
	}
	*v = next
	return changed, nil
}
