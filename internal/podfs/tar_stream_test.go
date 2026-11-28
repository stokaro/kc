package podfs

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTailBufferKeepsTheEnd(t *testing.T) {
	b := &tailBuffer{limit: 8}
	for _, s := range []string{"tar: ", "a: Permission denied\n", "tar: exit 2"} {
		if n, err := b.Write([]byte(s)); err != nil || n != len(s) {
			t.Fatalf("Write(%q) = %d, %v", s, n, err)
		}
	}
	if got := b.String(); got != ": exit 2" {
		t.Fatalf("tail = %q", got)
	}
}

func TestTarStreamNeedsExecConfig(t *testing.T) {
	s := &nativeSession{spec: SessionSpec{Namespace: "ns", Pod: "p", Container: "c"}}
	if _, err := s.TarStream(t.Context(), "/", "etc"); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("TarStream without a config = %v", err)
	}
}

// TestTarCreateScriptStopsTouchingTheHeartbeat runs the tar script with a
// slow touch: a heartbeat touch that is still running when the script exits
// must not create the file again afterwards. Before the fix the loop touched
// at once, so its first touch ran beside a short tar and outlived the script;
// a test's temporary directory then failed to clean up.
func TestTarCreateScriptStopsTouchingTheHeartbeat(t *testing.T) {
	env := needLocalTar(t)
	touch, err := exec.LookPath("touch")
	if err != nil {
		t.Skipf("touch not found: %v", err)
	}
	bin := t.TempDir()
	slow := "#!/bin/sh\nsleep 0.3\nexec " + touch + " \"$@\"\n"
	// #nosec G306 -- the fake touch must be executable; it lives in t.TempDir.
	if err := os.WriteFile(filepath.Join(bin, "touch"), []byte(slow), 0o700); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "hello")
	hb := filepath.Join(t.TempDir(), "alive")
	cmd := exec.CommandContext(t.Context(), "sh", "-c", tarCreateScript, "kc-copy", hb, root, "a.txt")
	cmd.Env = append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.Stdout = io.Discard
	if err := cmd.Run(); err != nil {
		t.Fatalf("tar script: %v", err)
	}
	if err := os.Remove(hb); err != nil {
		t.Fatalf("the script did not touch the heartbeat: %v", err)
	}
	time.Sleep(time.Second)
	if _, err := os.Stat(hb); err == nil {
		t.Fatal("a heartbeat touch ran after the script exited")
	}
}
