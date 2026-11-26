// ajean-memory-test is the portable proof build. The regular cmd/aidros entry
// and its platform resources retain their official identity and defaults.
package main

import "github.com/cresius34/aidros/internal/aidros"

//go:generate goversioninfo -64 -icon=../aidros/icon.ico -o resource_windows_amd64.syso versioninfo.json
//go:generate goversioninfo -64 -arm -icon=../aidros/icon.ico -o resource_windows_arm64.syso versioninfo.json

func main() {
	aidros.BuildFlavor = "embedding-test"
	aidros.Main()
}
