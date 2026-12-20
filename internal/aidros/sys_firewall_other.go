//go:build !windows

package aidros

func firewallOpen(int) error  { return nil }
func firewallClose(int) error { return nil }

func firewallState(int) string { return "inconnu" }

func firewallManualHint(int) string { return "" }
