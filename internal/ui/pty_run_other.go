//go:build !unix

package ui

import (
	"io"
	"os"
	"os/exec"
)

// runOnTerminal runs cmd on kc's own terminal. Without a pseudo-terminal
// kc cannot keep what cmd prints, so record stays empty.
func runOnTerminal(cmd *exec.Cmd, stdin io.Reader, stdout, _ io.Writer) error {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, os.Stderr
	return cmd.Run()
}
