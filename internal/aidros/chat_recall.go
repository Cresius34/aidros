package aidros

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

const (
	recallArchiveMinLen  = 800
	recallSummaryHeadLen = 400
	recallSearchDefault  = 5
	recallSearchMax      = 20
)

type recallBlock struct {
	ID      string `json:"id"`
	Seq     uint64 `json:"seq"`
	Label   string `json:"label"`
	Role    string `json:"role"`
	Content string `json:"content"`
	Created int64  `json:"created"`
}

func recallKey(seq uint64) []byte {
	k := make([]byte, 8)
	binary.BigEndian.PutUint64(k, seq)
	return k
}

func recallIDToSeq(id string) (uint64, bool) {
	s := strings.TrimSpace(id)
	s = strings.TrimPrefix(s, "r")
	s = strings.TrimPrefix(s, "R")
	n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

type recallArchiveInput struct {
	Label   string
	Role    string
	Content string
}

func archiveRecallBlocks(blocks []recallArchiveInput) ([]recallEntry, error) {
	if len(blocks) == 0 {
		return nil, nil
	}
	entries := make([]recallEntry, 0, len(blocks))
	err := withDB(func(d *bolt.DB) error {
		return d.Update(func(tx *bolt.Tx) error {
			b, err := tx.CreateBucketIfNotExists([]byte(bkRecall))
			if err != nil {
				return err
			}
			for _, input := range blocks {
				seq, err := b.NextSequence()
				if err != nil {
					return err
				}
				blk := recallBlock{
					ID:      "r" + strconv.FormatUint(seq, 10),
					Seq:     seq,
					Label:   input.Label,
					Role:    input.Role,
					Content: input.Content,
					Created: time.Now().Unix(),
				}
				raw, err := json.Marshal(blk)
				if err != nil {
					return err
				}
				if err := b.Put(recallKey(seq), raw); err != nil {
					return err
				}
				entries = append(entries, recallEntry{id: blk.ID, label: blk.Label})
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	cacheBust(bkRecall)
	return entries, nil
}

var recallArchive = archiveRecallBlocks

func recallGet(id string) (recallBlock, bool) {
	seq, ok := recallIDToSeq(id)
	if !ok {
		return recallBlock{}, false
	}
	var blk recallBlock
	found := false
	_ = view(bkRecall, func(b *bolt.Bucket) error {
		v := b.Get(recallKey(seq))
		if v == nil {
			return nil
		}
		found = json.Unmarshal(v, &blk) == nil
		return nil
	})
	return blk, found
}

func recallSearch(query string, limit int) []recallBlock {
	terms := recallTokens(query)
	if len(terms) == 0 {
		return nil
	}
	if limit <= 0 {
		limit = recallSearchDefault
	}
	if limit > recallSearchMax {
		limit = recallSearchMax
	}
	type scored struct {
		blk   recallBlock
		score int
	}
	var hits []scored
	_ = view(bkRecall, func(b *bolt.Bucket) error {
		return b.ForEach(func(_, v []byte) error {
			var blk recallBlock
			if json.Unmarshal(v, &blk) != nil {
				return nil
			}
			label := strings.ToLower(blk.Label)
			body := strings.ToLower(blk.Content)
			score := 0
			for t := range terms {
				if strings.Contains(label, t) {
					score += 2
				}
				if strings.Contains(body, t) {
					score++
				}
			}
			if score > 0 {
				hits = append(hits, scored{blk, score})
			}
			return nil
		})
	})
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].blk.Seq > hits[j].blk.Seq
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]recallBlock, len(hits))
	for i, h := range hits {
		out[i] = h.blk
	}
	return out
}

func recallTokens(s string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r >= 'à' && r <= 'ÿ')
	}) {
		if len([]rune(w)) >= 2 {
			out[w] = struct{}{}
		}
	}
	return out
}

func recallLabel(role, toolName, content string) string {
	head := ""
	for _, line := range strings.Split(content, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			head = s
			break
		}
	}
	if r := []rune(head); len(r) > 70 {
		head = strings.TrimSpace(string(r[:70])) + "…"
	}
	tag := role
	if role == "tool" && toolName != "" {
		tag = toolName
	}
	if head == "" {
		return tag
	}
	return tag + ": " + head
}

func toolRecall(args map[string]any) string {
	id, _ := args["id"].(string)
	if strings.TrimSpace(id) == "" {
		return "[erreur] id manquant"
	}
	blk, ok := recallGet(id)
	if !ok {
		return fmt.Sprintf("[erreur] bloc %q introuvable — vérifie l'id, ou utilise recall_search pour le retrouver par mots-clés", id)
	}
	return fmt.Sprintf("[%s — %s, rappelé verbatim]\n%s", blk.ID, blk.Label, blk.Content)
}

func toolRecallSearch(args map[string]any) string {
	q, _ := args["query"].(string)
	if strings.TrimSpace(q) == "" {
		return "[erreur] query manquante"
	}
	lim := 0
	if v, ok := args["limit"].(float64); ok {
		lim = int(v)
	}
	hits := recallSearch(q, lim)
	if len(hits) == 0 {
		return "[aucun bloc archivé ne correspond]"
	}
	var b strings.Builder
	b.WriteString("Blocs trouvés (rappelle le bon avec recall(id)) :\n")
	for _, h := range hits {
		snippet := recallSnippet(h.Content, 160)
		fmt.Fprintf(&b, "- %s — %s\n  %s\n", h.ID, h.Label, snippet)
	}
	return strings.TrimRight(b.String(), "\n")
}

func recallSnippet(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n])) + "…"
	}
	return s
}

func withRecallTools(tools []Tool, msgs []Message) []Tool {
	for _, m := range msgs {
		if m.Role == "user" {
			if t := msgText(m); strings.HasPrefix(t, compactSummaryPrefix) && strings.Contains(t, "recall(id)") {
				return tools
			}
		}
	}
	out := tools[:0:0]
	for _, t := range tools {
		if t.Function.Name != "recall" && t.Function.Name != "recall_search" {
			out = append(out, t)
		}
	}
	return out
}

func recallTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "recall",
			Description: "Bring back the full, verbatim content of an earlier block that was archived when the conversation was compacted. Use the id shown as recall:rN in the compacted summary (e.g. r7).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "description": "The block id, e.g. \"r7\"."},
				},
				"required": []string{"id"},
			},
		},
	}
}

func recallSearchTool() Tool {
	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "recall_search",
			Description: "Search the archived earlier history (turns removed during compaction) by keywords, to find a block and its recall id when it is not listed in the current summary. Then use recall(id) to bring it back.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Keywords describing the block you're looking for."},
					"limit": map[string]any{"type": "integer", "description": fmt.Sprintf("Default %d, max %d", recallSearchDefault, recallSearchMax)},
				},
				"required": []string{"query"},
			},
		},
	}
}
