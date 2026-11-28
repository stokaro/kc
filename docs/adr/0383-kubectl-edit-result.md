# 0383. F4 runs kubectl edit on a pty kc owns and shows what kubectl said

- Status: Proposed
- Date: 2026-11-28
- Issue: #383

## Context

`F4` ran `kubectl edit` through `tea.ExecProcess` on the terminal kc
released. kubectl wrote to that terminal and kc got only the exit status:

- A saved edit and `:q!` without a change showed nothing.
- A refused edit showed `kubectl edit configmaps.v1./demo failed: exit
  status 1`. kubectl's own message was lost, together with `A copy of
  your changes has been stored to "/tmp/kubectl-edit-….yaml"`, the only
  place the changes still exist. It showed on the primary screen only
  after kc quit.
- Core kinds were named `configmaps.v1./demo`.

kubectl starts the editor with its own standard input, output and error
(`k8s.io/kubectl/pkg/cmd/util/editor`, `Editor.Launch`). Giving kubectl a
pipe for its output to read what it prints gives the editor that pipe
too: vim warns `Output is not to a terminal` and draws into the pipe, and
curses editors fail.

What kubectl prints at the end (`editoptions.go`, kubectl 1.37):

- stdout: `configmap/demo edited`;
- stderr: `Edit cancelled, no changes made.`, `Edit cancelled, saved
  file was empty.`;
- stderr, exit 1: `A copy of your changes has been stored to "…"` and
  `error: Edit cancelled, no valid changes were saved.` (or the error
  that stopped it); `error: … could not be patched: …` and ``You can run
  `kubectl replace -f …` to try this update again.``;
- before it opens the editor again after an invalid edit:
  `error: configmaps "demo" is invalid`. The reason is in the header of
  the file the editor then shows.

## Decision

1. **kubectl edit runs on a pseudo-terminal kc owns**, as `script(1)`
   does (`runOnTerminal`, `internal/ui/pty_run_unix.go`). kc puts the real
   terminal in raw mode for the run, copies keys to the pty and the pty's
   output to the terminal, and keeps the last 16 KiB of that output. The
   pty has the terminal's size and follows `SIGWINCH`. kubectl and the
   editor see a terminal, as before. kubectl leads the pty's session, so
   `C-c` reaches kubectl through the pty's line discipline and never kc.
   When kubectl exits, kc stops reading keys before Bubble Tea reads
   them again.
2. **What counts is what kubectl printed after the last editor closed**:
   the output after the last `ESC[?1049l`, `ESC[?1047l` or `ESC[?47l`,
   or all of it when no editor drew a screen (kubectl failed before it
   opened one). kc removes escape sequences, text overwritten after a
   carriage return, and blank lines. The reason printed before the editor
   opens again is left out: the editor showed it.
3. **A success goes to the toast line.** With exit status 0 kc rereads
   the panel, as before, and shows kubectl's last line in cyan:
   `configmap/demo edited`, `Edit cancelled, no changes made.`.
4. **A failure opens a dialog that stays until it is closed.** It sits in
   the middle of the screen, where a saved-copy path fits on one line,
   and is titled `kubectl edit configmaps/demo failed`. It shows up to
   the last 8 lines kubectl printed, with `error:` and `Error …` lines in
   red. When a line names the saved copy (`stored to "…"`, `saved to
   "…"`, `replace -f …`), `Copy path` puts the path on the clipboard the
   way `M-c` copies a command. `OK`, `Enter`, `Esc`, `C-c` and `F10` close
   it. When kubectl printed nothing (it is not in `PATH`), the dialog
   shows the error.
5. **Messages name an object as kubectl does**: `configmaps/demo`,
   `deployments.apps/web`. kubectl still gets
   `resource.version.group/name`, which names one version exactly.
6. **The session prints the command** (`[kc] kubectl edit …`) on the
   released terminal before kubectl starts, as `M-x` does, instead of
   writing to stdout from the update loop.

Releases are built for Linux and macOS. A build for another system runs
kubectl on kc's terminal as before and has no output to show.

## Alternatives considered

- **Pipe kubectl's stdout and stderr through a tee.** The editor inherits
  the pipes and loses its terminal.
- **Pipe only stderr.** Most editors draw on stdout and would work, but
  `configmap/demo edited` goes to stdout: kc would have to make the
  success line up from the exit status, and the stderr of the editor
  would still be a pipe.
- **Set `KUBE_EDITOR` to a wrapper that gives the editor `/dev/tty`.**
  kc would have to repeat kubectl's editor lookup and quoting, kubectl
  runs a quoted editor through `$SHELL -c` (fish too), and the user's
  editor setting would change under them.
- **Do the edit in kc (get, editor, patch).** kubectl's edit loop handles
  validation, reopening the editor, retries, managed fields and
  last-applied annotations; kc would have to follow it.
- **Show a failure on the toast line.** The saved copy is the only copy
  of the user's changes; a toast that goes away after 5 seconds loses its
  path.

## Consequences

- `C-c` while kubectl reads the object ends kubectl, not kc; ADR 0136 had
  left this window open for `kubectl edit`.
- `C-z` in the editor no longer stops kc together with the editor: the
  editor's process group has no parent in the pty's session, and the
  kernel drops the stop signal for such a group. Before, vim's `C-z`
  stopped vim, kubectl and kc and returned to the outer shell.
- A process the editor leaves behind that keeps the pty open does not
  hold kc: kc reads output for one more second after kubectl exits, then
  closes the pty.
- kubectl's output still reaches the primary screen, so it shows after kc
  quits, as before.
- Tests replace `App.execCommand` to run the session on pipes; the
  headless test runs the real kubectl of the envtest assets with a
  scripted editor that refuses to run without a terminal.
