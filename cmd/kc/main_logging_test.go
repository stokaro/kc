package main

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	klog "k8s.io/klog/v2"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"
)

func TestSetupControllerRuntimeLoggerAlignsVerbosity(t *testing.T) {
	klogState := klog.CaptureState()
	defer klogState.Restore()

	origCtrlLogger := ctrllog.Log
	defer ctrllog.SetLogger(origCtrlLogger)

	origLogWriter := log.Writer()
	origLogFlags := log.Flags()
	defer func() {
		log.SetOutput(origLogWriter)
		log.SetFlags(origLogFlags)
	}()

	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)

	switchLogger, logPath := setupControllerRuntimeLogger(3)
	if switchLogger == nil {
		t.Fatalf("expected switch logger callback for verbosity >=1")
	}
	expectedLogPath := filepath.Join(tempHome, ".kc", "debug.log")
	if logPath != expectedLogPath {
		t.Fatalf("expected log path %q, got %q", expectedLogPath, logPath)
	}

	if !ctrllog.Log.V(2).Enabled() {
		t.Fatalf("expected controller-runtime logger to enable V(2)")
	}
	if ctrllog.Log.V(4).Enabled() {
		t.Fatalf("expected controller-runtime logger to disable V(4)")
	}
	if !klog.V(klog.Level(2)).Enabled() {
		t.Fatalf("expected klog V(2) to be enabled")
	}
	if klog.V(klog.Level(4)).Enabled() {
		t.Fatalf("expected klog V(4) to be disabled")
	}

	switchLogger()

	klog.V(klog.Level(2)).InfoS("klog verbosity check", "source", "klog")
	ctrllog.Log.V(2).Info("controller-runtime verbosity check")
	klog.Flush()

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("reading log file: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "klog verbosity check") {
		t.Fatalf("expected klog output in log file, got: %q", content)
	}
	if !strings.Contains(content, "controller-runtime verbosity check") {
		t.Fatalf("expected controller-runtime output in log file, got: %q", content)
	}
}

// restoreLoggers puts back the loggers setupControllerRuntimeLogger
// replaces.
func restoreLoggers(t *testing.T) {
	t.Helper()
	klogState := klog.CaptureState()
	origCtrlLogger := ctrllog.Log
	origLogWriter := log.Writer()
	origLogFlags := log.Flags()
	t.Cleanup(func() {
		klogState.Restore()
		ctrllog.SetLogger(origCtrlLogger)
		log.SetOutput(origLogWriter)
		log.SetFlags(origLogFlags)
	})
}

// The log of the run that went wrong was deleted when kc was started again
// to look at it (#386); it is kept as debug.log.1 now, and the new log
// starts empty.
func TestDebugLogKeepsThePreviousRun(t *testing.T) {
	restoreLoggers(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".kc")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "debug.log")
	if err := os.WriteFile(logPath+".1", []byte("two runs ago\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("previous run\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	switchLogger, got := setupControllerRuntimeLogger(1)
	if switchLogger == nil || got != logPath {
		t.Fatalf("setupControllerRuntimeLogger(1) = %v, %q; want a switch and %q", switchLogger != nil, got, logPath)
	}
	switchLogger()
	// controller-runtime's logger keeps the sink of the first test that
	// set one; the standard logger follows every setup.
	log.Print("this run")

	previous, err := os.ReadFile(logPath + ".1")
	if err != nil {
		t.Fatalf("the previous log was not kept: %v", err)
	}
	if string(previous) != "previous run\n" {
		t.Fatalf("debug.log.1 = %q, want the previous run's log", previous)
	}
	current, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(current), "previous run") || !strings.Contains(string(current), "this run") {
		t.Fatalf("debug.log = %q, want only this run", current)
	}
}

// kc --help said nothing about the configuration file, the help inside kc
// or the debug log, and called --v a klog level (#386).
func TestHelpNamesConfigHelpAndDebugLog(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	var cli cliFlags
	parser, err := kong.New(&cli, append(cliOptions(),
		kong.Writers(&out, &out),
		kong.Exit(func(code int) { panic(exitCalled{code: code}) }),
	)...)
	if err != nil {
		t.Fatalf("kong.New: %v", err)
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(exitCalled); !ok {
					panic(r)
				}
			}
		}()
		_, _ = parser.Parse([]string{"--help"})
	}()
	help := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{"~/.kc/config.yaml", "Options > Configuration file", "F1", "~/.kc/debug.log", "debug.log.1", "every HTTP request"} {
		if !strings.Contains(help, want) {
			t.Errorf("--help does not mention %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(help, "klog verbosity") {
		t.Errorf("--help still describes --v as a klog level:\n%s", out.String())
	}
}
