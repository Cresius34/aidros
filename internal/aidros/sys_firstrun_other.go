//go:build !windows

package aidros

func appFirstRun() bool {
	if len(ReadConfig()) == 0 {
		_ = cmdInstall(nil)
	}
	return false
}
