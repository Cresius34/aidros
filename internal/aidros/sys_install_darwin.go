//go:build darwin

package aidros

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const launchdPlistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>%s</string>
  </array>
  <key>UserName</key><string>%s</string>
  <key>WorkingDirectory</key><string>%s</string>
  <key>EnvironmentVariables</key>
  <dict><key>AIDROS_HOME</key><string>%s</string><key>AJEAN_HOME</key><string>%s</string></dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key>
  <dict><key>SuccessfulExit</key><false/></dict>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`

func unitArgs() map[string]string {
	return map[string]string{serviceName(): "serve", aidrosUnitName: "web"}
}

func installServices(targetUser, ajeanHome string) error {
	exe := installedExePath()
	for name, arg := range unitArgs() {
		logPath := filepath.Join(ajeanHome, name+".log")
		plist := fmt.Sprintf(launchdPlistTemplate,
			launchdLabel(name), exe, arg, targetUser, ajeanHome, ajeanHome, ajeanHome, logPath, logPath)
		path := launchdPlistPath(name)
		if err := os.WriteFile(path, []byte(plist), 0o644); err != nil {
			return err
		}
		fmt.Printf("  %s %s\n", green("✓"), path)
	}
	return nil
}

func uninstallServices() {
	for _, name := range append([]string{aidrosUnitName, serviceName()}, aidrosUnitNamesAvant()...) {
		_ = exec.Command("launchctl", "unload", "-w", launchdPlistPath(name)).Run()
		if err := os.Remove(launchdPlistPath(name)); err == nil {
			fmt.Printf("  %s %s\n", green("✓"), launchdPlistPath(name))
		}
	}
}
