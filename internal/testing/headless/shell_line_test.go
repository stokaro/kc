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
// shows its last line, or its exit status when the shell sends OSC 133
// marks. kubectl is the one of the envtest assets, against envtest.
func TestHeadlessShellLine(t *testing.T) {
	if os.Getenv("KC_HEADLESS") != "1" {
		t.Skip("run make test-headless for the binary smoke test")
	}
	kubectl := envtestKubectl(t)
	_, home, kubeconfig := smokeCluster(t)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	t.Cleanup(cancel)
	s := startKC(t, ctx, home, kubeconfig,
		"PATH="+filepath.Dir(kubectl)+string(os.PathListSeparator)+os.Getenv("PATH"),
		"PS1=$ ", "ENV=")
	s.until(ctx, "initial panels", smokeReady)

	s.send("text sleep 2\nkey enter")
	s.until(ctx, "the running line", func(screen string) bool {
		return strings.Contains(screen, "running: sleep 2 · C-o view · C-c stop")
	})
	s.until(ctx, "the end of sleep", func(screen string) bool {
		return strings.Contains(screen, "done · C-o shows all")
	})

	s.send("text kubectl get nosuchthing\nkey enter")
	s.until(ctx, "kubectl's error", func(screen string) bool {
		return strings.Contains(screen, `done · error: the server doesn't have a resource type "nosuchthing" · C-o shows all`)
	})

	// printf, a builtin of sh, sends the marks a shell integration sends.
	s.send(`text printf '\033]133;C\007error: marked\n\033]133;D;4\007'` + "\nkey enter")
	s.until(ctx, "the exit status", func(screen string) bool {
		return strings.Contains(screen, "exit 4 · error: marked · C-o shows all")
	})
	s.quit(ctx)
}
