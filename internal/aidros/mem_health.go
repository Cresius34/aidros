package aidros

import (
	"os"
)

type MemHealth struct {
	Encrypted     bool   `json:"encrypted"`
	Fully         bool   `json:"fully"`
	Locked        bool   `json:"locked"`
	Pages         int    `json:"pages"`
	Readable      int    `json:"readable"`
	Unreadable    int    `json:"unreadable"`
	Mixed         bool   `json:"mixed"`
	VaultCopies   int    `json:"vault_copies"`
	HasRecovery   bool   `json:"has_recovery"`
	Snapshots     int    `json:"snapshots"`
	LastSnapshot  string `json:"last_snapshot"`
	MigrationBusy bool   `json:"migration_busy"`
}

func memHealth() MemHealth {
	h := MemHealth{Encrypted: memEncActive(), Locked: memEncActive() && !memUnlocked()}

	clair, chiffre := 0, 0
	for _, name := range mdPages() {
		h.Pages++
		p, _ := safeMemPath(name)
		raw, err := os.ReadFile(p)
		if err != nil {
			h.Unreadable++
			continue
		}
		if looksEncrypted(raw) {
			chiffre++
			if _, err := decodeMemContent(raw); err == nil {
				h.Readable++
			} else {
				h.Unreadable++
			}
		} else {
			clair++
			h.Readable++
		}
	}
	h.Mixed = clair > 0 && chiffre > 0

	if h.Encrypted {
		full := clair == 0 && h.Pages == chiffre
		if full {
			for _, b := range encryptedBuckets {
				if !bucketFullyEncrypted(b) {
					full = false
					break
				}
			}
		}
		h.Fully = full
	}

	if _, err := os.Stat(vaultPathPrimary()); err == nil {
		h.VaultCopies++
	}
	if _, err := os.Stat(vaultPathBackup()); err == nil {
		h.VaultCopies++
	}
	if len(getBytes(bkState, vaultDBKey)) > 0 {
		h.VaultCopies++
	}
	if v, _ := loadVault(); v != nil {
		h.HasRecovery = v.hasKind(wrapRecovery)
	}

	snaps := listSnapshots()
	h.Snapshots = len(snaps)
	if len(snaps) > 0 {
		h.LastSnapshot = snaps[0].ID
	}
	_, h.MigrationBusy = readMigrationJournal()
	return h
}
