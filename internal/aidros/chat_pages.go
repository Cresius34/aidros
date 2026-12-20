package aidros

import (
	"bytes"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	bolt "go.etcd.io/bbolt"
)

const (
	bkChatPages   = "chatpages"
	pageKeepTurns = 120
	pageMinTurns  = 40
	olderMaxTurns = 50
)

func paged(convID string) bool { return convIDAdmis(convID) }

func pageKey(convID string, firstSeq, turns int) string {
	return fmt.Sprintf("%s/%010d/%d", convID, firstSeq, turns)
}

func pageTurns(key string) int {
	n, _ := strconv.Atoi(key[strings.LastIndexByte(key, '/')+1:])
	return n
}

func userTurnStarts(log []LogEvent) []int {
	var out []int
	for i, ev := range log {
		if _, ok := ev.Delta["user"]; ok {
			out = append(out, i)
		}
	}
	return out
}

func (c *Conversation) pageOutLocked() {
	if !paged(c.ID) {
		return
	}
	starts := userTurnStarts(c.Log)
	if len(starts) <= pageKeepTurns+pageMinTurns {
		return
	}
	cut := starts[len(starts)-pageKeepTurns]
	old := c.Log[:cut]
	if len(old) == 0 {
		return
	}
	if err := putStoreJSON(bkChatPages, pageKey(c.ID, old[0].Seq, len(userTurnStarts(old))), old); err != nil {
		return
	}
	c.Log = append([]LogEvent(nil), c.Log[cut:]...)
}

func pageKeys(convID string) []string {
	var keys []string
	for _, nom := range tousLesNomsDeConv(convID) {
		prefix := []byte(nom + "/")
		_ = view(bkChatPages, func(b *bolt.Bucket) error {
			cur := b.Cursor()
			for k, _ := cur.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = cur.Next() {
				keys = append(keys, string(k))
			}
			return nil
		})
	}
	if len(keys) > 1 {
		sort.Slice(keys, func(i, j int) bool { return pageSeq(keys[i]) < pageSeq(keys[j]) })
	}
	return keys
}

func pageSeq(key string) int64 {
	debut := strings.IndexByte(key, '/')
	if debut < 0 {
		return 0
	}
	fin := strings.IndexByte(key[debut+1:], '/')
	if fin < 0 {
		return 0
	}
	n, _ := strconv.ParseInt(key[debut+1:debut+1+fin], 10, 64)
	return n
}

func deletePages(convID string) {
	for _, k := range pageKeys(convID) {
		_ = putBytes(bkChatPages, k, nil)
	}
}

func (c *Conversation) olderEvents(convID string, before, turns int) ([]LogEvent, int, error) {
	c.mu.Lock()
	if convID != "" && convID != c.ID {
		c.mu.Unlock()
		return nil, 0, fmt.Errorf("conversation changée")
	}
	id := c.ID
	var evs []LogEvent
	for _, ev := range c.Log {
		if ev.Seq < before {
			evs = append(evs, ev)
		}
	}
	c.mu.Unlock()

	keys := pageKeys(id)
	for i := len(keys) - 1; i >= 0 && len(userTurnStarts(evs)) <= turns; i-- {
		var page []LogEvent
		if !getStoreJSON(bkChatPages, keys[i], &page) {
			return nil, 0, fmt.Errorf("page illisible (mémoire verrouillée ?)")
		}
		kept := page[:0]
		for _, ev := range page {
			if ev.Seq < before {
				kept = append(kept, ev)
			}
		}
		evs = append(kept, evs...)
		keys = keys[:i]
	}
	starts := userTurnStarts(evs)
	more := 0
	if len(starts) > turns {
		cut := starts[len(starts)-turns]
		more = len(starts) - turns
		evs = evs[cut:]
	}
	more += pagedTurns(keys)
	return evs, more, nil
}

func pagedTurns(keys []string) int {
	n := 0
	for _, k := range keys {
		n += pageTurns(k)
	}
	return n
}

func handleChatOlder(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	before, _ := strconv.Atoi(q.Get("before"))
	turns, _ := strconv.Atoi(q.Get("turns"))
	if turns <= 0 || turns > olderMaxTurns {
		turns = 20
	}
	evs, more, err := conv.olderEvents(convIDDuJour(strings.TrimSpace(q.Get("conv"))), before, turns)
	if err != nil {
		sendJSON(w, 409, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	first := 0
	if len(evs) > 0 {
		first = evs[0].Seq
	}
	sendJSON(w, 200, map[string]any{"ok": true, "events": coalesceReplay(evs, 0), "more": more, "before": first})
}

func (c *Conversation) fullLog() []LogEvent {
	c.mu.Lock()
	id := c.ID
	live := append([]LogEvent(nil), c.Log...)
	c.mu.Unlock()
	if !paged(id) {
		return live
	}
	var all []LogEvent
	for _, k := range pageKeys(id) {
		var page []LogEvent
		if getStoreJSON(bkChatPages, k, &page) {
			all = append(all, page...)
		}
	}
	return append(all, live...)
}
