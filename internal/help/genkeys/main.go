// Command genkeys writes the Keys help page, topics/keys.md, from kc's key
// tables. `go generate ./internal/help` runs it in internal/help.
package main

import (
	"fmt"
	"os"

	"github.com/stokaro/kc/internal/help"
)

func main() {
	if err := os.WriteFile("topics/keys.md", []byte(help.KeysPage()), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
