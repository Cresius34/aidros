package aidros

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func migrationJournalPath() string { return filepath.Join(memoryDir(), ".migration") }

type migrationJournal struct {
	Op        string    `json:"op"`
	StartedAt time.Time `json:"started_at"`
}

func writeMigrationJournal(op string) error {
	b, _ := json.Marshal(migrationJournal{Op: op, StartedAt: time.Now().UTC()})
	return memWriteFileAtomic(migrationJournalPath(), b, 0o600)
}

func clearMigrationJournal() { os.Remove(migrationJournalPath()) }

func readMigrationJournal() (*migrationJournal, bool) {
	b, err := os.ReadFile(migrationJournalPath())
	if err != nil {
		return nil, false
	}
	var j migrationJournal
	if json.Unmarshal(b, &j) != nil {
		return nil, false
	}
	return &j, true
}

func mdPages() []string {
	entries, err := os.ReadDir(memoryDir())
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			out = append(out, e.Name())
		}
	}
	return out
}

func allMemPageFiles() []string {
	var out []string
	roots, err := os.ReadDir(projectsRoot())
	if err != nil {
		return nil
	}
	for _, d := range roots {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(projectsRoot(), d.Name())
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
	}
	return out
}

func EnableMemEncryption(password string) (recoveryKey string, err error) {
	if strings.TrimSpace(password) == "" {
		return "", fmt.Errorf("mot de passe vide")
	}
	if memEncActive() {
		return "", fmt.Errorf("le chiffrement est déjà activé")
	}
	if vaultExists() {
		return "", fmt.Errorf("un coffre de chiffrement existe déjà : déverrouille la mémoire (unlock) au lieu de la re-chiffrer")
	}
	if err := memCryptoSelfTest(); err != nil {
		return "", fmt.Errorf("auto-test crypto échoué, chiffrement refusé : %w", err)
	}
	if _, err := snapshotMemory("avant-chiffrement"); err != nil {
		return "", fmt.Errorf("snapshot de sécurité impossible, chiffrement annulé : %w", err)
	}

	v, dek, err := newVault()
	if err != nil {
		return "", err
	}
	if err := v.addSecretWrap(dek, wrapPassword, "principal", password); err != nil {
		return "", err
	}
	recoveryKey, err = newRecoveryKey()
	if err != nil {
		return "", err
	}
	if err := v.addSecretWrap(dek, wrapRecovery, "récupération", normalizeRecovery(recoveryKey)); err != nil {
		return "", err
	}
	if err := saveVault(v); err != nil {
		return "", fmt.Errorf("écriture du keyvault : %w", err)
	}

	setMemDEK(dek)
	if err := SetConfigKey("MEM_ENCRYPTED", "1"); err != nil {
		return "", err
	}
	if err := writeMigrationJournal("encrypt"); err != nil {
		return "", err
	}
	if err := reencryptPlaintextPages(); err != nil {
		return recoveryKey, fmt.Errorf("chiffrement partiel (sera repris) : %w", err)
	}
	if err := reencryptChatStores(); err != nil {
		return recoveryKey, fmt.Errorf("chiffrement conversations partiel (sera repris) : %w", err)
	}
	clearMigrationJournal()
	scrubPlaintextResidue()
	return recoveryKey, nil
}

func scrubPlaintextResidue() {
	if roots, err := os.ReadDir(projectsRoot()); err == nil {
		for _, d := range roots {
			if !d.IsDir() {
				continue
			}
			dir := filepath.Join(projectsRoot(), d.Name())
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".bak") {
					continue
				}
				p := filepath.Join(dir, e.Name())
				if b, err := os.ReadFile(p); err == nil && !looksEncrypted(b) {
					os.Remove(p)
				}
			}
		}
	}
	for _, s := range listSnapshots() {
		if strings.Contains(s.Reason, "avant-chiffrement") {
			os.RemoveAll(filepath.Join(snapshotsRoot(), s.ID))
		}
	}
}

func reencryptPlaintextPages() error {
	dek, err := currentDEK()
	if err != nil {
		return fmt.Errorf("DEK indisponible : %w", err)
	}
	for _, p := range allMemPageFiles() {
		raw, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("lecture %s : %w", p, err)
		}
		if looksEncrypted(raw) {
			if hasCurrentMemPageMagic(raw) {
				continue
			}
			plain, err := decPage(dek, raw)
			if err != nil {
				return fmt.Errorf("lecture de l'ancien format %s : %w", p, err)
			}
			enc, err := encPage(dek, plain)
			if err != nil {
				return fmt.Errorf("migration du format %s : %w", p, err)
			}
			if old, err := os.ReadFile(p); err == nil {
				_ = memWriteFileAtomic(p+".bak", old, 0o600)
			}
			if err := memWriteFileVerified(p, enc, 0o600); err != nil {
				return fmt.Errorf("écriture migrée %s : %w", p, err)
			}
			back, err := os.ReadFile(p)
			if err != nil {
				return fmt.Errorf("relecture migrée %s : %w", p, err)
			}
			migrated, err := decPage(dek, back)
			if err != nil || string(migrated) != string(plain) {
				return fmt.Errorf("vérification post-migration de %s échouée", p)
			}
			continue
		}
		enc, err := encPage(dek, raw)
		if err != nil {
			return fmt.Errorf("chiffrement %s : %w", p, err)
		}
		if old, err := os.ReadFile(p); err == nil {
			_ = memWriteFileAtomic(p+".bak", old, 0o600)
		}
		if err := memWriteFileVerified(p, enc, 0o600); err != nil {
			return fmt.Errorf("écriture chiffrée %s : %w", p, err)
		}
		back, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("relecture %s : %w", p, err)
		}
		plain, err := decPage(dek, back)
		if err != nil || string(plain) != string(raw) {
			return fmt.Errorf("vérification post-chiffrement de %s échouée", p)
		}
	}
	return nil
}

func DisableMemEncryption() error {
	if !memEncActive() {
		return fmt.Errorf("le chiffrement n'est pas activé")
	}
	if !memUnlocked() {
		return fmt.Errorf("mémoire verrouillée : déverrouille-la avant de déchiffrer")
	}
	if _, err := snapshotMemory("avant-dechiffrement"); err != nil {
		return fmt.Errorf("snapshot de sécurité impossible, déchiffrement annulé : %w", err)
	}
	if err := writeMigrationJournal("decrypt"); err != nil {
		return err
	}

	return finishDecryption()
}

func finishDecryption() error {
	badFiles, err := decryptAllPagesSkipping()
	if err != nil {
		return err
	}
	bad, err := decryptChatStoresSkipping()
	if err != nil {
		return err
	}
	bad = append(badFiles, bad...)
	if len(bad) > 0 {
		if err := quarantineUnreadable(bad); err != nil {
			return fmt.Errorf("mise en quarantaine des valeurs illisibles impossible, déchiffrement interrompu (rien n'est perdu, il peut être relancé) : %w", err)
		}
		for _, u := range bad {
			if u.Bucket != "fichier" {
				_ = putBytes(u.Bucket, u.Key, nil)
			}
		}
	}
	if err := SetConfigKey("MEM_ENCRYPTED", ""); err != nil {
		return err
	}
	removeVault()
	clearMemDEK()
	clearMigrationJournal()
	scrubEncryptedResidue()
	return nil
}

func scrubEncryptedResidue() int {
	if memEncActive() {
		return 0
	}
	n := 0
	_ = filepath.WalkDir(projectsRoot(), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".bak") {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil && looksEncrypted(b) && os.Remove(p) == nil {
			n++
		}
		return nil
	})
	return n
}

func decryptAllPagesSkipping() ([]unreadableValue, error) {
	var bad []unreadableValue
	for _, p := range allMemFilesForDecrypt() {
		raw, err := os.ReadFile(p)
		if err != nil {
			return bad, fmt.Errorf("lecture %s : %w", p, err)
		}
		if !looksEncrypted(raw) {
			continue
		}
		plain, err := decodeMemContent(raw)
		if err != nil {
			bad = append(bad, unreadableValue{Bucket: "fichier", Key: p, Blob: raw, Error: err.Error()})
			continue
		}
		if old, err := os.ReadFile(p); err == nil {
			_ = memWriteFileAtomic(p+".bak", old, 0o600)
		}
		if err := memWriteFileVerified(p, plain, 0o600); err != nil {
			return bad, fmt.Errorf("écriture claire %s : %w", p, err)
		}
		back, err := os.ReadFile(p)
		if err != nil || looksEncrypted(back) || string(back) != string(plain) {
			return bad, fmt.Errorf("vérification post-déchiffrement de %s échouée", p)
		}
	}
	return bad, nil
}

func resumeMemMigration() {
	j, ok := readMigrationJournal()
	if !ok {
		return
	}
	switch j.Op {
	case "encrypt":
		if memEncActive() && memUnlocked() {
			if err := reencryptPlaintextPages(); err == nil {
				_ = reencryptChatStores()
				clearMigrationJournal()
				scrubPlaintextResidue()
			}
		}
	case "decrypt":
		if memEncActive() && memUnlocked() {
			if err := finishDecryption(); err != nil {
				fmt.Fprintf(os.Stderr, "[mémoire] reprise du déchiffrement : %v\n", err)
			}
		}
	}
}

func quarantineUnreadable(bad []unreadableValue) error {
	dir := filepath.Join(AidrosHome(), "chiffre-illisible-"+time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(bad, "", " ")
	if err != nil {
		return err
	}
	if err := memWriteFileAtomic(filepath.Join(dir, "valeurs.json"), raw, 0o600); err != nil {
		return err
	}
	for _, p := range []string{vaultPathPrimary(), vaultPathBackup()} {
		if b, err := os.ReadFile(p); err == nil {
			_ = memWriteFileAtomic(filepath.Join(dir, filepath.Base(p)), b, 0o600)
		}
	}
	if b := getBytes(bkState, vaultDBKey); len(b) > 0 {
		_ = memWriteFileAtomic(filepath.Join(dir, "keyvault-base.json"), b, 0o600)
	}
	for _, u := range bad {
		fmt.Fprintf(os.Stderr, "[mémoire] illisible avec la clé actuelle, mis en quarantaine : %s / %s (%s)\n", u.Bucket, u.Key, u.Error)
	}
	fmt.Fprintf(os.Stderr, "[mémoire] %d valeur(s) en quarantaine dans %s\n", len(bad), dir)
	return nil
}

func allMemFilesForDecrypt() []string {
	var out []string
	_ = filepath.WalkDir(projectsRoot(), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(d.Name(), ".bak") {
			return nil
		}
		out = append(out, p)
		return nil
	})
	return out
}
