package aidros

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const memSnapshotsKept = 20

func snapshotsRoot() string { return filepath.Join(AidrosHome(), "backups", "memory") }

type MemSnapshot struct {
	ID     string    `json:"id"`
	Reason string    `json:"reason"`
	When   time.Time `json:"when"`
	Pages  int       `json:"pages"`
}

func snapshotMemory(reason string) (string, error) {
	entries, err := os.ReadDir(memoryDir())
	if err != nil || len(entries) == 0 {
		return "", nil
	}
	id := time.Now().UTC().Format("20060102-150405") + "-" + sanitizeReason(reason)
	dst := filepath.Join(snapshotsRoot(), id)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		src := filepath.Join(memoryDir(), e.Name())
		b, err := os.ReadFile(src)
		if err != nil {
			return "", fmt.Errorf("lecture %s : %w", e.Name(), err)
		}
		if err := memWriteFileVerified(filepath.Join(dst, e.Name()), b, 0o600); err != nil {
			return "", fmt.Errorf("copie %s : %w", e.Name(), err)
		}
	}
	pruneSnapshots()
	return id, nil
}

func listSnapshots() []MemSnapshot {
	entries, err := os.ReadDir(snapshotsRoot())
	if err != nil {
		return nil
	}
	var out []MemSnapshot
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		id := e.Name()
		pages := 0
		if inner, err := os.ReadDir(filepath.Join(snapshotsRoot(), id)); err == nil {
			for _, f := range inner {
				n := strings.ToLower(f.Name())
				if strings.HasSuffix(n, ".md") || strings.HasSuffix(n, ".md.enc") {
					pages++
				}
			}
		}
		out = append(out, MemSnapshot{ID: id, Reason: reasonOf(id), When: whenOf(id), Pages: pages})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out
}

func restoreSnapshot(id string) error {
	id = strings.TrimSpace(id)
	if id == "" || id == "." || id == ".." || id != filepath.Base(id) || strings.ContainsAny(id, `/\\`) {
		return fmt.Errorf("identifiant de snapshot invalide")
	}
	src := filepath.Join(snapshotsRoot(), id)
	entries, err := os.ReadDir(src)
	if err != nil {
		return fmt.Errorf("snapshot introuvable : %w", err)
	}
	files := 0
	for _, e := range entries {
		if !e.IsDir() {
			files++
		}
	}
	if files == 0 {
		return fmt.Errorf("snapshot vide, restauration annulée")
	}
	beforeID, err := snapshotMemory("avant-restauration")
	if err != nil {
		return fmt.Errorf("snapshot de sécurité impossible, restauration annulée : %w", err)
	}
	if beforeID == "" {
		return fmt.Errorf("snapshot de sécurité impossible, restauration annulée")
	}
	if err := os.MkdirAll(memoryDir(), 0o755); err != nil {
		return err
	}
	restored := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			return err
		}
		if err := memWriteFileVerified(filepath.Join(memoryDir(), e.Name()), b, 0o600); err != nil {
			return err
		}
		restored[e.Name()] = true
	}
	if cur, err := os.ReadDir(memoryDir()); err == nil {
		for _, f := range cur {
			if !f.IsDir() && !restored[f.Name()] {
				os.Remove(filepath.Join(memoryDir(), f.Name()))
			}
		}
	}
	return nil
}

func pruneSnapshots() {
	all := listSnapshots()
	if len(all) <= memSnapshotsKept {
		return
	}
	kept := 0
	for _, s := range all {
		if strings.Contains(s.Reason, "avant") {
			continue
		}
		kept++
		if kept > memSnapshotsKept {
			os.RemoveAll(filepath.Join(snapshotsRoot(), s.ID))
		}
	}
}

func sanitizeReason(reason string) string {
	reason = strings.ToLower(strings.TrimSpace(reason))
	var b strings.Builder
	for _, r := range reason {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else if r == ' ' || r == '_' {
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "snap"
	}
	return b.String()
}

func reasonOf(id string) string {
	parts := strings.SplitN(id, "-", 3)
	if len(parts) == 3 {
		return parts[2]
	}
	return ""
}

func whenOf(id string) time.Time {
	parts := strings.SplitN(id, "-", 3)
	if len(parts) >= 2 {
		if t, err := time.Parse("20060102-150405", parts[0]+"-"+parts[1]); err == nil {
			return t
		}
	}
	return time.Time{}
}
