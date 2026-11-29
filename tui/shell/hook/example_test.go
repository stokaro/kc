package hook_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/stokaro/kc/tui/shell/hook"
)

// version matches the directory of one version of the scripts.
var version = regexp.MustCompile(`\$ROOT/[0-9a-f]{12}/`)

// show prints s with the temporary root as $ROOT and the version directory
// as <version>, so that the output does not depend on either.
func show(root, s string) string {
	s = strings.ReplaceAll(s, root, "$ROOT")
	return version.ReplaceAllString(filepath.ToSlash(s), "$$ROOT/<version>/")
}

// This example prepares the commands that start bash and zsh, writing the
// startup scripts into a temporary root. A program then starts the command
// in its terminal; the example only prints what Prepare changed.
func ExamplePrepare() {
	root, err := os.MkdirTemp("", "hook-example-")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(root) }()

	bash := exec.Command("bash", "-i")
	bash.Env = []string{"HOME=/home/user"}
	shell, err := hook.Prepare(bash, root)
	if err != nil {
		panic(err)
	}
	fmt.Println(shell, show(root, strings.Join(bash.Args, " ")))

	zsh := exec.Command("/bin/zsh")
	zsh.Env = []string{"HOME=/home/user", "ZDOTDIR=/home/user/.config/zsh"}
	shell, err = hook.Prepare(zsh, root)
	if err != nil {
		panic(err)
	}
	fmt.Println(shell, show(root, strings.Join(zsh.Env, " ")))

	unknown := exec.Command("tclsh")
	shell, _ = hook.Prepare(unknown, root)
	fmt.Printf("%q %v\n", shell, unknown.Args)
	// Output:
	// bash bash -i --rcfile $ROOT/<version>/kc.bash
	// zsh HOME=/home/user KC_ORIG_ZDOTDIR=/home/user/.config/zsh ZDOTDIR=$ROOT/<version>/zsh
	// "" [tclsh]
}

// This example finds the shell from the name a program starts it with.
func ExampleOf() {
	for _, name := range []string{"/bin/bash", "dash", "/usr/bin/fish", "nu"} {
		fmt.Printf("%s: %q\n", name, hook.Of(name))
	}
	// Output:
	// /bin/bash: "bash"
	// dash: "sh"
	// /usr/bin/fish: "fish"
	// nu: ""
}
