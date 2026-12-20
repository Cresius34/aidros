//go:generate go run github.com/cresius34/aidros/tools/gen-icon icon.ico
//go:generate goversioninfo -64 -icon=icon.ico -o resource_windows_amd64.syso versioninfo.json
//go:generate goversioninfo -64 -arm -icon=icon.ico -o resource_windows_arm64.syso versioninfo.json
package main

import "github.com/cresius34/aidros/internal/aidros"

func main() { aidros.Main() }
