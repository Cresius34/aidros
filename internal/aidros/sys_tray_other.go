//go:build !windows && !darwin

package aidros

func runTray(url string) {
	select {}
}
