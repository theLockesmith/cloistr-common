// Command printversion prints buildinfo.Get() as JSON. Built by the buildinfo
// tests with injected -ldflags.
package main

import (
	"encoding/json"
	"os"

	"git.aegis-hq.xyz/coldforge/cloistr-common/buildinfo"
)

func main() {
	_ = json.NewEncoder(os.Stdout).Encode(buildinfo.Get())
}
