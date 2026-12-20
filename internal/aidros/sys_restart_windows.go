//go:build windows

package aidros

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

const restartArg = "restart-after-update"

func scheduleAppRestart() (bool, string) {
	exe, err := os.Executable()
	if err != nil {
		return false, ""
	}
	cmd := spawnDetached(exe, restartArg, strconv.Itoa(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return false, ""
	}
	_ = cmd.Process.Release()

	go func() {
		time.Sleep(1500 * time.Millisecond)
		os.Exit(0)
	}()
	return true, "Aidros redémarre — la page se reconnectera toute seule dans quelques secondes."
}

func cmdRestartAfterUpdate(args []string) error {
	if len(args) > 0 {
		if pid, err := strconv.Atoi(args[0]); err == nil {
			waitForExit(pid, 30*time.Second)
		}
	}
	target := installedExePath()
	if _, err := os.Stat(target); err != nil {
		if self, e := os.Executable(); e == nil {
			target = self
		}
	}
	os.Setenv(envRestarted, "1")
	if !launch(target) {
		return fmt.Errorf("relance de %s impossible", target)
	}
	return nil
}

func waitForExit(pid int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !pidAlive(pid) {
			time.Sleep(500 * time.Millisecond)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}
