// Package shellhook adds kc's status hook to the start of the embedded
// shell (docs/adr/0383-shell-integration-hook.md). With the hook, bash,
// zsh, sh, dash, ash and fish 3 send an OSC 133 D mark with the exit status
// of each command before the next prompt, which kc's shell line reads.
// fish 4 sends the marks itself.
//
// The hook goes in through the way each shell finds its startup files:
// bash reads kc.bash given with --rcfile, zsh reads kc.zsh as .zshenv from
// ZDOTDIR, sh reads kc.sh from ENV, and fish runs kc.fish given with -C.
// Each script reads the user's own file first and leaves no trace in the
// environment.
package shellhook

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

//go:embed kc.bash kc.zsh kc.sh kc.fish
var scripts embed.FS

// Shell is a shell kc can add the hook to.
type Shell string

const (
	// Unknown is a shell kc does not know; it starts unchanged.
	Unknown Shell = ""
	Bash    Shell = "bash"
	Zsh     Shell = "zsh"
	// POSIX is sh, dash or ash: an interactive one reads the file ENV
	// names.
	POSIX Shell = "sh"
	Fish  Shell = "fish"
)

// Environment variables that carry the user's value while kc's script
// stands in for it. The scripts restore the value and remove these.
const (
	origZDOTDIR = "KC_ORIG_ZDOTDIR"
	origENV     = "KC_ORIG_ENV"
)

// Of returns the shell a program runs, from the name it is started with.
// bash started as sh behaves as sh, so the name decides.
func Of(name string) Shell {
	switch filepath.Base(name) {
	case "bash":
		return Bash
	case "zsh":
		return Zsh
	case "sh", "dash", "ash":
		return POSIX
	case "fish":
		return Fish
	}
	return Unknown
}

// DefaultRoot is where kc keeps the startup files: ~/.kc/shell.
func DefaultRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".kc", "shell"), nil
}

// Prepare changes cmd so that the shell it starts loads the hook, and
// returns which shell that is. cmd starts the shell named by cmd.Args[0]
// with cmd.Env. The file the shell reads is written into a directory
// under root that belongs to this version of the scripts. A shell kc does
// not know is left alone, and on an error cmd is not changed.
func Prepare(cmd *exec.Cmd, root string) (Shell, error) {
	if len(cmd.Args) == 0 {
		return Unknown, nil
	}
	shell := Of(cmd.Args[0])
	switch shell {
	case Bash:
		path, err := install(root, "kc.bash", "kc.bash")
		if err != nil {
			return shell, err
		}
		cmd.Args = append(cmd.Args, "--rcfile", path)
	case Zsh:
		path, err := install(root, "kc.zsh", filepath.Join("zsh", ".zshenv"))
		if err != nil {
			return shell, err
		}
		cmd.Env = standIn(cmd.Env, "ZDOTDIR", origZDOTDIR, filepath.Dir(path))
	case POSIX:
		path, err := install(root, "kc.sh", "kc.sh")
		if err != nil {
			return shell, err
		}
		cmd.Env = standIn(cmd.Env, "ENV", origENV, path)
	case Fish:
		script, err := scripts.ReadFile("kc.fish")
		if err != nil {
			return shell, err
		}
		cmd.Args = append(cmd.Args, "-C", string(script))
	}
	return shell, nil
}

// standIn sets key to value in env and keeps the user's value of key, if
// there is one, in orig. A value of orig already in env is not the user's
// and goes. When key already points to value (kc started from a shell
// that kc started), the user's value is unknown and orig stays unset.
func standIn(env []string, key, orig, value string) []string {
	user, set := lookupEnv(env, key)
	env = withoutEnv(env, key, orig)
	if set && user != value {
		env = append(env, orig+"="+user)
	}
	return append(env, key+"="+value)
}

// lookupEnv returns the value of key in env. The last entry counts, as for
// exec.Cmd.
func lookupEnv(env []string, key string) (string, bool) {
	for _, e := range slices.Backward(env) {
		if v, ok := strings.CutPrefix(e, key+"="); ok {
			return v, true
		}
	}
	return "", false
}

// withoutEnv returns env without the entries of keys, in a new slice.
func withoutEnv(env []string, keys ...string) []string {
	out := make([]string, 0, len(env)+2)
	for _, e := range env {
		if name, _, _ := strings.Cut(e, "="); !slices.Contains(keys, name) {
			out = append(out, e)
		}
	}
	return out
}

// version names the directory of this kc's scripts, so that kc processes
// of different versions never read each other's files.
var version = func() string {
	h := sha256.New()
	names, _ := fs.Glob(scripts, "*") // The pattern is valid.
	for _, name := range names {
		data, _ := scripts.ReadFile(name) // Embedded files read.
		// A hash.Hash never returns an error.
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", name, len(data))
		_, _ = h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}()

// install makes sure the embedded script src is the file name in the
// directory of this version under root, and returns its path. The
// directories are private to the user (0700) and the file is 0600; a file
// with other content or mode is replaced atomically, so a shell that reads
// it while another kc writes sees one whole version. Nothing removes the
// files: they are the same for every kc of this version, and a shell reads
// them only while it starts.
func install(root, src, name string) (string, error) {
	data, err := scripts.ReadFile(src)
	if err != nil {
		return "", err
	}
	root = filepath.Clean(root)
	dir := filepath.Join(root, version)
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", fmt.Errorf("shell hook directory: %w", err)
	}
	// Each directory is checked before kc creates anything in it.
	dirs := []string{root, dir}
	if sub := filepath.Dir(path); sub != dir {
		dirs = append(dirs, sub)
	}
	for _, d := range dirs {
		if err := os.Mkdir(d, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("shell hook directory: %w", err)
		}
		if err := checkPrivate(d); err != nil {
			return "", err
		}
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return "", fmt.Errorf("shell hook directory: %w", err)
	}
	defer func() { _ = r.Close() }()
	if current(r, name, data) {
		return path, nil
	}
	if err := replace(r, name, data); err != nil {
		return "", fmt.Errorf("writing %s: %w", path, err)
	}
	return path, nil
}

// checkPrivate reports an error unless dir is a directory of this user
// that is not a symbolic link. A directory that others may read or write
// is made 0700.
func checkPrivate(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("shell hook directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("shell hook directory %s: not a directory", dir)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return fmt.Errorf("shell hook directory %s: owned by user %d", dir, st.Uid)
	}
	if info.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("shell hook directory: %w", err)
		}
	}
	return nil
}

// current reports whether name under r is a regular 0600 file that holds
// data.
func current(r *os.Root, name string, data []byte) bool {
	info, err := r.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		return false
	}
	got, err := r.ReadFile(name)
	return err == nil && bytes.Equal(got, data)
}

// replace writes data to a new 0600 file next to name and renames it over
// name.
func replace(r *os.Root, name string, data []byte) (err error) {
	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix) // crypto/rand.Read does not fail.
	tmp := name + ".tmp-" + hex.EncodeToString(suffix)
	f, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = r.Remove(tmp) // Best effort; the error says what failed.
		}
	}()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := r.Chmod(tmp, 0o600); err != nil {
		return err
	}
	if err := r.Rename(tmp, name); err != nil {
		return err
	}
	return nil
}
