//go:build windows

package aidros

import (
	"os"

	"github.com/getlantern/systray"
)

func runTray(url string) {
	systray.Run(func() {
		title, tip, ouvrir, quitter, avisQuitter := libellesTray()
		if parallelBuild() {
			avisQuitter = "Arrêter cette copie et son encodeur"
		}
		systray.SetIcon(trayIcon())
		systray.SetTitle(title)
		systray.SetTooltip(tip)
		mOpen := systray.AddMenuItem(ouvrir, "Ouvrir l'interface")
		systray.AddSeparator()
		mQuit := systray.AddMenuItem(quitter, avisQuitter)

		go func() {
			for {
				select {
				case <-mOpen.ClickedCh:
					if !focusAppWindow() {
						_ = openAppWindow(url)
					}
				case <-mQuit.ClickedCh:
					systray.Quit()
					return
				}
			}
		}()
	}, func() {
		if parallelBuild() {
			stopEmbeddingServer()
			_ = parallelServiceAction("stop")
		} else {
			_ = svcStop(false)
		}
		os.Exit(0)
	})
}

func trayIcon() []byte { return BrandICO(16, 20, 24, trayIconSize, 40, 48) }
