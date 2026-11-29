//go:build !linux && !darwin

package shell

import "os"

// ptyForeground cannot ask the pty on this system: no command shows as
// running.
func ptyForeground(*os.File) func() int { return func() int { return -1 } }

func processCommandLine(int) string { return "" }
