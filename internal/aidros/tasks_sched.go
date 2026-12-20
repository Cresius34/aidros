package aidros

import (
	"sync"
	"time"
)

var taskSchedOnce sync.Once

func StartTaskScheduler() {
	taskSchedOnce.Do(func() { go taskSchedLoop() })
}

func taskSchedLoop() {
	primeNextRuns()
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for range t.C {
		tickTasks(time.Now())
	}
}

func primeNextRuns() {
	now := time.Now()
	for _, t := range listTasks() {
		if !t.Enabled {
			continue
		}
		if t.NextRun == 0 || (t.NoCatchup && t.NextRun < now.UnixMilli()) {
			t.NextRun = computeNextRun(t.Schedule, t.TZ, now)
			_ = saveTask(t)
		}
	}
}

func rescheduleEnabledFromNow() {
	now := time.Now()
	for _, t := range listTasks() {
		if !t.Enabled {
			continue
		}
		t.NextRun = computeNextRun(t.Schedule, t.TZ, now)
		_ = saveTask(t)
	}
}

func tickTasks(now time.Time) {
	if tasksPaused() {
		return
	}
	nowMs := now.UnixMilli()
	for _, t := range listTasks() {
		if !t.Enabled {
			continue
		}
		if t.NextRun == 0 {
			t.NextRun = computeNextRun(t.Schedule, t.TZ, now)
			_ = saveTask(t)
			continue
		}
		if t.NextRun <= nowMs {
			runTask(t)
			return
		}
	}
}
