package shell

import (
	"bytes"
	"encoding/binary"

	"golang.org/x/sys/unix"
)

// processCommandLine is the command line of process pid, from the
// kern.procargs2 sysctl, else its name; "" when it is gone.
func processCommandLine(pid int) string {
	if b, err := unix.SysctlRaw("kern.procargs2", pid); err == nil {
		if args := procArgs(b); len(args) > 0 {
			return clipCommandLine(string(bytes.Join(args, []byte(" "))))
		}
	}
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return ""
	}
	return unix.ByteSliceToString(kp.Proc.P_comm[:])
}

// procArgs reads the arguments from a kern.procargs2 buffer: argc as a
// 32-bit integer, the executable path, NUL padding, then argc arguments
// each ended by NUL.
func procArgs(b []byte) [][]byte {
	if len(b) < 4 {
		return nil
	}
	argc := int(binary.LittleEndian.Uint32(b))
	rest := b[4:]
	i := bytes.IndexByte(rest, 0)
	if i < 0 {
		return nil
	}
	rest = bytes.TrimLeft(rest[i:], "\x00")
	var args [][]byte
	for len(args) < argc && len(rest) > 0 {
		j := bytes.IndexByte(rest, 0)
		if j < 0 {
			args = append(args, rest)
			break
		}
		args = append(args, rest[:j])
		rest = rest[j+1:]
	}
	return args
}
