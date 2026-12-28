package aidros

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"sort"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

type Task struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Prompt     string    `json:"prompt"`
	Schedule   string    `json:"schedule"`
	TZ         string    `json:"tz"`
	Preset     string    `json:"preset"`
	Project    string    `json:"project"`
	Aidros     bool      `json:"jean,omitempty"`
	Kind       string    `json:"kind"`
	Script     string    `json:"script"`
	NoMem      bool      `json:"no_mem"`
	NoWeb      bool      `json:"no_web"`
	NoCatchup  bool      `json:"no_catchup"`
	Enabled    bool      `json:"enabled"`
	LastRun    int64     `json:"last_run"`
	NextRun    int64     `json:"next_run"`
	LastDurMs  int64     `json:"last_dur_ms"`
	LastOK     bool      `json:"last_ok"`
	LastError  string    `json:"last_error"`
	LastReport string    `json:"last_report"`
	History    []TaskRun `json:"history,omitempty"`

	Running bool `json:"-"`
}

type TaskRun struct {
	At     int64  `json:"at"`
	DurMs  int64  `json:"dur_ms"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	Report string `json:"report,omitempty"`
}

const taskHistoryMax = 20

func pushTaskRun(h []TaskRun, r TaskRun) []TaskRun {
	h = append([]TaskRun{r}, h...)
	if len(h) > taskHistoryMax {
		h = h[:taskHistoryMax]
	}
	return h
}

func newTaskID() string {
	var b [6]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(b[:])
}

func listTasks() []Task {
	var out []Task
	_ = view(bkTasks, func(b *bolt.Bucket) error {
		return b.ForEach(func(_, v []byte) error {
			var t Task
			if json.Unmarshal(v, &t) == nil {
				out = append(out, t)
			}
			return nil
		})
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func taskProject(t Task) string {
	if t.Aidros {
		return aidrosTaskSlug
	}
	p := strings.TrimSpace(t.Project)
	if p == "" || !projectExists(p) {
		return defaultProjectSlug
	}
	return p
}

func listTasksForProject(slug string) []Task {
	var out []Task
	for _, t := range listTasks() {
		if taskProject(t) == slug {
			out = append(out, t)
		}
	}
	return out
}

func getTask(id string) (Task, bool) {
	var t Task
	ok := getJSON(bkTasks, id, &t)
	return t, ok
}

func saveTask(t Task) error { return putJSON(bkTasks, t.ID, t) }

func deleteTask(id string) error { return putBytes(bkTasks, id, nil) }

func tasksPaused() bool { return getBool(bkState, "tasks_paused") }

func setTasksPaused(on bool) error { return putBool(bkState, "tasks_paused", on) }

func computeNextRun(schedule, tz string, from time.Time) int64 {
	next, err := nextAfter(schedule, tz, from)
	if err != nil {
		return 0
	}
	return next.UnixMilli()
}
