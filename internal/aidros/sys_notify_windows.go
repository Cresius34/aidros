//go:build windows

package aidros

func notifyUser(title, text string) {
	messageBox(text, title, mbIconInfo)
}
