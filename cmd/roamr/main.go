// Command roamr recommends the best WiFi network for your current location.
package main

import (
	"os"

	"github.com/sourabh-khot65/roamr/internal/cli"
)

// version is stamped at release time via -ldflags "-X main.version=..."
// (see .goreleaser.yaml). It stays "dev" for local and go install builds.
var version = "dev"

func main() {
	os.Exit(cli.Run(os.Args[1:], version))
}
