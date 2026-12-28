package aidros

import (
	"bytes"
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

var (
	checkPlain       = []byte("aidros-memoire-ok-v2")
	checkPlainLegacy = []byte("ajean-memoire-ok-v1")
)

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

func vaultWrapAAD(kind string) []byte { return []byte("aidros-vault/v2/" + kind) }

func vaultWrapAADLegacy(kind string) []byte { return []byte("ajean-vault/" + kind) }

func validVaultCheckLength(n int) bool {
	return n == memNonceLen+len(checkPlain)+vaultGCMTagLen ||
		n == memNonceLen+len(checkPlainLegacy)+vaultGCMTagLen
}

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
	if len(v.Wraps) > vaultMaxWraps {
		return nil, "", errors.New("keyvault avec trop de wraps")
	}
	for _, w := range v.Wraps {
		if w.Kind == "" || !kdfParamsBornes(w.KDF) {
			continue
		}
		if len(w.Salt) > base64.StdEncoding.EncodedLen(memSaltLen) || len(w.Box) > base64.StdEncoding.EncodedLen(memNonceLen+memDEKLen+vaultGCMTagLen) {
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
		kek := deriveKEK(secret, salt, w.KDF.T, w.KDF.M, w.KDF.P)
		dek, err := gcmOpen(kek, box, vaultWrapAAD(w.Kind))
		if err != nil {
			dek, err = gcmOpen(kek, box, vaultWrapAADLegacy(w.Kind))
		}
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
	if len(v.Check) > base64.StdEncoding.EncodedLen(memNonceLen+len(checkPlain)+vaultGCMTagLen) &&
		len(v.Check) > base64.StdEncoding.EncodedLen(memNonceLen+len(checkPlainLegacy)+vaultGCMTagLen) {
		return errors.New("temoin du keyvault trop long")
	}
	check, err := base64.StdEncoding.DecodeString(v.Check)
	if err != nil {
		return err
	}
	if !validVaultCheckLength(len(check)) {
		return errors.New("temoin du keyvault invalide")
	}
	got, err := gcmOpen(dek, check, nil)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(got, checkPlain) != 1 && subtle.ConstantTimeCompare(got, checkPlainLegacy) != 1 {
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

const (
	vaultMaxWraps      = 32
	vaultMaxKDFTime    = 16
	vaultMaxKDFMemory  = 256 * 1024
	vaultMaxKDFThreads = 16
	vaultGCMTagLen     = 16
)

var (
	errVaultUnreadable = errors.New("keyvault présent mais illisible dans toutes les copies")
	errVaultDivergent  = errors.New("copies du keyvault divergentes et non validables")
)

func kdfParamsBornes(k kekParams) bool {
	t, m, p := k.T, k.M, k.P
	if t == 0 {
		t = argonTime
	}
	if m == 0 {
		m = argonMemory
	}
	if p == 0 {
		p = argonThreads
	}
	return t <= vaultMaxKDFTime && m <= vaultMaxKDFMemory && p <= vaultMaxKDFThreads
}

func (v *keyVault) validateStructure() error {
	if v == nil || v.V != 1 {
		return errors.New("keyvault de version invalide")
	}
	if len(v.Wraps) == 0 || len(v.Wraps) > vaultMaxWraps {
		return errors.New("keyvault avec nombre de wraps invalide")
	}
	if len(v.Check) > base64.StdEncoding.EncodedLen(memNonceLen+len(checkPlain)+vaultGCMTagLen) &&
		len(v.Check) > base64.StdEncoding.EncodedLen(memNonceLen+len(checkPlainLegacy)+vaultGCMTagLen) {
		return errors.New("temoin du keyvault trop long")
	}
	check, err := base64.StdEncoding.DecodeString(v.Check)
	if err != nil || !validVaultCheckLength(len(check)) {
		return errors.New("temoin du keyvault invalide")
	}
	for _, w := range v.Wraps {
		if w.Kind == "" || !kdfParamsBornes(w.KDF) {
			return errors.New("wrap du keyvault invalide")
		}
		if len(w.Salt) > base64.StdEncoding.EncodedLen(memSaltLen) {
			return errors.New("sel du keyvault trop long")
		}
		salt, err := base64.StdEncoding.DecodeString(w.Salt)
		if err != nil || len(salt) != memSaltLen {
			return errors.New("sel du keyvault invalide")
		}
		if len(w.Box) > base64.StdEncoding.EncodedLen(memNonceLen+memDEKLen+vaultGCMTagLen) {
			return errors.New("wrap du keyvault trop long")
		}
		box, err := base64.StdEncoding.DecodeString(w.Box)
		if err != nil || len(box) != memNonceLen+memDEKLen+vaultGCMTagLen {
			return errors.New("wrap du keyvault invalide")
		}
	}
	return nil
}

func readVaultCopies() ([]*keyVault, bool) {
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
	var copies []*keyVault
	anyPresent := false
	for _, src := range sources {
		b, err := src()
		if err != nil || len(b) == 0 {
			continue
		}
		anyPresent = true
		var v keyVault
		if json.Unmarshal(b, &v) != nil || v.validateStructure() != nil {
			continue
		}
		copies = append(copies, &v)
	}
	return copies, anyPresent
}

type vaultCopyGroup struct {
	vault     *keyVault
	canonical []byte
	count     int
}

func groupVaultCopies(copies []*keyVault) []vaultCopyGroup {
	var groups []vaultCopyGroup
	for _, v := range copies {
		canonical, err := json.Marshal(v)
		if err != nil {
			continue
		}
		found := false
		for i := range groups {
			if bytes.Equal(groups[i].canonical, canonical) {
				groups[i].count++
				found = true
				break
			}
		}
		if !found {
			groups = append(groups, vaultCopyGroup{vault: v, canonical: canonical, count: 1})
		}
	}
	return groups
}

func majorityVaultCopy(groups []vaultCopyGroup) (*keyVault, bool) {
	var found *keyVault
	for _, g := range groups {
		if g.count < 2 {
			continue
		}
		if found != nil {
			return nil, false
		}
		found = g.vault
	}
	return found, found != nil
}

func loadVault() (*keyVault, error) {
	copies, anyPresent := readVaultCopies()
	var found *keyVault
	var foundCanonical []byte
	healthy := 0
	divergent := false
	dek, dekErr := currentDEK()
	for _, v := range copies {
		if dekErr == nil && v.validate(dek) != nil {
			continue
		}
		canonical, err := json.Marshal(v)
		if err != nil {
			continue
		}
		healthy++
		if found == nil {
			found = v
			foundCanonical = canonical
		} else if !bytes.Equal(canonical, foundCanonical) {
			divergent = true
		}
	}
	if found == nil {
		if anyPresent {
			return nil, errVaultUnreadable
		}
		return nil, nil
	}
	if divergent {
		if dekErr != nil {
			return nil, errVaultDivergent
		}
		var validGroups []vaultCopyGroup
		for _, g := range groupVaultCopies(copies) {
			if g.vault.validate(dek) == nil {
				validGroups = append(validGroups, g)
			}
		}
		majority, ok := majorityVaultCopy(validGroups)
		if !ok {
			return nil, errVaultDivergent
		}
		found = majority
	}
	if healthy < 3 && !divergent && dekErr == nil {
		_ = saveVault(found)
	}
	return found, nil
}

func unlockVault(secret string) (*keyVault, []byte, string, error) {
	copies, anyPresent := readVaultCopies()
	if len(copies) == 0 {
		if anyPresent {
			return nil, nil, "", errVaultUnreadable
		}
		return nil, nil, "", nil
	}
	copyCount := len(copies)
	groups := groupVaultCopies(copies)
	divergent := len(groups) > 1
	if divergent {
		majority, ok := majorityVaultCopy(groups)
		if !ok {
			return nil, nil, "", errVaultDivergent
		}
		copies = []*keyVault{majority}
	}
	var lastErr error
	for _, v := range copies {
		dek, kind, err := v.unlockWith(secret)
		if err != nil {
			dek, kind, err = v.unlockWith(normalizeRecovery(secret))
		}
		if err == nil {
			if !divergent && copyCount < 3 {
				_ = saveVault(v)
			}
			return v, dek, kind, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("secret incorrect (aucun wrap ne correspond)")
	}
	return nil, nil, "", lastErr
}

func vaultExists() bool {
	_, anyPresent := readVaultCopies()
	return anyPresent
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
