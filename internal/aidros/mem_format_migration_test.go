package aidros

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func legacyPageBlob(t *testing.T, dek, plain []byte) []byte {
	t.Helper()
	sealed, err := gcmSeal(dek, plain, memPageMagicLegacy)
	if err != nil {
		t.Fatal(err)
	}
	return append(append([]byte(nil), memPageMagicLegacy...), sealed...)
}

func legacyVaultForFormatTest(t *testing.T, secret string) (*keyVault, []byte) {
	t.Helper()
	dek, err := randBytes(memDEKLen)
	if err != nil {
		t.Fatal(err)
	}
	check, err := gcmSeal(dek, checkPlainLegacy, nil)
	if err != nil {
		t.Fatal(err)
	}
	salt, err := randBytes(memSaltLen)
	if err != nil {
		t.Fatal(err)
	}
	kp := kekParams{T: argonTime, M: argonMemory, P: argonThreads}
	kek := deriveKEK(secret, salt, kp.T, kp.M, kp.P)
	box, err := gcmSeal(kek, dek, vaultWrapAADLegacy(wrapPassword))
	if err != nil {
		t.Fatal(err)
	}
	v := &keyVault{
		V:     1,
		Check: base64.StdEncoding.EncodeToString(check),
		Wraps: []vaultWrap{{
			Kind:  wrapPassword,
			Label: "principal",
			Salt:  base64.StdEncoding.EncodeToString(salt),
			KDF:   kp,
			Box:   base64.StdEncoding.EncodeToString(box),
		}},
	}
	return v, dek
}

func TestLegacyPageFormatReadsAndMigrates(t *testing.T) {
	testHome(t)
	dek, err := randBytes(memDEKLen)
	if err != nil {
		t.Fatal(err)
	}
	setMemDEK(dek)
	t.Cleanup(clearMemDEK)
	plain := []byte("legacy page content")
	legacy := legacyPageBlob(t, dek, plain)
	if !looksEncrypted(legacy) || hasCurrentMemPageMagic(legacy) {
		t.Fatal("legacy page detection is incorrect")
	}
	got, err := decPage(dek, legacy)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("legacy page did not decrypt: %v", err)
	}
	dir := filepath.Join(projectsRoot(), aidrosDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "legacy.md")
	if err := os.WriteFile(p, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := reencryptPlaintextPages(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !hasCurrentMemPageMagic(raw) {
		t.Fatal("page was not rewritten with the current magic")
	}
	got, err = decPage(dek, raw)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("migrated page content changed: %v", err)
	}
	backup, err := os.ReadFile(p + ".bak")
	if err != nil || !bytes.Equal(backup, legacy) {
		t.Fatalf("legacy backup was not preserved: %v", err)
	}
}

func TestLegacyBucketFormatMigrates(t *testing.T) {
	testHome(t)
	dek, err := randBytes(memDEKLen)
	if err != nil {
		t.Fatal(err)
	}
	setMemDEK(dek)
	t.Cleanup(clearMemDEK)
	if err := SetConfigKey("MEM_ENCRYPTED", "1"); err != nil {
		t.Fatal(err)
	}
	plain := []byte(`{"secret":true}`)
	legacy := legacyPageBlob(t, dek, plain)
	if err := putBytes(bkChatHist, "legacy", legacy); err != nil {
		t.Fatal(err)
	}
	if err := reencryptBucket(bkChatHist); err != nil {
		t.Fatal(err)
	}
	raw := getBytes(bkChatHist, "legacy")
	if !hasCurrentMemPageMagic(raw) {
		t.Fatal("bucket value was not rewritten with the current magic")
	}
	got, err := decPage(dek, raw)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("migrated bucket content changed: %v", err)
	}
}

func TestLegacyVaultFormatReadsAndMigrates(t *testing.T) {
	v, dek := legacyVaultForFormatTest(t, "pw")
	if err := v.validateStructure(); err != nil {
		t.Fatal(err)
	}
	got, kind, err := v.unlockWith("pw")
	if err != nil || kind != wrapPassword || !bytes.Equal(got, dek) {
		t.Fatalf("legacy vault did not unlock: %v", err)
	}
	if _, _, err := v.unlockWith("wrong"); err == nil {
		t.Fatal("wrong secret unlocked the legacy vault")
	}
	changed, err := v.migrateFormat(dek, "pw")
	if err != nil || !changed {
		t.Fatalf("legacy vault migration failed: changed=%v err=%v", changed, err)
	}
	if err := v.validateStructure(); err != nil {
		t.Fatal(err)
	}
	check, err := base64.StdEncoding.DecodeString(v.Check)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := gcmOpen(dek, check, nil)
	if err != nil || !bytes.Equal(plain, checkPlain) {
		t.Fatalf("vault check was not migrated: %v", err)
	}
	w := v.Wraps[0]
	salt, err := base64.StdEncoding.DecodeString(w.Salt)
	if err != nil {
		t.Fatal(err)
	}
	box, err := base64.StdEncoding.DecodeString(w.Box)
	if err != nil {
		t.Fatal(err)
	}
	kek := deriveKEK("pw", salt, w.KDF.T, w.KDF.M, w.KDF.P)
	if _, err := gcmOpen(kek, box, vaultWrapAAD(w.Kind)); err != nil {
		t.Fatalf("wrap was not migrated to the current AAD: %v", err)
	}
	if _, err := gcmOpen(kek, box, vaultWrapAADLegacy(w.Kind)); err == nil {
		t.Fatal("migrated wrap still opens with the legacy AAD")
	}
	got, _, err = v.unlockWith("pw")
	if err != nil || !bytes.Equal(got, dek) {
		t.Fatalf("migrated vault did not unlock: %v", err)
	}
}

func TestCurrentVaultAndPageUseAidrosMarkers(t *testing.T) {
	v, dek, err := newVault()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.addSecretWrap(dek, wrapPassword, "principal", "pw"); err != nil {
		t.Fatal(err)
	}
	page, err := encPage(dek, []byte("current"))
	if err != nil {
		t.Fatal(err)
	}
	if !hasCurrentMemPageMagic(page) || bytes.HasPrefix(page, memPageMagicLegacy) {
		t.Fatal("new page does not use the Aidros marker")
	}
	check, err := base64.StdEncoding.DecodeString(v.Check)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := gcmOpen(dek, check, nil)
	if err != nil || !bytes.Equal(plain, checkPlain) {
		t.Fatal("new vault does not use the Aidros check marker")
	}
}
