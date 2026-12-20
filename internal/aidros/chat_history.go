package aidros

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type convArchive struct {
	ID           string     `json:"id"`
	Project      string     `json:"project,omitempty"`
	Title        string     `json:"title"`
	Fav          bool       `json:"fav,omitempty"`
	SavedAt      int64      `json:"saved_at"`
	Turns        int        `json:"turns"`
	Messages     []Message  `json:"messages"`
	Log          []LogEvent `json:"log"`
	Seq          int        `json:"seq"`
	CtxUsed      int        `json:"ctx_used"`
	CompactCount int        `json:"compact_count,omitempty"`
	Mode         string     `json:"mode,omitempty"`
}

type convArchiveMeta struct {
	ID      string `json:"id"`
	Project string `json:"project,omitempty"`
	Title   string `json:"title"`
	Fav     bool   `json:"fav"`
	Mode    string `json:"mode,omitempty"`
	SavedAt int64  `json:"saved_at"`
	Turns   int    `json:"turns"`
}

func archiveTitle(log []LogEvent) string {
	for _, ev := range log {
		if u, ok := ev.Delta["user"].(string); ok {
			t := strings.TrimSpace(u)
			t = strings.ReplaceAll(t, "\n", " ")
			if t == "" {
				continue
			}
			const max = 80
			if len([]rune(t)) > max {
				t = string([]rune(t)[:max]) + "…"
			}
			return t
		}
	}
	return "Conversation"
}

func countUserTurns(log []LogEvent) int {
	n := 0
	for _, ev := range log {
		if _, ok := ev.Delta["user"]; ok {
			n++
		}
	}
	return n
}

func saveArchive(a *convArchive) error {
	refImagesInMessages(a.Messages)
	refVideosInMessages(a.Messages)
	if err := putStoreJSON(bkChatHist, a.ID, a); err != nil {
		return err
	}
	if err := putStoreJSON(bkChatMeta, a.ID, convArchiveMeta{ID: a.ID, Project: a.Project, Title: a.Title, Fav: a.Fav, SavedAt: a.SavedAt, Turns: a.Turns, Mode: a.Mode}); err != nil {
		return err
	}
	_ = indexArchive(a)
	return nil
}

func loadArchive(id string) (*convArchive, bool) {
	for _, n := range tousLesNomsDeConv(id) {
		var a convArchive
		if !getStoreJSON(bkChatHist, n, &a) || a.ID == "" {
			continue
		}
		a.Mode = modeDuJour(a.Mode)
		return &a, true
	}
	return nil, false
}

func deleteArchive(id string) error {
	var premiereErr error
	for _, n := range tousLesNomsDeConv(id) {
		unindexArchive(n)
		deleteToolResultsFor(n)
		_ = putBytes(bkChatMeta, n, nil)
		if err := putBytes(bkChatHist, n, nil); err != nil && premiereErr == nil {
			premiereErr = err
		}
	}
	return premiereErr
}

func renameArchive(id, title string) error {
	a, ok := loadArchive(id)
	if !ok {
		return fmt.Errorf("conversation introuvable")
	}
	custom := strings.TrimSpace(title)
	if len([]rune(custom)) > 120 {
		custom = string([]rune(custom)[:120])
	}
	if custom == "" {
		a.Title = archiveTitle(a.Log)
	} else {
		a.Title = custom
	}
	return saveArchive(a)
}

func deleteNonFavIn(list []convArchiveMeta, activeID string) int {
	n := 0
	for _, m := range list {
		if m.Fav || m.ID == activeID {
			continue
		}
		if deleteArchive(m.ID) == nil {
			n++
		}
	}
	return n
}

func setArchiveFav(id string, fav bool) error {
	a, ok := loadArchive(id)
	if !ok {
		return fmt.Errorf("conversation introuvable")
	}
	a.Fav = fav
	return saveArchive(a)
}

func listArchives() []convArchiveMeta { return listArchivesForProject(activeProjectSlug()) }

func listAllArchives() []convArchiveMeta {
	metaKeys := allKV(bkChatMeta)
	out := make([]convArchiveMeta, 0, len(metaKeys))
	seen := map[string]bool{}
	for id := range metaKeys {
		var m convArchiveMeta
		if getStoreJSON(bkChatMeta, id, &m) && m.ID != "" && !convIDAdmis(m.ID) {
			m.Mode = modeDuJour(m.Mode)
			out = append(out, m)
			seen[m.ID] = true
		}
	}
	for _, id := range allKeys(bkChatHist) {
		if seen[id] || convIDAdmis(id) {
			continue
		}
		if a, ok := loadArchive(id); ok && a.ID != "" {
			m := convArchiveMeta{ID: a.ID, Project: a.Project, Title: a.Title, Fav: a.Fav, SavedAt: a.SavedAt, Turns: a.Turns, Mode: a.Mode}
			_ = putStoreJSON(bkChatMeta, a.ID, m)
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Fav != out[j].Fav {
			return out[i].Fav
		}
		return out[i].SavedAt > out[j].SavedAt
	})
	return out
}

func archiveProject(m convArchiveMeta) string {
	if p := strings.TrimSpace(m.Project); p != "" {
		return p
	}
	return defaultProjectSlug
}

func listArchivesForProject(slug string) []convArchiveMeta {
	all := listAllArchives()
	out := make([]convArchiveMeta, 0, len(all))
	for _, m := range all {
		if archiveProject(m) == slug {
			out = append(out, m)
		}
	}
	return out
}

func moveArchiveToProject(id, toSlug string) error {
	if !projectExists(toSlug) {
		return fmt.Errorf("projet cible introuvable")
	}
	if conv.currentID() == id {
		return fmt.Errorf("conversation en cours : ouvre-en une autre avant de la déplacer")
	}
	a, ok := loadArchive(id)
	if !ok {
		return fmt.Errorf("conversation introuvable")
	}
	if a.Mode == "base" {
		return fmt.Errorf("une conversation « Modèle de base » ne se range pas dans un projet")
	}
	if a.Mode == "fast" {
		a.Mode = "project"
	} else if a.Project == toSlug {
		return nil
	}
	a.Project = toSlug
	return saveArchive(a)
}

func tagOrphanArchives(slug string) {
	for _, m := range listAllArchives() {
		if strings.TrimSpace(m.Project) != "" {
			continue
		}
		if a, ok := loadArchive(m.ID); ok {
			a.Project = slug
			_ = saveArchive(a)
		}
	}
}

func (c *Conversation) snapshotForSession() *convArchive {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.Log) == 0 && len(c.Messages) == 0 {
		return nil
	}
	proj := c.Project
	if proj == "" {
		proj = activeProjectSlug()
	}
	if convIDAdmis(c.ID) {
		proj = aidrosTaskSlug
	}
	savedAt := time.Now().UnixMilli()
	if n := len(c.Log); n > 0 && c.Log[n-1].TS > 0 {
		savedAt = c.Log[n-1].TS
	}
	a := &convArchive{
		ID:           c.ID,
		Project:      proj,
		SavedAt:      savedAt,
		Messages:     append([]Message(nil), c.Messages...),
		Log:          append([]LogEvent(nil), c.Log...),
		Seq:          c.Seq,
		CtxUsed:      c.CtxUsed,
		CompactCount: c.CompactCount,
		Mode:         c.Mode,
	}
	a.Turns = countUserTurns(c.Log)
	if strings.TrimSpace(c.ActiveTitle) != "" {
		a.Title = c.ActiveTitle
	} else {
		a.Title = archiveTitle(c.Log)
	}
	a.Fav = c.ActiveFav
	return a
}

func (c *Conversation) upsertSession() {
	if a := c.snapshotForSession(); a != nil {
		_ = saveArchive(a)
	}
}

func (c *Conversation) upsertSessionMeta() {
	c.mu.Lock()
	if len(c.Log) == 0 && len(c.Messages) == 0 {
		c.mu.Unlock()
		return
	}
	m := convArchiveMeta{ID: c.ID, Project: c.Project, Fav: c.ActiveFav, Mode: c.Mode, Turns: countUserTurns(c.Log)}
	if m.Project == "" {
		m.Project = activeProjectSlug()
	}
	if convIDAdmis(c.ID) {
		m.Project = aidrosTaskSlug
	}
	m.SavedAt = time.Now().UnixMilli()
	if n := len(c.Log); n > 0 && c.Log[n-1].TS > 0 {
		m.SavedAt = c.Log[n-1].TS
	}
	if strings.TrimSpace(c.ActiveTitle) != "" {
		m.Title = c.ActiveTitle
	} else {
		m.Title = archiveTitle(c.Log)
	}
	c.mu.Unlock()
	_ = putStoreJSON(bkChatMeta, m.ID, m)
}

func syncActiveArchive(id string) {
	if id != "" && conv.currentID() == id {
		conv.upsertSession()
	}
}

func (c *Conversation) NewSession() string {
	c.upsertSession()
	c.Reset()
	return c.ID
}

func (c *Conversation) SwitchProject(slug string) error {
	if !projectExists(slug) {
		return fmt.Errorf("projet introuvable")
	}
	if convIDAdmis(c.currentID()) {
		return setActiveProject(slug)
	}
	if c.currentID() != "" {
		c.upsertSession()
	}
	if err := setActiveProject(slug); err != nil {
		return err
	}
	c.Stop()
	c.mu.Lock()
	c.Project = slug
	c.mu.Unlock()
	c.Reset()
	return nil
}

func (c *Conversation) OpenSession(id string) error {
	if id != "" && c.currentID() == id {
		return nil
	}
	a, ok := loadArchive(id)
	if !ok {
		return fmt.Errorf("session introuvable")
	}
	c.upsertSession()
	c.Stop()
	c.mu.Lock()
	c.ID = a.ID
	c.Project = archiveProject(convArchiveMeta{Project: a.Project})
	if quickMode(a.Mode) {
		c.Project = activeProjectSlug()
	}
	if convIDAdmis(a.ID) {
		c.Project = activeProjectSlug()
	}
	c.Messages = append([]Message(nil), a.Messages...)
	c.Log = append([]LogEvent(nil), a.Log...)
	c.Seq = a.Seq
	c.CtxUsed = a.CtxUsed
	c.CompactCount = a.CompactCount
	c.ActiveTitle = a.Title
	c.ActiveFav = a.Fav
	c.Mode = a.Mode
	c.epoch++
	c.pendingReplay = true
	c.Generating = false
	c.cancel = nil
	c.cond.Broadcast()
	c.mu.Unlock()
	c.persist()
	return nil
}

func (c *Conversation) currentID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ID
}

func (c *Conversation) setActiveTitleIfMatch(id, title string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ID == id {
		c.ActiveTitle = strings.TrimSpace(title)
	}
}

func (c *Conversation) setActiveFavIfMatch(id string, fav bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ID == id {
		c.ActiveFav = fav
	}
}

func (c *Conversation) DeleteSession(id string) error {
	if err := deleteArchive(id); err != nil {
		return err
	}
	deletePages(id)
	if c.currentID() == id {
		c.Reset()
	}
	return nil
}

func (c *Conversation) lockMode(want string) (mode string, fresh bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Mode == "" {
		c.Mode, fresh = want, true
	}
	return c.Mode, fresh
}

func (c *Conversation) unlockMode(mode string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Mode == mode && countUserTurns(c.Log) == 0 {
		c.Mode = ""
	}
}

func quickMode(mode string) bool { return mode == "fast" || mode == "base" }

func historyList(scope string) []convArchiveMeta {
	var src []convArchiveMeta
	if scope == "fast" || scope == "base" {
		src = listAllArchives()
		out := src[:0:0]
		for _, m := range src {
			if m.Mode == scope {
				out = append(out, m)
			}
		}
		return out
	}
	if scope == "quick" {
		src = listAllArchives()
	} else {
		src = listArchives()
	}
	out := src[:0:0]
	for _, m := range src {
		if quickMode(m.Mode) == (scope == "quick") {
			out = append(out, m)
		}
	}
	return out
}
