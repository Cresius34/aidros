package aidros

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestVaultCreateUnlock(t *testing.T) {
	testHome(t)
	v, dek, err := newVault()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.addSecretWrap(dek, wrapPassword, "principal", "hunter2"); err != nil {
		t.Fatal(err)
	}
	got, kind, err := v.unlockWith("hunter2")
	if err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if kind != wrapPassword {
		t.Fatalf("kind attendu password, obtenu %s", kind)
	}
	if !bytes.Equal(got, dek) {
		t.Fatal("DEK déballée ≠ DEK d'origine")
	}
	if _, _, err := v.unlockWith("mauvais"); err == nil {
		t.Fatal("un mauvais mot de passe n'aurait pas dû ouvrir")
	}
}

// Rotation : re-wrapper sous un nouveau mot de passe ne doit PAS changer la DEK.
func TestVaultRotation(t *testing.T) {
	testHome(t)
	v, dek, _ := newVault()
	v.addSecretWrap(dek, wrapPassword, "principal", "ancien")
	if err := v.addSecretWrap(dek, wrapPassword, "principal", "nouveau"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := v.unlockWith("ancien"); err == nil {
		t.Fatal("l'ancien mot de passe aurait dû être remplacé")
	}
	got, _, err := v.unlockWith("nouveau")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, dek) {
		t.Fatal("la rotation a changé la DEK")
	}
}

// La clé de récupération rouvre la mémoire même si le wrap mot de passe est retiré.
func TestVaultRecovery(t *testing.T) {
	testHome(t)
	v, dek, _ := newVault()
	v.addSecretWrap(dek, wrapPassword, "principal", "motdepasse")
	rec, err := newRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	v.addSecretWrap(dek, wrapRecovery, "récupération", normalizeRecovery(rec))

	// La clé de récupération seule rouvre la mémoire (mot de passe perdu).
	got, kind, err := v.unlockWith(normalizeRecovery(rec))
	if err != nil {
		t.Fatalf("récupération: %v", err)
	}
	if kind != wrapRecovery || !bytes.Equal(got, dek) {
		t.Fatal("la clé de récupération n'a pas rouvert la mémoire")
	}
}

// Persistance : sauver puis relire depuis les 3 copies, y compris après
// destruction d'une ou deux copies.
func TestVaultPersistRedundancy(t *testing.T) {
	testHome(t)
	clearMemDEK()
	v, dek, _ := newVault()
	v.addSecretWrap(dek, wrapPassword, "principal", "pw")
	if err := saveVault(v); err != nil {
		t.Fatal(err)
	}
	// Détruit la copie primaire et la db, il reste le backup.
	os.Remove(vaultPathPrimary())
	putBytes(bkState, vaultDBKey, nil)
	if _, err := loadVault(); err != nil {
		t.Fatalf("load après perte de 2 copies: %v", err)
	}
	if _, err := os.Stat(vaultPathPrimary()); !os.IsNotExist(err) {
		t.Fatal("loadVault repaired a missing copy without a DEK")
	}
	got, d, _, err := unlockVault("pw")
	if err != nil {
		t.Fatalf("unlock après perte de 2 copies: %v", err)
	}
	if got == nil {
		t.Fatal("keyvault introuvable alors que le backup existe")
	}
	// unlockVault doit avoir réparé les copies manquantes.
	if _, err := os.Stat(vaultPathPrimary()); err != nil {
		t.Fatal("la copie primaire n'a pas été réparée")
	}
	if !bytes.Equal(d, dek) {
		t.Fatal("keyvault relu inutilisable")
	}
}

func TestVaultLoadRepairsInvalidPrimaryFromHealthyBackup(t *testing.T) {
	testHome(t)
	clearMemDEK()
	v, dek, err := newVault()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.addSecretWrap(dek, wrapPassword, "principal", "pw"); err != nil {
		t.Fatal(err)
	}
	if err := saveVault(v); err != nil {
		t.Fatal(err)
	}
	backupBefore, err := os.ReadFile(vaultPathBackup())
	if err != nil {
		t.Fatal(err)
	}
	primary, err := os.ReadFile(vaultPathPrimary())
	if err != nil {
		t.Fatal(err)
	}
	var bad keyVault
	if err := json.Unmarshal(primary, &bad); err != nil {
		t.Fatal(err)
	}
	bad.Check = "!!!"
	corrupted, err := json.Marshal(&bad)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vaultPathPrimary(), corrupted, 0o600); err != nil {
		t.Fatal(err)
	}
	got, d, _, err := unlockVault("pw")
	if err != nil || got == nil {
		t.Fatalf("unlockVault should use the healthy backup: %v", err)
	}
	if !bytes.Equal(d, dek) {
		t.Fatal("the healthy backup did not unlock the original DEK")
	}
	backupAfter, err := os.ReadFile(vaultPathBackup())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(backupBefore, backupAfter) {
		t.Fatal("the healthy backup was overwritten")
	}
	primaryAfter, err := os.ReadFile(vaultPathPrimary())
	if err != nil {
		t.Fatal(err)
	}
	var repaired keyVault
	if err := json.Unmarshal(primaryAfter, &repaired); err != nil {
		t.Fatal(err)
	}
	if err := repaired.validateStructure(); err != nil {
		t.Fatalf("primary was not repaired: %v", err)
	}
}

func TestVaultLoadDoesNotOverwriteDivergentCopiesWithoutDEK(t *testing.T) {
	testHome(t)
	clearMemDEK()
	first, firstDEK, err := newVault()
	if err != nil {
		t.Fatal(err)
	}
	if err := first.addSecretWrap(firstDEK, wrapPassword, "principal", "pw"); err != nil {
		t.Fatal(err)
	}
	if err := saveVault(first); err != nil {
		t.Fatal(err)
	}
	second, secondDEK, err := newVault()
	if err != nil {
		t.Fatal(err)
	}
	if err := second.addSecretWrap(secondDEK, wrapPassword, "principal", "pw"); err != nil {
		t.Fatal(err)
	}
	other, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vaultPathPrimary(), other, 0o600); err != nil {
		t.Fatal(err)
	}
	backupBefore, err := os.ReadFile(vaultPathBackup())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadVault(); err == nil {
		t.Fatal("divergent copies must not be silently repaired without a DEK")
	}
	primaryAfter, err := os.ReadFile(vaultPathPrimary())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(other, primaryAfter) {
		t.Fatal("a divergent primary was overwritten")
	}
	backupAfter, err := os.ReadFile(vaultPathBackup())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(backupBefore, backupAfter) {
		t.Fatal("a divergent backup was overwritten")
	}
}

func TestUnlockVaultUsesMajorityCopy(t *testing.T) {
	testHome(t)
	clearMemDEK()
	first, firstDEK, err := newVault()
	if err != nil {
		t.Fatal(err)
	}
	if err := first.addSecretWrap(firstDEK, wrapPassword, "principal", "pw"); err != nil {
		t.Fatal(err)
	}
	if err := saveVault(first); err != nil {
		t.Fatal(err)
	}
	second, secondDEK, err := newVault()
	if err != nil {
		t.Fatal(err)
	}
	if err := second.addSecretWrap(secondDEK, wrapPassword, "principal", "pw"); err != nil {
		t.Fatal(err)
	}
	other, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vaultPathPrimary(), other, 0o600); err != nil {
		t.Fatal(err)
	}
	v, dek, kind, err := unlockVault("pw")
	if err != nil || v == nil {
		t.Fatalf("unlockVault should use the majority copy: %v", err)
	}
	if kind != wrapPassword || !bytes.Equal(dek, firstDEK) {
		t.Fatal("unlockVault selected the divergent DEK")
	}
	primaryAfter, err := os.ReadFile(vaultPathPrimary())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(other, primaryAfter) {
		t.Fatal("a divergent copy was overwritten during unlock")
	}
}

func TestVaultStructureRejectsExcessiveKDF(t *testing.T) {
	v, dek, err := newVault()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.addSecretWrap(dek, wrapPassword, "principal", "pw"); err != nil {
		t.Fatal(err)
	}
	v.V = 2
	if err := v.validateStructure(); err == nil {
		t.Fatal("unsupported vault version was accepted")
	}
	v.V = 1
	v.Wraps[0].KDF.T = vaultMaxKDFTime + 1
	if err := v.validateStructure(); err == nil {
		t.Fatal("excessive KDF time was accepted")
	}
	if !kdfParamsBornes(kekParams{}) {
		t.Fatal("zero KDF values should keep their documented defaults")
	}
	if kdfParamsBornes(kekParams{T: 1, M: vaultMaxKDFMemory + 1, P: 1}) {
		t.Fatal("excessive KDF memory was accepted")
	}
	if kdfParamsBornes(kekParams{T: 1, M: 1, P: vaultMaxKDFThreads + 1}) {
		t.Fatal("excessive KDF threads were accepted")
	}
}

func TestVaultExistsDetectsUnreadableCopy(t *testing.T) {
	testHome(t)
	clearMemDEK()
	if err := os.WriteFile(vaultPathPrimary(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !vaultExists() {
		t.Fatal("an unreadable vault copy must still block re-encryption")
	}
}

func TestMemDEKState(t *testing.T) {
	if memUnlocked() {
		clearMemDEK()
	}
	if _, err := currentDEK(); err == nil {
		t.Fatal("currentDEK devrait échouer quand verrouillé")
	}
	dek, _ := randBytes(memDEKLen)
	setMemDEK(dek)
	if !memUnlocked() {
		t.Fatal("devrait être déverrouillé")
	}
	got, err := currentDEK()
	if err != nil || !bytes.Equal(got, dek) {
		t.Fatal("currentDEK incohérent")
	}
	clearMemDEK()
	if memUnlocked() {
		t.Fatal("devrait être verrouillé après clear")
	}
}

// Zéro-connaissance : le secret détenu par le SERVEUR (clé de pilotage web_key)
// ne doit PAS pouvoir ouvrir le coffre.
func TestServerCannotOpenVault(t *testing.T) {
	testHome(t)
	putStr(bkState, "web_key", "cle-de-pilotage-serveur")
	v, dek, _ := newVault()
	v.addSecretWrap(dek, wrapPassword, "principal", "mon-mdp-client")
	// La clé de pilotage du serveur n'ouvre pas le coffre.
	if _, _, err := v.unlockWith("cle-de-pilotage-serveur"); err == nil {
		t.Fatal("la clé serveur n'aurait jamais dû ouvrir le coffre")
	}
	if _, _, err := v.unlockWith("mon-mdp-client"); err != nil {
		t.Fatal("le mot de passe client doit toujours ouvrir")
	}
}

func TestRecoveryKeyFormat(t *testing.T) {
	rec, err := newRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	if normalizeRecovery(rec) == "" {
		t.Fatal("clé de récupération vide")
	}
	if normalizeRecovery("abcd-efgh") != "ABCDEFGH" {
		t.Fatalf("normalisation inattendue: %q", normalizeRecovery("abcd-efgh"))
	}
}
