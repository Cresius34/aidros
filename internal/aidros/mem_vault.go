package aidros

import (
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	wrapPassword = "password"
	wrapRecovery = "recovery"
)

var checkPlain = []byte("ajean-memoire-ok-v1")

type kekParams struct {
	T uint32 `json:"t"`
	M uint32 `json:"m"`
	P uint8  `json:"p"`
}

type vaultWrap struct {
	Kind  string    `json:"kind"`
	Label string    `json:"label"`
	Salt  string    `json:"salt"`
	KDF   kekParams `json:"kdf"`
	Box   string    `json:"box"`
}

type keyVault struct {
	V     int         `json:"v"`
	Check string      `json:"check"`
	Wraps []vaultWrap `json:"wraps"`
}

func vaultWrapAAD(kind string) []byte { return []byte("ajean-vault/" + kind) }

func vaultPathPrimary() string { return filepath.Join(AidrosHome(), ".keyvault") }
func vaultPathBackup() string  { return filepath.Join(AidrosHome(), ".keyvault.bak") }

const vaultDBKey = "mem_keyvault"

var (
	memKeyMu sync.RWMutex
	memDEK   []byte
)

func memUnlocked() bool {
	memKeyMu.RLock()
	defer memKeyMu.RUnlock()
	return memDEK != nil
}

func memLocked() bool { return memEncActive() && !memUnlocked() }

func setMemDEK(dek []byte) {
	memKeyMu.Lock()
	memDEK = append([]byte(nil), dek...)
	memKeyMu.Unlock()
}

func clearMemDEK() {
	memKeyMu.Lock()
	for i := range memDEK {
		memDEK[i] = 0
	}
	memDEK = nil
	memKeyMu.Unlock()
	clearEmbeddingCache()
}

func currentDEK() ([]byte, error) {
	memKeyMu.RLock()
	defer memKeyMu.RUnlock()
	if memDEK == nil {
		return nil, errors.New("mémoire verrouillée — aucune clé chargée")
	}
	return append([]byte(nil), memDEK...), nil
}

func newVault() (*keyVault, []byte, error) {
	dek, err := randBytes(memDEKLen)
	if err != nil {
		return nil, nil, err
	}
	check, err := gcmSeal(dek, checkPlain, nil)
	if err != nil {
		return nil, nil, err
	}
	return &keyVault{V: 1, Check: base64.StdEncoding.EncodeToString(check)}, dek, nil
}

func (v *keyVault) addSecretWrap(dek []byte, kind, label, secret string) error {
	salt, err := randBytes(memSaltLen)
	if err != nil {
		return err
	}
	kp := kekParams{T: argonTime, M: argonMemory, P: argonThreads}
	kek := deriveKEK(secret, salt, kp.T, kp.M, kp.P)
	box, err := gcmSeal(kek, dek, vaultWrapAAD(kind))
	if err != nil {
		return err
	}
	w := vaultWrap{
		Kind:  kind,
		Label: label,
		Salt:  base64.StdEncoding.EncodeToString(salt),
		KDF:   kp,
		Box:   base64.StdEncoding.EncodeToString(box),
	}
	for i := range v.Wraps {
		if v.Wraps[i].Kind == kind && v.Wraps[i].Label == label {
			v.Wraps[i] = w
			return nil
		}
	}
	v.Wraps = append(v.Wraps, w)
	return nil
}

func (v *keyVault) unlockWith(secret string) ([]byte, string, error) {
	if len(v.Wraps) == 0 {
		return nil, "", errors.New("keyvault sans aucun wrap")
	}
	for _, w := range v.Wraps {
		salt, err := base64.StdEncoding.DecodeString(w.Salt)
		if err != nil {
			continue
		}
		box, err := base64.StdEncoding.DecodeString(w.Box)
		if err != nil {
			continue
		}
		kek := deriveKEK(secret, salt, w.KDF.T, w.KDF.M, w.KDF.P)
		dek, err := gcmOpen(kek, box, vaultWrapAAD(w.Kind))
		if err != nil {
			continue
		}
		if err := v.validate(dek); err != nil {
			continue
		}
		return dek, w.Kind, nil
	}
	return nil, "", errors.New("secret incorrect (aucun wrap ne correspond)")
}

func (v *keyVault) validate(dek []byte) error {
	check, err := base64.StdEncoding.DecodeString(v.Check)
	if err != nil {
		return err
	}
	got, err := gcmOpen(dek, check, nil)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(got, checkPlain) != 1 {
		return errors.New("témoin du keyvault invalide")
	}
	return nil
}

func (v *keyVault) hasKind(kind string) bool {
	for _, w := range v.Wraps {
		if w.Kind == kind {
			return true
		}
	}
	return false
}

func saveVault(v *keyVault) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var errs []string
	okAny := false
	if err := os.MkdirAll(memoryDir(), 0o755); err == nil {
		if err := memWriteFileAtomic(vaultPathPrimary(), data, 0o600); err == nil {
			okAny = true
		} else {
			errs = append(errs, "primaire: "+err.Error())
		}
	} else {
		errs = append(errs, "memoryDir: "+err.Error())
	}
	if err := memWriteFileAtomic(vaultPathBackup(), data, 0o600); err == nil {
		okAny = true
	} else {
		errs = append(errs, "backup: "+err.Error())
	}
	if err := putBytes(bkState, vaultDBKey, data); err == nil {
		okAny = true
	} else {
		errs = append(errs, "db: "+err.Error())
	}
	if !okAny {
		return fmt.Errorf("aucune copie du keyvault écrite : %s", strings.Join(errs, " ; "))
	}
	return nil
}

func loadVault() (*keyVault, error) {
	sources := []func() ([]byte, error){
		func() ([]byte, error) { return os.ReadFile(vaultPathPrimary()) },
		func() ([]byte, error) { return os.ReadFile(vaultPathBackup()) },
		func() ([]byte, error) {
			b := getBytes(bkState, vaultDBKey)
			if len(b) == 0 {
				return nil, os.ErrNotExist
			}
			return b, nil
		},
	}
	var found *keyVault
	anyPresent := false
	healthy := 0
	for _, src := range sources {
		b, err := src()
		if err != nil || len(b) == 0 {
			continue
		}
		anyPresent = true
		var v keyVault
		if json.Unmarshal(b, &v) == nil && v.V > 0 && len(v.Wraps) > 0 {
			healthy++
			if found == nil {
				vv := v
				found = &vv
			}
		}
	}
	if found == nil {
		if anyPresent {
			return nil, errors.New("keyvault présent mais illisible dans toutes les copies")
		}
		return nil, nil
	}
	if healthy < 3 {
		_ = saveVault(found)
	}
	return found, nil
}

func vaultExists() bool {
	v, _ := loadVault()
	return v != nil
}

func removeVault() {
	os.Remove(vaultPathPrimary())
	os.Remove(vaultPathBackup())
	putBytes(bkState, vaultDBKey, nil)
}

var recoveryEnc = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

func newRecoveryKey() (string, error) {
	raw, err := randBytes(20)
	if err != nil {
		return "", err
	}
	s := recoveryEnc.EncodeToString(raw)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		b.WriteRune(r)
	}
	return b.String(), nil
}

func normalizeRecovery(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.NewReplacer("-", "", " ", "", "\t", "").Replace(s)
	return s
}
