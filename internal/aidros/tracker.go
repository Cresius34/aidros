package aidros

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type TrackerEvent struct {
	ID       string `json:"id"`
	TS       int64  `json:"ts"`
	Text     string `json:"text"`
	DateOnly bool   `json:"date_only,omitempty"`
}

type Tracker struct {
	Name   string         `json:"name"`
	Events []TrackerEvent `json:"events"`
}

func trackerKey(proj, slug string) string { return proj + "/" + slug }

func trackerLoad(slug string) (*Tracker, bool) { return trackerLoadIn(activeProjectSlug(), slug) }

func trackerLoadIn(proj, slug string) (*Tracker, bool) {
	var s Tracker
	if !getStoreJSON(bkTracker, trackerKey(proj, slug), &s) {
		return nil, false
	}
	return &s, true
}

func trackerSaveIn(proj, slug string, s *Tracker) error {
	sort.SliceStable(s.Events, func(i, j int) bool { return s.Events[i].TS < s.Events[j].TS })
	return putStoreJSON(bkTracker, trackerKey(proj, slug), s)
}

type trackerMeta struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Count    int    `json:"count"`
	FirstTS  int64  `json:"first_ts"`
	LastTS   int64  `json:"last_ts"`
	LastText string `json:"last_text"`
	last     *TrackerEvent
}

func trackerList() []trackerMeta { return trackerListIn(activeProjectSlug()) }

func trackerListIn(proj string) []trackerMeta {
	prefix := proj + "/"
	var out []trackerMeta
	for k := range allKV(bkTracker) {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		slug := strings.TrimPrefix(k, prefix)
		if s, ok := trackerLoadIn(proj, slug); ok {
			m := trackerMeta{Slug: slug, Name: s.Name, Count: len(s.Events)}
			if n := len(s.Events); n > 0 {
				m.FirstTS = s.Events[0].TS
				last := s.Events[n-1]
				m.LastTS = last.TS
				m.LastText = last.Text
				m.last = &last
			}
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastTS > out[j].LastTS })
	return out
}

func trackerAdd(name, when, text string) (string, error) {
	return trackerAddIn(activeProjectSlug(), name, when, text)
}

func trackerAddIn(proj, name, when, text string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("nom de tracker vide")
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("contenu vide")
	}
	ts, dateOnly, err := parseWhen(when)
	if err != nil {
		return "", err
	}
	slug := slugify(name)
	if slug == "" {
		slug = "tracker"
	}
	s, ok := trackerLoadIn(proj, slug)
	if !ok {
		s = &Tracker{Name: name}
	}
	if strings.TrimSpace(s.Name) == "" {
		s.Name = name
	}
	n := time.Now().UnixNano()
	for trackerHasID(s, fmt.Sprintf("%d", n)) {
		n++
	}
	id := fmt.Sprintf("%d", n)
	s.Events = append(s.Events, TrackerEvent{ID: id, TS: ts, Text: strings.TrimSpace(text), DateOnly: dateOnly})
	if err := trackerSaveIn(proj, slug, s); err != nil {
		return "", err
	}
	return id, nil
}

func trackerEditEvent(slug, id, when, text string) error {
	return trackerEditEventIn(activeProjectSlug(), slug, id, when, text)
}

func trackerEditEventIn(proj, slug, id, when, text string) error {
	s, ok := trackerLoadIn(proj, slug)
	if !ok {
		return fmt.Errorf("tracker introuvable")
	}
	for i := range s.Events {
		if s.Events[i].ID == id {
			if strings.TrimSpace(text) != "" {
				s.Events[i].Text = strings.TrimSpace(text)
			}
			if strings.TrimSpace(when) != "" {
				ts, dateOnly, err := parseWhen(when)
				if err != nil {
					return err
				}
				s.Events[i].TS = ts
				s.Events[i].DateOnly = dateOnly
			}
			return trackerSaveIn(proj, slug, s)
		}
	}
	return fmt.Errorf("événement introuvable")
}

func trackerDeleteEvent(slug, id string) error {
	return trackerDeleteEventIn(activeProjectSlug(), slug, id)
}

func trackerDeleteEventIn(proj, slug, id string) error {
	s, ok := trackerLoadIn(proj, slug)
	if !ok {
		return fmt.Errorf("tracker introuvable")
	}
	kept := s.Events[:0]
	found := false
	for _, e := range s.Events {
		if e.ID == id {
			found = true
			continue
		}
		kept = append(kept, e)
	}
	if !found {
		return fmt.Errorf("événement introuvable")
	}
	s.Events = kept
	return trackerSaveIn(proj, slug, s)
}

func trackerDelete(slug string) error { return trackerDeleteIn(activeProjectSlug(), slug) }

func trackerDeleteIn(proj, slug string) error {
	return putBytes(bkTracker, trackerKey(proj, slug), nil)
}

func trackerRenameIn(proj, slug, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return fmt.Errorf("nom vide")
	}
	s, ok := trackerLoadIn(proj, slug)
	if !ok {
		return fmt.Errorf("tracker introuvable")
	}
	newSlug := slugify(newName)
	if newSlug == "" {
		return fmt.Errorf("nom invalide")
	}
	if newSlug == slug {
		s.Name = newName
		return trackerSaveIn(proj, slug, s)
	}
	if _, exists := trackerLoadIn(proj, newSlug); exists {
		return fmt.Errorf("un tracker du même nom existe déjà")
	}
	s.Name = newName
	if err := trackerSaveIn(proj, newSlug, s); err != nil {
		return err
	}
	return trackerDeleteIn(proj, slug)
}

func trackerMoveIn(from, slug, toSlug string) error {
	if !projectExists(toSlug) {
		return fmt.Errorf("projet cible introuvable")
	}
	if from == toSlug {
		return nil
	}
	fromKey, toKey := trackerKey(from, slug), trackerKey(toSlug, slug)
	raw := getBytes(bkTracker, fromKey)
	if len(raw) == 0 {
		return fmt.Errorf("tracker introuvable")
	}
	if len(getBytes(bkTracker, toKey)) > 0 {
		return fmt.Errorf("un tracker du même nom existe déjà dans le projet cible")
	}
	if err := putBytes(bkTracker, toKey, raw); err != nil {
		return err
	}
	return putBytes(bkTracker, fromKey, nil)
}

func parseWhen(when string) (ts int64, dateOnly bool, err error) {
	w := strings.TrimSpace(when)
	if w == "" || strings.EqualFold(w, "now") || strings.EqualFold(w, "maintenant") {
		return time.Now().UnixMilli(), false, nil
	}
	w = strings.Replace(w, "T", " ", 1)
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02 15"} {
		if t, e := time.ParseInLocation(layout, w, time.Local); e == nil {
			return t.UnixMilli(), false, nil
		}
	}
	for _, layout := range []string{"2006-01-02", "2006-01", "2006"} {
		if t, e := time.ParseInLocation(layout, w, time.Local); e == nil {
			return t.UnixMilli(), true, nil
		}
	}
	return 0, false, fmt.Errorf("date non comprise : %q (attendu AAAA, AAAA-MM, AAAA-MM-JJ ou AAAA-MM-JJ HH:MM)", when)
}

func fmtTS(ts int64) string { return time.UnixMilli(ts).In(time.Local).Format("2006-01-02 15:04") }

func fmtEvent(e TrackerEvent) string {
	if e.DateOnly {
		return time.UnixMilli(e.TS).In(time.Local).Format("2006-01-02")
	}
	return fmtTS(e.TS)
}

func whenParts(when string) int {
	w := strings.TrimSpace(when)
	if w == "" {
		return 0
	}
	w = strings.Replace(w, "T", " ", 1)
	date := w
	if sp := strings.IndexByte(w, ' '); sp >= 0 {
		date = w[:sp]
		if strings.TrimSpace(w[sp:]) != "" {
			return 4
		}
	}
	return len(strings.Split(date, "-"))
}

func trackerView(name, when string) string {
	if strings.TrimSpace(name) == "" {
		return trackerOverview()
	}
	slug := slugify(name)
	s, ok := trackerLoad(slug)
	if !ok {
		return fmt.Sprintf("[aucun tracker « %s »] Trackers existants : appelle tracker() sans argument pour la liste, ou ajoute un point avec action:\"add\".", name)
	}
	if len(s.Events) == 0 {
		return fmt.Sprintf("Tracker « %s » : vide pour l'instant.", s.Name)
	}
	prefix := strings.Replace(strings.TrimSpace(when), "T", " ", 1)
	var match []TrackerEvent
	for _, e := range s.Events {
		if prefix == "" || strings.HasPrefix(fmtTS(e.TS), prefix) {
			match = append(match, e)
		}
	}
	level := whenParts(when)
	switch {
	case level == 0:
		return trackerSkeleton(s)
	case level == 1:
		if len(match) == 0 {
			return fmt.Sprintf("Tracker « %s » : rien en %s.", s.Name, when)
		}
		return trackerGroup(s.Name, when, match, "2006-01", "un mois", `when:"`+when+`-07"`)
	default:
		return trackerEvents(s.Name, when, match)
	}
}

func trackerOverview() string {
	list := trackerList()
	if len(list) == 0 {
		return "Aucun tracker dans ce projet. Crée-en un en ajoutant un point : action:\"add\", name:\"…\", text:\"…\" (when facultatif = maintenant)."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Trackers du projet (%d) :\n", len(list))
	for _, m := range list {
		span := ""
		if m.Count > 0 {
			span = fmt.Sprintf(" — %d points, du %s au %s", m.Count, fmtDay(m.FirstTS), fmtDay(m.LastTS))
		}
		fmt.Fprintf(&b, "- %s%s\n", m.Name, span)
	}
	b.WriteString("Zoom : tracker(name:\"<nom>\") pour le détail d'un tracker.")
	return b.String()
}

func trackerSkeleton(s *Tracker) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Tracker « %s » — %d points, du %s au %s\n", s.Name, len(s.Events), fmtDay(s.Events[0].TS), fmtDay(s.Events[len(s.Events)-1].TS))
	years := map[string]int{}
	var order []string
	for _, e := range s.Events {
		y := time.UnixMilli(e.TS).In(time.Local).Format("2006")
		if years[y] == 0 {
			order = append(order, y)
		}
		years[y]++
	}
	sort.Strings(order)
	parts := make([]string, 0, len(order))
	for _, y := range order {
		parts = append(parts, fmt.Sprintf("%s (%d)", y, years[y]))
	}
	fmt.Fprintf(&b, "Années : %s\n", strings.Join(parts, " · "))
	cur := time.Now().In(time.Local).Format("2006")
	var curEv []TrackerEvent
	for _, e := range s.Events {
		if strings.HasPrefix(fmtTS(e.TS), cur) {
			curEv = append(curEv, e)
		}
	}
	if len(curEv) > 0 {
		fmt.Fprintf(&b, "%s (année en cours) : %s\n", cur, monthsLine(curEv))
	}
	fmt.Fprintf(&b, "Zoom : tracker(name:\"%s\", when:\"2025\") pour une année · when:\"%s-07\" pour un mois.", s.Name, cur)
	return b.String()
}

func trackerGroup(name, when string, ev []TrackerEvent, layout, unit, example string) string {
	groups := map[string]int{}
	var order []string
	for _, e := range ev {
		g := time.UnixMilli(e.TS).In(time.Local).Format(layout)
		if groups[g] == 0 {
			order = append(order, g)
		}
		groups[g]++
	}
	sort.Strings(order)
	parts := make([]string, 0, len(order))
	for _, g := range order {
		parts = append(parts, fmt.Sprintf("%s (%d)", g, groups[g]))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Tracker « %s » en %s — %d points :\n%s\n", name, when, len(ev), strings.Join(parts, " · "))
	fmt.Fprintf(&b, "Zoom : %s pour %s.", example, unit)
	return b.String()
}

func trackerEvents(name, when string, ev []TrackerEvent) string {
	const cap = 60
	var b strings.Builder
	shown := ev
	trimmed := false
	if len(ev) > cap {
		shown = ev[len(ev)-cap:]
		trimmed = true
	}
	fmt.Fprintf(&b, "Tracker « %s »", name)
	if strings.TrimSpace(when) != "" {
		fmt.Fprintf(&b, " en %s", when)
	}
	if trimmed {
		fmt.Fprintf(&b, " — %d points (les %d plus récents ; affine le when pour les plus anciens) :\n", len(ev), cap)
	} else {
		fmt.Fprintf(&b, " — %d points :\n", len(ev))
	}
	for _, e := range shown {
		fmt.Fprintf(&b, "- [%s] %s — %s\n", e.ID, fmtEvent(e), e.Text)
	}
	b.WriteString("Modifier/supprimer : action:\"edit\"|\"delete\", name, id (l'identifiant entre crochets).")
	return b.String()
}

func monthsLine(ev []TrackerEvent) string {
	groups := map[string]int{}
	var order []string
	for _, e := range ev {
		g := time.UnixMilli(e.TS).In(time.Local).Format("2006-01")
		if groups[g] == 0 {
			order = append(order, g)
		}
		groups[g]++
	}
	sort.Strings(order)
	parts := make([]string, 0, len(order))
	for _, g := range order {
		parts = append(parts, fmt.Sprintf("%s (%d)", g, groups[g]))
	}
	return strings.Join(parts, " · ")
}

func fmtDay(ts int64) string { return time.UnixMilli(ts).In(time.Local).Format("2006-01-02") }

const trackerIndexPrefix = "Trackers (tracker tool)"

func trackerIndexMessage() (Message, bool) {
	if memMode() != MemAlways {
		return Message{}, false
	}
	list := trackerList()
	if len(list) == 0 {
		return Message{}, false
	}
	var b strings.Builder
	b.WriteString(trackerIndexPrefix + " — this is the COMPLETE list of your trackers, each with its LATEST point. To say which trackers exist or give a latest value, answer straight from this — do NOT call tracker with no arguments to list them, it would only repeat this. Call tracker(name[, when]) only to look further back in history, or with action \"add\"/\"edit\"/\"delete\" to change data.\n")
	for _, m := range list {
		last := ""
		if m.last != nil {
			last = " — " + m.last.Text + " (" + fmtEvent(*m.last) + ")"
		}
		fmt.Fprintf(&b, "- %s%s\n", m.Name, last)
	}
	return Message{Role: "system", Content: strings.TrimRight(b.String(), "\n")}, true
}

func hasTrackerIndex(msgs []Message) bool {
	for _, m := range msgs {
		if s, ok := m.Content.(string); ok && strings.HasPrefix(s, trackerIndexPrefix) {
			return true
		}
	}
	return false
}

func ensureTrackerIndexFront(msgs []Message) []Message {
	if hasTrackerIndex(msgs) {
		return msgs
	}
	if m, ok := trackerIndexMessage(); ok {
		return append([]Message{m}, msgs...)
	}
	return msgs
}

func trackerHasID(s *Tracker, id string) bool {
	for _, e := range s.Events {
		if e.ID == id {
			return true
		}
	}
	return false
}
