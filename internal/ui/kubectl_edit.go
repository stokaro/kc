package ui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/stokaro/kc/internal/ui/dialog"
)

// F4 runs kubectl edit on a pseudo-terminal kc owns (runOnTerminal): kubectl
// and its editor get a terminal, and kc keeps what kubectl prints. When
// kubectl exits, kc shows its last words: "configmap/demo edited" or "Edit
// cancelled, no changes made." on the toast line, or its error and the
// path of the copy it saved in a dialog that stays until it is closed
// (#383).

// editTranscriptLimit is how much of the output of kubectl edit kc keeps,
// from the end. kubectl's last lines come after the editor's screen.
const editTranscriptLimit = 16 << 10

// kubectlEditSession is the tea.ExecCommand of F4.
type kubectlEditSession struct {
	cmd    *exec.Cmd
	banner string
	stdin  io.Reader
	stdout io.Writer
	out    tailBuffer
}

func newKubectlEditSession(cmd *exec.Cmd, command string) *kubectlEditSession {
	return &kubectlEditSession{cmd: cmd, banner: "[kc] " + command, out: tailBuffer{limit: editTranscriptLimit}}
}

func (s *kubectlEditSession) SetStdin(r io.Reader)  { s.stdin = r }
func (s *kubectlEditSession) SetStdout(w io.Writer) { s.stdout = w }

// SetStderr ignores w: kubectl writes its errors to the pty, where kc
// keeps them.
func (s *kubectlEditSession) SetStderr(io.Writer) {}

// Run prints the command, then runs kubectl on the terminal kc released.
func (s *kubectlEditSession) Run() error {
	stdin, stdout := s.stdin, s.stdout
	if stdin == nil {
		stdin = os.Stdin
	}
	if stdout == nil {
		stdout = os.Stdout
	}
	_, _ = fmt.Fprintf(stdout, "\n%s\n", s.banner)
	return runOnTerminal(s.cmd, stdin, stdout, &s.out)
}

// output is what kubectl printed after its last editor closed.
func (s *kubectlEditSession) output() []string { return editOutputLines(s.out.String()) }

// altScreenExits are the sequences an editor sends to leave the alternate
// screen it drew in.
var altScreenExits = []string{"\x1b[?1049l", "\x1b[?1047l", "\x1b[?47l"}

// editOutputLines returns the lines kubectl edit printed after the last
// editor left the alternate screen, without escape sequences or blank
// lines. kubectl opens the editor again after an invalid edit and prints
// the reason before it does; that reason is in the file the editor shows,
// so only what follows the last editor counts. Output with no editor
// screen (kubectl failed before it opened one) counts whole.
func editOutputLines(transcript string) []string {
	cut := -1
	for _, seq := range altScreenExits {
		if i := strings.LastIndex(transcript, seq); i >= 0 {
			cut = max(cut, i+len(seq))
		}
	}
	if cut >= 0 {
		transcript = transcript[cut:]
	}
	text := strings.ReplaceAll(ansi.Strip(transcript), "\r\n", "\n")
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		// A carriage return starts the line again: the last text written
		// over it is what the terminal shows.
		parts := strings.Split(line, "\r")
		line = ""
		for _, p := range parts {
			if strings.TrimSpace(p) != "" {
				line = p
			}
		}
		line = strings.TrimSpace(strings.Map(dropControl, line))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// dropControl removes control characters other than tab.
func dropControl(r rune) rune {
	if r < 0x20 && r != '\t' || r == 0x7f {
		return -1
	}
	return r
}

// editSavedCopyPatterns find the file kubectl edit saved the changes to.
var editSavedCopyPatterns = []*regexp.Regexp{
	// A copy of your changes has been stored to "/tmp/kubectl-edit-1.yaml"
	regexp.MustCompile(`stored to "([^"]+)"`),
	// The edits you made on deleted resources have been saved to "..."
	regexp.MustCompile(`saved to "([^"]+)"`),
	// You can run `kubectl replace -f /tmp/kubectl-edit-1.yaml` to try this update again.
	regexp.MustCompile("replace -f ([^`]+)`"),
}

// editSavedCopy returns the path of the saved copy that lines name, or "".
func editSavedCopy(lines []string) string {
	for _, line := range lines {
		for _, re := range editSavedCopyPatterns {
			if m := re.FindStringSubmatch(line); m != nil {
				return strings.TrimSpace(m[1])
			}
		}
	}
	return ""
}

// kubectlResourceName names an object for messages the way kubectl does:
// "configmaps/demo" for a core kind, "deployments.apps/web" otherwise.
// kubectlResourceRef, which kc passes to kubectl, adds the version.
func kubectlResourceName(gvr schema.GroupVersionResource, name string) string {
	if gvr.Group == "" {
		return gvr.Resource + "/" + name
	}
	return gvr.Resource + "." + gvr.Group + "/" + name
}

// handleKubectlEditFinished shows what kubectl edit said. A success
// rereads the panel; its last line ("... edited", "Edit cancelled, no
// changes made.") goes to the toast line. A failure opens a dialog with
// kubectl's error and the path of the saved copy.
func (a *App) handleKubectlEditFinished(msg kubectlEditFinishedMsg) tea.Cmd {
	if msg.err == nil {
		a.refreshPanelAfterEdit(msg.panelIndex)
		if n := len(msg.output); n > 0 {
			return a.ShowInfo(msg.output[n-1], 5*time.Second)
		}
		return nil
	}
	lines := msg.output
	if len(lines) == 0 {
		lines = []string{editErrorText(msg.err)}
	}
	a.showEditFailure(msg.resource, lines)
	return nil
}

// editErrorText explains an error of kubectl edit that printed nothing.
func editErrorText(err error) string {
	if errors.Is(err, exec.ErrNotFound) {
		return "kubectl not found in PATH; F4 runs kubectl edit"
	}
	return err.Error()
}

// editResultModal names the dialog of a failed kubectl edit.
const editResultModal = "edit_result"

const (
	editResultOK   = "ok"
	editResultCopy = "copy"
	// editResultMaxLines is how many lines of kubectl's output the dialog
	// shows, from the end.
	editResultMaxLines = 8
	editResultMinWidth = 40
	editResultMaxWidth = 100
)

// showEditFailure opens the dialog of a failed kubectl edit in the middle
// of the screen, where the path of the saved copy fits on one line. It
// stays until Enter, Esc or a button closes it.
func (a *App) showEditFailure(resource string, lines []string) {
	m := newEditResultModel("kubectl edit "+resource+" failed", lines)
	m.onButton = func(id string) tea.Cmd {
		a.hideModalName(editResultModal)
		if id == editResultCopy && m.path != "" {
			return a.copyText(m.path, "the path of the saved copy")
		}
		return nil
	}
	modal := NewModal("Edit", m)
	a.modalManager.Register(editResultModal, modal)
	a.configureModalWindow(modal, m, -1, "", 0, 0)
	a.showModal(editResultModal)
}

// editResultModel is the dialog of a failed kubectl edit: kubectl's last
// lines, its errors in red, and Copy path when kubectl saved a copy.
type editResultModel struct {
	title    string
	lines    []string
	path     string
	onButton func(id string) tea.Cmd

	form          dialog.Form
	width, height int
	rules         []int
	closed        bool
}

func newEditResultModel(title string, lines []string) *editResultModel {
	if len(lines) > editResultMaxLines {
		lines = lines[len(lines)-editResultMaxLines:]
	}
	m := &editResultModel{title: title, lines: lines, path: editSavedCopy(lines), form: dialog.Form{Skin: dialog.Normal()}}
	m.syncItems(editResultMaxWidth)
	m.form.FocusButton(editResultOK)
	return m
}

func (m *editResultModel) Init() tea.Cmd          { return nil }
func (m *editResultModel) SetDimensions(w, h int) { m.width, m.height = w, h }

// RuleRows implements ModalRules.
func (m *editResultModel) RuleRows() []int { return m.rules }

// HandleModalEscape closes the dialog on a single Esc.
func (m *editResultModel) HandleModalEscape(tea.KeyMsg) (bool, tea.Cmd) {
	return true, m.press(editResultOK)
}

func (m *editResultModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "ctrl+c", "ctrl+g", "f10":
			return m, m.press(editResultOK)
		}
	}
	ev, cmd := m.form.Update(msg)
	if ev.Pressed != "" {
		return m, m.press(ev.Pressed)
	}
	return m, cmd
}

// press runs the button once: a key that arrives before the dialog is
// gone must not copy twice.
func (m *editResultModel) press(id string) tea.Cmd {
	if m.closed || m.onButton == nil {
		return nil
	}
	m.closed = true
	return m.onButton(id)
}

// isEditError reports a line kubectl prints for an error.
func isEditError(line string) bool {
	return strings.HasPrefix(line, "error:") || strings.HasPrefix(line, "Error ")
}

// syncItems lays the dialog out for a content width of width columns.
func (m *editResultModel) syncItems(width int) {
	inner := max(1, width-2)
	items := []dialog.Item{dialog.Text{Text: m.title, Center: true, Bold: true}, dialog.Text{}}
	for _, line := range m.lines {
		red := isEditError(line)
		for part := range strings.SplitSeq(ansi.Wrap(line, inner, ""), "\n") {
			items = append(items, dialog.Text{Text: part, Error: red})
		}
	}
	buttons := dialog.Buttons{}
	if m.path != "" {
		buttons = append(buttons, dialog.Button{ID: editResultCopy, Label: "&Copy path"})
	}
	buttons = append(buttons, dialog.Button{ID: editResultOK, Label: "&OK", Default: true})
	items = append(items, dialog.Rule{}, buttons)
	m.form.Items = items
}

// PreferredSize implements ModalSizer: wide enough for the title and the
// lines, up to editResultMaxWidth.
func (m *editResultModel) PreferredSize(maxContentWidth, _ int) (width, height int) {
	width = lipgloss.Width(m.title) + 2
	for _, line := range m.lines {
		width = max(width, min(lipgloss.Width(line)+2, editResultMaxWidth))
	}
	width = max(width, editResultMinWidth)
	if maxContentWidth > 0 {
		width = min(width, maxContentWidth)
	}
	m.syncItems(width)
	return width, m.form.Height()
}

func (m *editResultModel) View() tea.View {
	width := m.width
	if width <= 0 {
		width, _ = m.PreferredSize(0, 0)
	}
	m.syncItems(width)
	content, cursor, rules := m.form.View(width)
	m.rules = rules
	return viewWithCursor(content, cursor)
}
