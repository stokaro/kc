# 0383. The shell line says which command runs and how it ended

- Status: Proposed
- Date: 2026-11-28
- Issue: #383
- Related: [0383](0383-kubectl-edit-result.md) (F4), [0375](0375-quit-shell-exit-attach.md) (shell restart)

## Context

A command typed on the shell line ran out of sight: `kubectl create
configmap …` and `kubectl get nosuchthing` looked the same, the line
blanked and the prompt came back. While `kubectl get pods -w` ran, the
line was blank, and text typed there went to kubectl's stdin with no sign
that a command ran. The output was visible only in `C-o`.

bubbleterm v0.3.5 opened the shell's pty and kept it to itself, so kc
could not ask the pty anything.

What kc can learn, checked with a probe on macOS (zsh 5.9, bash 3.2,
dash, `/bin/sh`) and Linux (bash 5.2, zsh 5.9, busybox ash, dash, fish
3.7 and 4.0):

- `tcgetpgrp` (`TIOCGPGRP`) on the pty master returns the shell's process
  group while the shell waits at its prompt, and the job's process group
  while a command runs, in every one of these shells. A builtin, such as
  `read`, keeps the shell's group.
- The shell prints its prompt only after it took the terminal back. Output
  read while another process group holds the terminal is the command's.
  For a program that prints its last line and exits at once, as kubectl
  does on an error, kc read that line before the shell took the terminal
  back in 100 runs out of 100.
- Only the shell knows a command's exit status. fish 4.0 sends OSC 133
  marks by itself, also with `--no-config`: `A` before the prompt,
  `C;cmdline_url=<command>` before a command and `D;<status>` after it.
  fish 3.7 sends none. bash, zsh and sh send them only when a startup file
  loads an integration script.

## Decision

1. **kc owns the shell's pty.** kc opens the pty, starts the shell on its
   terminal side as the leader of a new session, and gives bubbleterm the
   master through `NewWithPipes`. kc waits for the shell itself and sets
   the pty's size when the emulator's size changes. Each shell still gets
   a new pty and a new emulator (0375). The emulator reads the master
   through the shell's watch (`shellWatch`, `internal/ui/shell_job.go`),
   which sees every byte before the emulator draws it.
2. **A command runs while another process group holds the terminal.** A
   goroutine of the watch asks the pty every 100 ms while a command runs
   or was just entered, and every 500 ms otherwise; the reader asks once
   per read. The command shows as running after 500 ms, so a quick one
   does not flash. It has ended once the shell has held the terminal for
   200 ms: a shell loop gives the terminal to each of its commands in turn
   and takes it back between them for a moment. The watch reports changes
   to the update loop as `shellJobMsg`, through a wait command that the
   update loop starts again after each message; a message of an earlier
   shell is dropped.
3. **OSC 133 marks take over when the shell sends them.** A `C` mark
   starts a command (also a builtin) and a `D` mark ends it with its
   status. Once a shell has sent a `D` mark, only a `D` mark ends a
   command, unless the shell holds the terminal for 2 seconds without
   one. A `D` mark after Enter with no command running ends the line as a
   builtin, for an integration that sends `D` but not `C`.
4. **The command line shows the running command.** The line between the
   panels and the shell line, which shows the panel's kubectl command,
   shows `running: kubectl get pods -w · C-o view · C-c stop` instead.
   The shell line keeps showing the command's cursor line, so a question
   the command asks stays visible. The name is the command line of the
   `C` mark, else the line typed on the shell line when kc knew it (Enter
   at most 5 seconds before), else the command line the system reports
   for the process group (`/proc` on Linux, `kern.procargs2` on macOS).
5. **The end is a notice on that line**, under the panels only: in `C-o`
   the output is in view. `exit 1 · error: the server doesn't have a
   resource type "nosuchthing" · C-o shows all` in red for a status
   other than 0, `exit 0 · …` or, without marks, `done · …` in cyan. The
   last line is the last line of output that is not blank, after the last
   exit from the alternate screen, cut so the notice fits the width.
   Output counts after a `C` mark, else while the command's process group
   held the terminal.

## Alternatives considered

- **Add a hook to the user's shell for the exit status** (zsh through
  `ZDOTDIR`, bash through `--rcfile`, sh through `ENV`, fish 3 through
  `-C`). It is the only way to get a status from bash, zsh and sh without
  the user's help, and kitty, Ghostty, WezTerm and VS Code do it. It
  changes how the user's shell starts, so it waits on a decision; this
  ADR reads the marks such a hook would send.
- **Find the running command in the process table** (children of the
  shell). It needs a scan per poll and still has no status; the
  foreground process group is one `ioctl`.
- **Take the last line from the screen** (the row above the prompt). A
  prompt of two lines, as starship draws by default, would show its first
  line as the command's output.
- **Reach the pty inside bubbleterm** with reflection or a fork of the
  library. `NewWithPipes` is its public way to run a process kc starts.

## Consequences

- A builtin, such as `cd`, and a command that ends before kc looks show
  nothing without marks. A builtin that waits, such as `read`, does not
  show as running.
- Without marks a notice says `done`, not whether the command failed;
  its last line usually says it (`error: …`).
- The poller costs one `ioctl` every 500 ms while the shell waits, and
  every 100 ms while a command runs.
- `C-c` at the panels already went to the shell (0136), so it stops the
  running command as the hint says.
- Tests run real shells on a pty: `/bin/sh` for the running line and the
  last line, a script that answers like fish for the marks; the headless
  test runs the real kc binary with kubectl of the envtest assets.
