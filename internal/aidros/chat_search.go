package aidros

import (
	"encoding/json"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	bolt "go.etcd.io/bbolt"
)

const (
	histSearchIndexVersion = 1
	histSearchMaxTerms     = 16
)

type histSearchDoc struct {
	V      int      `json:"v"`
	Apercu string   `json:"apercu,omitempty"`
	Toks   []string `json:"toks"`
}

func histDocKey(id string) string   { return "d|" + id }
func histPostKey(tok string) string { return "p|" + tok }

func foldHistAccents(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case 'à', 'â', 'ä', 'á', 'ã', 'å':
			b.WriteByte('a')
		case 'é', 'è', 'ê', 'ë':
			b.WriteByte('e')
		case 'î', 'ï', 'í', 'ì':
			b.WriteByte('i')
		case 'ô', 'ö', 'ó', 'ò', 'õ':
			b.WriteByte('o')
		case 'ù', 'û', 'ü', 'ú':
			b.WriteByte('u')
		case 'ç':
			b.WriteByte('c')
		case 'ÿ':
			b.WriteByte('y')
		case 'œ':
			b.WriteString("oe")
		case 'æ':
			b.WriteString("ae")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func histTokens(s string) []string {
	set := recallTokens(s)
	seen := make(map[string]bool, len(set))
	out := make([]string, 0, len(set))
	for t := range set {
		f := foldHistAccents(t)
		if seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

func histTokenSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, t := range histTokens(s) {
		out[t] = true
	}
	return out
}

func histTermMatches(token, term string) bool {
	return strings.HasPrefix(token, term)
}

func histSetMatches(set map[string]bool, term string) bool {
	for tok := range set {
		if histTermMatches(tok, term) {
			return true
		}
	}
	return false
}

func histQueryTerms(q string) []string {
	terms := histTokens(q)
	if len(terms) > histSearchMaxTerms {
		terms = terms[:histSearchMaxTerms]
	}
	return terms
}

func histVisibleText(log []LogEvent) string {
	var b strings.Builder
	for _, ev := range log {
		if s, ok := ev.Delta["user"].(string); ok {
			b.WriteString(s)
			b.WriteByte('\n')
		}
		if s, ok := ev.Delta["content"].(string); ok {
			b.WriteString(s)
			b.WriteByte('\n')
		}
		if tu, ok := ev.Delta["tool_used"].(map[string]any); ok {
			if l, ok := tu["label"].(string); ok {
				b.WriteString(l)
				b.WriteByte('\n')
			}
		}
	}
	return b.String()
}

func histFirstVisible(log []LogEvent) string {
	for _, ev := range log {
		if s, ok := ev.Delta["user"].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
		if s, ok := ev.Delta["content"].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
		if tu, ok := ev.Delta["tool_used"].(map[string]any); ok {
			if l, ok := tu["label"].(string); ok && strings.TrimSpace(l) != "" {
				return l
			}
		}
	}
	return ""
}

func histWriteKey() ([]byte, error) {
	if !memEncActive() {
		return nil, nil
	}
	return currentDEK()
}

func histTxGetJSON(b *bolt.Bucket, key string, dst any) bool {
	raw := b.Get([]byte(key))
	if raw == nil {
		return false
	}
	plain, err := decodeMemContent(raw)
	if err != nil {
		return false
	}
	return json.Unmarshal(plain, dst) == nil
}

func histTxPutJSON(b *bolt.Bucket, key string, v any, dek []byte) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if dek == nil {
		return b.Put([]byte(key), raw)
	}
	enc, err := encPage(dek, raw)
	if err != nil {
		return err
	}
	return b.Put([]byte(key), enc)
}

func histPost(b *bolt.Bucket, tok, sid string, dek []byte) error {
	var ids []string
	_ = histTxGetJSON(b, histPostKey(tok), &ids)
	for _, x := range ids {
		if x == sid {
			return nil
		}
	}
	ids = append(ids, sid)
	sort.Strings(ids)
	return histTxPutJSON(b, histPostKey(tok), ids, dek)
}

func histUnpost(b *bolt.Bucket, tok, sid string, dek []byte) error {
	var ids []string
	if !histTxGetJSON(b, histPostKey(tok), &ids) {
		return nil
	}
	out := make([]string, 0, len(ids))
	removed := false
	for _, x := range ids {
		if x == sid {
			removed = true
			continue
		}
		out = append(out, x)
	}
	if !removed {
		return nil
	}
	if len(out) == 0 {
		return b.Delete([]byte(histPostKey(tok)))
	}
	return histTxPutJSON(b, histPostKey(tok), out, dek)
}

func indexArchive(a *convArchive) error {
	if a == nil || a.ID == "" {
		return nil
	}
	dek, err := histWriteKey()
	if err != nil {
		return err
	}
	doc := histSearchDoc{
		V:      histSearchIndexVersion,
		Apercu: recallSnippet(histFirstVisible(a.Log), 200),
		Toks:   histTokens(histVisibleText(a.Log)),
	}
	return update(bkChatSearch, func(b *bolt.Bucket) error {
		var prev histSearchDoc
		if histTxGetJSON(b, histDocKey(a.ID), &prev) {
			for _, t := range prev.Toks {
				if err := histUnpost(b, t, a.ID, dek); err != nil {
					return err
				}
			}
		}
		if err := histTxPutJSON(b, histDocKey(a.ID), doc, dek); err != nil {
			return err
		}
		for _, t := range doc.Toks {
			if err := histPost(b, t, a.ID, dek); err != nil {
				return err
			}
		}
		return nil
	})
}

func unindexArchive(id string) {
	if id == "" {
		return
	}
	dek, _ := histWriteKey()
	_ = update(bkChatSearch, func(b *bolt.Bucket) error {
		var prev histSearchDoc
		if histTxGetJSON(b, histDocKey(id), &prev) {
			for _, t := range prev.Toks {
				if err := histUnpost(b, t, id, dek); err != nil {
					return err
				}
			}
		}
		return b.Delete([]byte(histDocKey(id)))
	})
}

func histIndexedCurrent(id string) bool {
	b, ok := getStoreBytes(bkChatSearch, histDocKey(id))
	if !ok {
		return false
	}
	var d histSearchDoc
	if json.Unmarshal(b, &d) != nil {
		return false
	}
	return d.V == histSearchIndexVersion
}

var histBackfillRunning atomic.Bool

func startHistSearchBackfill() {
	if !histBackfillRunning.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer histBackfillRunning.Store(false)
		time.Sleep(20 * time.Second)
		histSearchIndexBackfill()
	}()
}

func histSearchIndexBackfill() {
	if memLocked() {
		return
	}
	activeID := conv.currentID()
	for _, id := range allKeys(bkChatHist) {
		if id == activeID {
			continue
		}
		if histIndexedCurrent(id) {
			continue
		}
		a, ok := loadArchive(id)
		if !ok {
			if memLocked() {
				return
			}
			continue
		}
		if err := indexArchive(a); err != nil {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
}

func histBodyScores(q string) (scores map[string]int, terms []string, state string) {
	terms = histQueryTerms(q)
	if len(terms) == 0 {
		return nil, []string{}, "no_terms"
	}
	if memLocked() {
		return nil, terms, "locked"
	}
	scores = map[string]int{}
	_ = view(bkChatSearch, func(b *bolt.Bucket) error {
		for _, t := range terms {
			prefix := []byte(histPostKey(t))
			matched := map[string]bool{}
			c := b.Cursor()
			for k, v := c.Seek(prefix); k != nil; k, v = c.Next() {
				if !histTermMatches(string(k[len("p|"):]), t) {
					break
				}
				plain, err := decodeMemContent(v)
				if err != nil {
					continue
				}
				var ids []string
				if json.Unmarshal(plain, &ids) != nil {
					continue
				}
				for _, sid := range ids {
					matched[sid] = true
				}
			}
			for sid := range matched {
				scores[sid]++
			}
		}
		return nil
	})
	conv.mu.Lock()
	liveID := conv.ID
	liveLog := append([]LogEvent(nil), conv.Log...)
	conv.mu.Unlock()
	if liveID != "" && len(liveLog) > 0 {
		set := histTokenSet(histVisibleText(liveLog))
		n := 0
		for _, t := range terms {
			if histSetMatches(set, t) {
				n++
			}
		}
		if n > scores[liveID] {
			scores[liveID] = n
		}
	}
	return scores, terms, "ok"
}
