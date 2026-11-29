//go:build linux || darwin

package shell

import (
	"os"

	"golang.org/x/sys/unix"
)

// ptyForeground returns a function that asks the pty master ptmx which
// process group holds the terminal (tcgetpgrp), or -1. It goes through
// SyscallConn, which holds the descriptor for the call and fails once the
// emulator has closed ptmx.
func ptyForeground(ptmx *os.File) func() int {
	raw, err := ptmx.SyscallConn()
	if err != nil {
		return func() int { return -1 }
	}
	return func() int {
		g := -1
		err := raw.Control(func(fd uintptr) {
			// #nosec G115 -- a file descriptor fits in an int.
			if v, err := unix.IoctlGetInt(int(fd), unix.TIOCGPGRP); err == nil {
				g = v
			}
		})
		if err != nil {
			return -1
		}
		return g
	}
}
