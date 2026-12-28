package aidros

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	bolt "go.etcd.io/bbolt"
)

const (
	bkToolRes         = "toolres"
	toolResLegacyKeep = 1000
	toolResPruneGap   = 200
)

var toolResWrites atomic.Int64

func toolResID(sid string) string {
	var b [12]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return ""
	}
	if sid = strings.TrimSpace(sid); sid == "" {
		sid = "nosession"
	}
	return sid + "." + hex.EncodeToString(b[:])
}

func saveToolResult(result string) string { return saveToolResultFor(conv.currentID(), result) }

func saveToolResultFor(sid, result string) string {
	id := toolResID(sid)
	if id == "" || putStoreBytes(bkToolRes, id, []byte(result)) != nil {
		return ""
	}
	if toolResWrites.Add(1)%toolResPruneGap == 0 {
		go pruneToolResults()
	}
	return id
}

func loadToolResult(id string) (string, bool) {
	if strings.HasPrefix(id, "tr_") {
		v := getBytes(bkToolRes, id)
		if len(v) < 16 {
			return "", false
		}
		return string(v[16:]), true
	}
	b, ok := getStoreBytes(bkToolRes, id)
	return string(b), ok
}

func deleteToolResultsFor(sid string) {
	if sid == "" {
		return
	}
	prefix := []byte(sid + ".")
	_ = update(bkToolRes, func(b *bolt.Bucket) error {
		c := b.Cursor()
		var keys [][]byte
		for k, _ := c.Seek(prefix); k != nil && strings.HasPrefix(string(k), string(prefix)); k, _ = c.Next() {
			keys = append(keys, append([]byte(nil), k...))
		}
		for _, k := range keys {
			if err := b.Delete(k); err != nil {
				return err
			}
		}
		return nil
	})
}

func pruneToolResults() {
	alive := map[string]bool{conv.currentID(): true}
	for _, id := range allKeys(bkChatMeta) {
		alive[id] = true
	}
	for _, id := range allKeys(bkChatHist) {
		alive[id] = true
	}
	_ = update(bkToolRes, func(b *bolt.Bucket) error {
		type kt struct{ k, t string }
		var legacy []kt
		var orphans []string
		_ = b.ForEach(func(k, v []byte) error {
			key := string(k)
			if strings.HasPrefix(key, "tr_") {
				t := ""
				if len(v) >= 16 {
					t = string(v[:16])
				}
				legacy = append(legacy, kt{key, t})
				return nil
			}
			if i := strings.LastIndexByte(key, '.'); i > 0 && key[:i] != "nosession" && !alive[key[:i]] {
				orphans = append(orphans, key)
			}
			return nil
		})
		for _, k := range orphans {
			if err := b.Delete([]byte(k)); err != nil {
				return err
			}
		}
		if len(legacy) > toolResLegacyKeep {
			sort.Slice(legacy, func(i, j int) bool { return legacy[i].t < legacy[j].t })
			for _, e := range legacy[:len(legacy)-toolResLegacyKeep] {
				if err := b.Delete([]byte(e.k)); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

const slimStateKey = "slim_v3"

var slimRunning atomic.Bool

func startSlimArchives() {
	if !slimRunning.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer slimRunning.Store(false)
		time.Sleep(20 * time.Second)
		slimArchives()
	}()
}

func slimArchives() {
	conv.mu.Lock()
	inline := !conv.Generating && (hasInlineImages(conv.Messages) || hasInlineVideos(conv.Messages))
	conv.mu.Unlock()
	if inline {
		conv.persist()
	}
	done := map[string]bool{}
	var list []string
	if getJSON(bkState, slimStateKey, &list) {
		for _, id := range list {
			done[id] = true
		}
	}
	for _, id := range allKeys(bkChatHist) {
		if done[id] || id == conv.currentID() {
			continue
		}
		a, ok := loadArchive(id)
		if !ok {
			if memEncActive() && !memUnlocked() {
				return
			}
		} else if slimmed := slimArchiveLog(a); slimmed || hasInlineImages(a.Messages) || hasInlineVideos(a.Messages) {
			if saveArchive(a) != nil {
				return
			}
		}
		list = append(list, id)
		done[id] = true
		_ = putJSON(bkState, slimStateKey, list)
		time.Sleep(30 * time.Millisecond)
	}
}

func slimArchiveLog(a *convArchive) bool {
	changed := false
	for _, ev := range a.Log {
		if v, ok := ev.Delta["image"]; ok {
			if nv, ch := refDataURLs(v); ch {
				ev.Delta["image"] = nv
				changed = true
			}
		}
		tu, ok := ev.Delta["tool_used"].(map[string]any)
		if !ok {
			continue
		}
		if _, hasBody := tu["body"]; hasBody && tu["diff"] != nil {
			if done, _ := tu["done"].(bool); done {
				delete(tu, "body")
				changed = true
			}
		}
		if done, _ := tu["done"].(bool); !done {
			continue
		}
		if rid, _ := tu["result_id"].(string); rid != "" {
			continue
		}
		res, _ := tu["result"].(string)
		prev, n, cut := toolResultPreview(res)
		if !cut {
			continue
		}
		ref := saveToolResultFor(a.ID, res)
		if ref == "" {
			continue
		}
		tu["result"] = prev
		tu["result_chars"] = n
		tu["result_id"] = ref
		changed = true
	}
	return changed
}
