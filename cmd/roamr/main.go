// Command roamr recommends the best WiFi network for your current location.
package main

import (
	"os"

	"github.com/sourabh-khot65/roamr/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
