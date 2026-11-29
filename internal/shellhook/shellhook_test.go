package shellhook

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOf(t *testing.T) {
	for name, want := range map[string]Shell{
		"/bin/bash":             Bash,
		"/opt/homebrew/bin/zsh": Zsh,
		"/bin/sh":               POSIX,
		"dash":                  POSIX,
		"/tmp/x/ash":            POSIX,
		"/usr/bin/fish":         Fish,
		"/bin/ksh":              Unknown,
		"/usr/bin/nu":           Unknown,
		"/tmp/shell":            Unknown,
		"":                      Unknown,
	} {
		if got := Of(name); got != want {
			t.Errorf("Of(%q) = %q, want %q", name, got, want)
		}
	}
}

func shellCmd(path string, env ...string) *exec.Cmd {
	cmd := exec.Command(path)
	cmd.Env = append([]string{"HOME=/home/u", "PATH=/usr/bin:/bin"}, env...)
	return cmd
}

// envOf is the value of key in cmd's environment, and whether it is set.
func envOf(cmd *exec.Cmd, key string) (string, bool) { return lookupEnv(cmd.Env, key) }

// Each shell gets the hook its own way; the user's value of the variable
// kc borrows is kept for the script, and nothing else changes.
func TestPrepare(t *testing.T) {
	root := filepath.Join(t.TempDir(), "shell")
	dir := filepath.Join(root, version)

	t.Run("bash", func(t *testing.T) {
		cmd := shellCmd("/bin/bash", "PROMPT_COMMAND=history -a")
		before := slices.Clone(cmd.Env)
		shell, err := Prepare(cmd, root)
		if err != nil || shell != Bash {
			t.Fatalf("Prepare = %q, %v", shell, err)
		}
		want := []string{"/bin/bash", "--rcfile", filepath.Join(dir, "kc.bash")}
		if !slices.Equal(cmd.Args, want) {
			t.Fatalf("args %q, want %q", cmd.Args, want)
		}
		if !slices.Equal(cmd.Env, before) {
			t.Fatalf("env changed: %q", cmd.Env)
		}
	})

	t.Run("zsh without ZDOTDIR", func(t *testing.T) {
		cmd := shellCmd("/bin/zsh", "KC_ORIG_ZDOTDIR=/stale")
		if shell, err := Prepare(cmd, root); err != nil || shell != Zsh {
			t.Fatalf("Prepare = %q, %v", shell, err)
		}
		if got, _ := envOf(cmd, "ZDOTDIR"); got != filepath.Join(dir, "zsh") {
			t.Fatalf("ZDOTDIR %q", got)
		}
		if got, ok := envOf(cmd, origZDOTDIR); ok {
			t.Fatalf("%s=%q for a user without ZDOTDIR", origZDOTDIR, got)
		}
		if len(cmd.Args) != 1 {
			t.Fatalf("args %q", cmd.Args)
		}
		if _, err := os.Stat(filepath.Join(dir, "zsh", ".zshenv")); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("zsh with ZDOTDIR", func(t *testing.T) {
		for _, zdotdir := range []string{"/home/u/.config/zsh", ""} {
			cmd := shellCmd("zsh", "ZDOTDIR="+zdotdir)
			if _, err := Prepare(cmd, root); err != nil {
				t.Fatal(err)
			}
			if got, ok := envOf(cmd, origZDOTDIR); !ok || got != zdotdir {
				t.Fatalf("%s=%q (set %v), want %q", origZDOTDIR, got, ok, zdotdir)
			}
			if n := strings.Count(strings.Join(cmd.Env, "\n"), "ZDOTDIR="); n != 2 {
				t.Fatalf("env %q, want one ZDOTDIR and one %s", cmd.Env, origZDOTDIR)
			}
		}
	})

	t.Run("zsh started by a shell kc started", func(t *testing.T) {
		cmd := shellCmd("zsh", "ZDOTDIR="+filepath.Join(dir, "zsh"))
		if _, err := Prepare(cmd, root); err != nil {
			t.Fatal(err)
		}
		if got, ok := envOf(cmd, origZDOTDIR); ok {
			t.Fatalf("%s=%q: kc's own directory is not the user's", origZDOTDIR, got)
		}
	})

	t.Run("sh, dash and ash", func(t *testing.T) {
		for _, path := range []string{"/bin/sh", "/bin/dash", "/tmp/bin/ash"} {
			cmd := shellCmd(path, "ENV=$HOME/.shrc")
			if shell, err := Prepare(cmd, root); err != nil || shell != POSIX {
				t.Fatalf("Prepare(%s) = %q, %v", path, shell, err)
			}
			if got, _ := envOf(cmd, "ENV"); got != filepath.Join(dir, "kc.sh") {
				t.Fatalf("%s: ENV %q", path, got)
			}
			if got, _ := envOf(cmd, origENV); got != "$HOME/.shrc" {
				t.Fatalf("%s: %s %q", path, origENV, got)
			}
		}
		cmd := shellCmd("/bin/sh")
		if _, err := Prepare(cmd, root); err != nil {
			t.Fatal(err)
		}
		if got, ok := envOf(cmd, origENV); ok {
			t.Fatalf("%s=%q for a user without ENV", origENV, got)
		}
	})

	t.Run("fish", func(t *testing.T) {
		cmd := shellCmd("/usr/bin/fish")
		before := slices.Clone(cmd.Env)
		if shell, err := Prepare(cmd, root); err != nil || shell != Fish {
			t.Fatalf("Prepare = %q, %v", shell, err)
		}
		if len(cmd.Args) != 3 || cmd.Args[1] != "-C" || !strings.Contains(cmd.Args[2], "fish_postexec") {
			t.Fatalf("args %q", cmd.Args)
		}
		if !slices.Equal(cmd.Env, before) {
			t.Fatalf("env changed: %q", cmd.Env)
		}
	})

	t.Run("unknown", func(t *testing.T) {
		for _, path := range []string{"/bin/ksh", "/tmp/shell"} {
			cmd := shellCmd(path, "ENV=/home/u/.kshrc")
			before, args := slices.Clone(cmd.Env), slices.Clone(cmd.Args)
			if shell, err := Prepare(cmd, root); err != nil || shell != Unknown {
				t.Fatalf("Prepare(%s) = %q, %v", path, shell, err)
			}
			if !slices.Equal(cmd.Env, before) || !slices.Equal(cmd.Args, args) {
				t.Fatalf("%s changed: args %q env %q", path, cmd.Args, cmd.Env)
			}
		}
	})
}

// The files are private and hold this kc's scripts; a file someone
// changed, or made readable by others, is replaced.
func TestPrepareWritesPrivateFiles(t *testing.T) {
	root := filepath.Join(t.TempDir(), "shell")
	if _, err := Prepare(shellCmd("/bin/bash"), root); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, version)
	path := filepath.Join(dir, "kc.bash")
	for _, d := range []string{root, dir} {
		mode(t, d, fs.ModeDir|0o700)
	}
	mode(t, path, 0o600)
	want, err := scripts.ReadFile("kc.bash")
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("echo changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A mode another user can read is replaced too.
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(shellCmd("/bin/bash"), root); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("the changed file stayed:\n%s", got)
	}
	mode(t, path, 0o600)
	if leftovers, _ := filepath.Glob(filepath.Join(dir, "*.tmp-*")); len(leftovers) != 0 {
		t.Fatalf("temporary files left: %q", leftovers)
	}

	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(shellCmd("/bin/bash"), root); err != nil {
		t.Fatal(err)
	}
	mode(t, dir, fs.ModeDir|0o700)
}

// A symbolic link in place of the directory may point anywhere: kc
// refuses it and starts the shell without the hook.
func TestPrepareRefusesASymlinkedDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "shell")
	elsewhere := t.TempDir()
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(root, version)); err != nil {
		t.Fatal(err)
	}
	cmd := shellCmd("/bin/zsh")
	before := slices.Clone(cmd.Env)
	if _, err := Prepare(cmd, root); err == nil {
		t.Fatal("Prepare used a symbolic link")
	}
	if !slices.Equal(cmd.Env, before) || len(cmd.Args) != 1 {
		t.Fatalf("cmd changed after the error: args %q env %q", cmd.Args, cmd.Env)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Fatalf("wrote through the link: %v", entries)
	}
}

func mode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode() & (fs.ModeDir | fs.ModeSymlink | fs.ModePerm); got != want {
		t.Fatalf("%s: mode %v, want %v", path, got, want)
	}
}
