//go:build darwin

package aidros

import (
	"os"

	"github.com/getlantern/systray"
)

func runTray(url string) {
	systray.Run(func() {
		systray.SetTemplateIcon(brandTemplatePNG(trayIconSize), BrandIconPNG(trayIconSize))
		systray.SetTooltip("Aidros — votre IA locale")
		mOpen := systray.AddMenuItem("Ouvrir Aidros", "Ouvrir l'interface")
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quitter", "Arrêter Aidros")

		go func() {
			for {
				select {
				case <-mOpen.ClickedCh:
					_ = openAppWindow(url)
				case <-mQuit.ClickedCh:
					systray.Quit()
					return
				}
			}
		}()
	}, func() {
		os.Exit(0)
	})
}
