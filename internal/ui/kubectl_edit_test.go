package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestEditOutputLines(t *testing.T) {
	t.Parallel()
	// What vim sends around its screen with TERM=xterm-256color.
	editor := "\x1b[?1049h\x1b[22;0;0t\x1b[1;24r\x1b[?12h\x1b[?12l\x1b[27m\x1b[H\x1b[2J" +
		"apiVersion: v1\r\nkind: ConfigMap\r\n~\r\n\x1b[24;1H:wq\r" +
		"\x1b[?1l\x1b>\x1b[?1049l\x1b[23;0;0t"
	for _, tc := range []struct {
		name, transcript string
		want             []string
	}{
		{
			name:       "edited",
			transcript: editor + "configmap/demo edited\r\n",
			want:       []string{"configmap/demo edited"},
		},
		{
			name:       "cancelled",
			transcript: editor + "Edit cancelled, no changes made.\r\n",
			want:       []string{"Edit cancelled, no changes made."},
		},
		{
			// kubectl reopens the editor after an invalid edit; the reason
			// is in the file, and only the lines after the last editor count.
			name: "invalid, then closed without a change",
			transcript: editor + "error: configmaps \"demo\" is invalid\r\n" + editor +
				"A copy of your changes has been stored to \"/tmp/kubectl-edit-42.yaml\"\r\n" +
				"error: Edit cancelled, no valid changes were saved.\r\n",
			want: []string{
				`A copy of your changes has been stored to "/tmp/kubectl-edit-42.yaml"`,
				"error: Edit cancelled, no valid changes were saved.",
			},
		},
		{
			name:       "no editor",
			transcript: "Error from server (NotFound): configmaps \"gone\" not found\r\n",
			want:       []string{`Error from server (NotFound): configmaps "gone" not found`},
		},
		{
			name:       "text written over with a carriage return",
			transcript: "\x1b[33mWarning:\x1b[0m waiting\r\x1b[Kdeployment.apps/web edited\r\n\r\n",
			want:       []string{"deployment.apps/web edited"},
		},
		{
			name:       "nothing",
			transcript: editor,
			want:       nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := editOutputLines(tc.transcript); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("editOutputLines = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEditSavedCopy(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		line, want string
	}{
		{`A copy of your changes has been stored to "/tmp/kubectl-edit-42.yaml"`, "/tmp/kubectl-edit-42.yaml"},
		{`The edits you made on deleted resources have been saved to "/tmp/kubectl-edit-7.yaml"`, "/tmp/kubectl-edit-7.yaml"},
		{"You can run `kubectl replace -f /tmp/kubectl-edit-9.yaml` to try this update again.", "/tmp/kubectl-edit-9.yaml"},
		{"error: Edit cancelled, no valid changes were saved.", ""},
	} {
		if got := editSavedCopy([]string{tc.line}); got != tc.want {
			t.Errorf("editSavedCopy(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}

func TestKubectlResourceName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		gvr  schema.GroupVersionResource
		want string
	}{
		{schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}, "configmaps/demo"},
		{schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}, "deployments.apps/demo"},
	} {
		if got := kubectlResourceName(tc.gvr, "demo"); got != tc.want {
			t.Errorf("kubectlResourceName(%v) = %q, want %q", tc.gvr, got, tc.want)
		}
	}
}

// coreConfigMap is an editable ConfigMap row of the readOnlyTestApp
// context.
type coreConfigMap struct{ stubInstance }

func (coreConfigMap) GVR() schema.GroupVersionResource {
	return schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}
}

// fakeEditKubectl puts a kubectl on PATH that acts like kubectl edit:
// it opens an "editor" on its terminal, which draws on the alternate
// screen, and then prints what $KC_FAKE_EDIT says. Both refuse to run
// without a terminal, so a capture that took the terminal away fails.
func fakeEditKubectl(t *testing.T, mode string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake kubectl is a shell script")
	}
	dir := t.TempDir()
	editor := `sh -c '[ -t 0 ] && [ -t 1 ] || exit 4; printf "\033[?1049h\033[Hdata:\r\n  k: v\r\n~\033[?1049l"' || { echo "editor: no terminal" >&2; exit 5; }`
	script := "#!/bin/sh\n" +
		"[ -t 0 ] && [ -t 1 ] && [ -t 2 ] || { echo 'kubectl: no terminal' >&2; exit 3; }\n" +
		editor + "\n" +
		"case \"$KC_FAKE_EDIT\" in\n" +
		"fail)\n" +
		"  echo 'error: configmaps \"demo\" is invalid' >&2\n" +
		"  " + editor + "\n" +
		"  echo 'A copy of your changes has been stored to \"/tmp/kubectl-edit-42.yaml\"' >&2\n" +
		"  echo 'error: Edit cancelled, no valid changes were saved.' >&2\n" +
		"  exit 1 ;;\n" +
		"cancel) echo 'Edit cancelled, no changes made.' >&2 ;;\n" +
		"*) echo 'configmap/demo edited' ;;\n" +
		"esac\n"
	// #nosec G306 -- the fake kubectl must be executable.
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("KC_FAKE_EDIT", mode)
}

// runEditSessionInline makes F4 run its session at once on pipes, as
// Bubble Tea would on the released terminal, and returns its stdout.
func runEditSessionInline(a *App) *bytes.Buffer {
	out := &bytes.Buffer{}
	a.execCommand = func(c tea.ExecCommand, cb tea.ExecCallback) tea.Cmd {
		c.SetStdin(strings.NewReader(""))
		c.SetStdout(out)
		c.SetStderr(out)
		err := c.Run()
		return func() tea.Msg { return cb(err) }
	}
	return out
}

// F4 runs kubectl edit on a terminal kc owns and shows what kubectl said:
// a failure keeps its error and the saved copy in a dialog (#383).
func TestKubectlEditFailureShowsErrorAndSavedCopy(t *testing.T) {
	fakeEditKubectl(t, "fail")
	app, _ := readOnlyTestApp(t, true)
	app.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	out := runEditSessionInline(app)
	obj := coreConfigMap{readOnlyTestObject}
	obj.name = "demo"

	cmd := app.runKubectlEdit(app.ownConn(0), 0, "/namespaces", obj)
	if cmd == nil {
		t.Fatal("F4 started nothing")
	}
	finished, ok := cmd().(kubectlEditFinishedMsg)
	if !ok {
		t.Fatalf("F4 command returned %T, want kubectlEditFinishedMsg", finished)
	}
	if !strings.Contains(out.String(), "[kc] kubectl edit configmaps.v1./demo") {
		t.Fatalf("the released terminal does not show the command:\n%q", out.String())
	}
	app.Update(finished)

	if !app.modalManager.IsModalVisible() {
		t.Fatalf("no dialog after a failed edit (output %q, err %v)", finished.output, finished.err)
	}
	screen := ansi.Strip(app.View().Content)
	for _, want := range []string{
		"kubectl edit configmaps/demo failed",
		`A copy of your changes has been stored to "/tmp/kubectl-edit-42.yaml"`,
		"error: Edit cancelled, no valid changes were saved.",
		"Copy path",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("the dialog does not show %q:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "is invalid") {
		t.Errorf("the dialog shows the reason printed before the editor opened again:\n%s", screen)
	}
	// The dialog stays until it is closed.
	app.Update(toastTickMsg{})
	if !app.modalManager.IsModalVisible() {
		t.Fatal("the dialog closed by itself")
	}
	app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if app.modalManager.IsModalVisible() {
		t.Fatal("Enter did not close the dialog")
	}
}

// Copy path copies the path of the saved copy and closes the dialog. The
// returned command would run the clipboard tool; the test does not run it.
func TestEditFailureCopyPath(t *testing.T) {
	app, _ := readOnlyTestApp(t, true)
	app.showEditFailure("configmaps/demo", []string{
		`A copy of your changes has been stored to "/tmp/kubectl-edit-42.yaml"`,
		"error: Edit cancelled, no valid changes were saved.",
	})
	m, ok := app.modalManager.modals[editResultModal].content.(*editResultModel)
	if !ok || m.path != "/tmp/kubectl-edit-42.yaml" {
		t.Fatalf("dialog model %T, path %q", m, m.path)
	}
	_, cmd := app.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if cmd == nil {
		t.Fatal("Copy path returned no command")
	}
	if app.modalManager.IsModalVisible() {
		t.Fatal("Copy path left the dialog open")
	}
}

func TestKubectlEditSuccessShowsResultLine(t *testing.T) {
	for _, tc := range []struct{ mode, want string }{
		{"edited", "configmap/demo edited"},
		{"cancel", "Edit cancelled, no changes made."},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			fakeEditKubectl(t, tc.mode)
			app, _ := readOnlyTestApp(t, true)
			runEditSessionInline(app)
			obj := coreConfigMap{readOnlyTestObject}
			obj.name = "demo"
			finished, ok := app.runKubectlEdit(app.ownConn(0), 0, "/namespaces", obj)().(kubectlEditFinishedMsg)
			if !ok {
				t.Fatal("F4 did not report its end")
			}
			if finished.err != nil {
				t.Fatalf("kubectl edit failed: %v (output %q)", finished.err, finished.output)
			}
			_, cmd := app.Update(finished)
			toast := findToast(cmd)
			if toast == nil || toast.text != tc.want || !toast.info {
				t.Fatalf("toast = %+v, want the info line %q", toast, tc.want)
			}
			if app.modalManager.IsModalVisible() {
				t.Fatal("a successful edit opened a dialog")
			}
		})
	}
}
