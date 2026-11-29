//go:build !unix

package shell

import (
	"io"
	"os"
	"os/exec"
)

// RunOnTerminal runs cmd on the program's own terminal. Without a
// pseudo-terminal it cannot keep what cmd prints, so record stays empty.
func RunOnTerminal(cmd *exec.Cmd, stdin io.Reader, stdout, _ io.Writer) error {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, os.Stderr
	return cmd.Run()
}
