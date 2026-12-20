//go:build !windows

package aidros

const restartArg = "restart-after-update"

func scheduleAppRestart() (bool, string) { return false, "" }

func cmdRestartAfterUpdate([]string) error { return nil }
