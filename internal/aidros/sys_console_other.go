//go:build !windows && !darwin

package aidros

func setupConsole() bool { return true }

func appWarning() string { return "" }
