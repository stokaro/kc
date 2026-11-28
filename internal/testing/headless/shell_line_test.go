package headless_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestHeadlessShellLine runs commands on the shell line of the real kc
// binary (#383): a running command shows on the command line, and its end
// shows its last line with the exit status. /bin/sh reports the status
// through kc's status hook (terminal.shellIntegration, on by default);
// with the hook turned off in the configuration file the notice says
// "done". kubectl is the one of the envtest assets, against envtest.
func TestHeadlessShellLine(t *testing.T) {
	if os.Getenv("KC_HEADLESS") != "1" {
		t.Skip("run make test-headless for the binary smoke test")
	}
	kubectl := envtestKubectl(t)
	_, home, kubeconfig := smokeCluster(t)
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Second)
	t.Cleanup(cancel)
	env := []string{
		"PATH=" + filepath.Dir(kubectl) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"PS1=$ ", "ENV=",
	}
	s := startKC(t, ctx, home, kubeconfig, env...)
	s.until(ctx, "initial panels", smokeReady)

	s.send("text sleep 2\nkey enter")
	s.until(ctx, "the running line", func(screen string) bool {
		return strings.Contains(screen, "running: sleep 2 · C-o view · C-c stop")
	})
	s.until(ctx, "the end of sleep", func(screen string) bool {
		return strings.Contains(screen, "exit 0 · C-o shows all")
	})

	s.send("text kubectl get nosuchthing\nkey enter")
	s.until(ctx, "kubectl's error with its status", func(screen string) bool {
		return strings.Contains(screen, `exit 1 · error: the server doesn't have a resource type "nosuchthing" · C-o shows all`)
	})

	// printf, a builtin of sh, sends the marks of another integration; the
	// mark of kc's hook that follows changes nothing.
	s.send(`text printf '\033]133;C\007error: marked\n\033]133;D;4\007'` + "\nkey enter")
	s.until(ctx, "the exit status", func(screen string) bool {
		return strings.Contains(screen, "exit 4 · error: marked · C-o shows all")
	})
	s.quit(ctx)

	// Without the hook /bin/sh sends no marks. kc then keeps only what it
	// reads while a process of the command holds the terminal, so the
	// command waits after its output.
	cfg := filepath.Join(home, ".kc", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(cfg), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("terminal:\n  shellIntegration: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s = startKC(t, ctx, home, kubeconfig, env...)
	s.until(ctx, "initial panels without the hook", smokeReady)
	s.send("text (kubectl get nosuchthing; sleep 1)\nkey enter")
	s.until(ctx, "kubectl's error without a status", func(screen string) bool {
		return strings.Contains(screen, `done · error: the server doesn't have a resource type "nosuchthing" · C-o shows all`)
	})
	s.quit(ctx)
}
