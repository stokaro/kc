package shell

import (
	"os"
	"strconv"
	"strings"
)

// processCommandLine is the command line of process pid, from /proc, or
// "" when it is gone.
func processCommandLine(pid int) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return ""
	}
	args := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
	return clipCommandLine(strings.Join(args, " "))
}
