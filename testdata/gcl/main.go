// Command gcl is golangci-lint with the idiomcheck module plugin, the binary
// `golangci-lint custom` builds, for TestNolint.
package main

import (
	"fmt"
	"os"

	"github.com/golangci/golangci-lint/v2/pkg/commands"
	"github.com/golangci/golangci-lint/v2/pkg/exitcodes"

	_ "github.com/maruel/idiomcheck"
)

func main() {
	if err := commands.Execute(commands.BuildInfo{}); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(exitcodes.Failure)
	}
}
