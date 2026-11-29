# Shell and terminal

kc runs your shell below the panels, as mc does. The shell line under
the panels takes what you type; `C-o` shows the same shell full screen.
From a container or pod row, `M-x` opens a shell inside the container
and `M-t` attaches to its main process.

## The shell line and C-o

- Letters, digits and `Space` go to the shell line; `Enter` runs the
  line when it has text.
- Once you typed, the shell line gets every key, so the shell's line
  editing works: `Tab`, `Left`, `Right`, `Home`, `End`, `C-u`, `C-w`,
  `C-r`, `Esc` and the Meta keys. kc keeps only the function keys, `C-o`,
  `C-1`, `C-2`, and `Up`, `Down`, `PgUp` and `PgDn`, which move the
  panel cursor. `Enter` runs the line and `C-c` cancels it; then the
  keys belong to the panels again. Erasing the line gives them back too,
  unless a key such as `Tab` or `M-b` changed it in a way kc cannot
  follow. Spaces alone do not count as text, nor do keys that type
  nothing on an empty line, such as `C-l` or `C-e`.
- Use `Esc` plus a digit or a letter for a function or Meta key while
  the shell line is empty; with text on it, `Esc` goes to the shell.
  The bar at the bottom shows `Esc-` while kc waits for the key. On an
  empty line, a character macOS types for Option and a letter (`ƒ` for
  Option-f) shows once that Option does not send Meta; the character
  still goes to the shell. See [Terminal setup](terminal-setup.md).
- `C-o` switches to the full-screen terminal and back. There every key
  goes to the shell at once, `Esc`, `Tab`, `F9` and `F10` included; only
  `C-o` or a click on the bottom line returns to the panels. Text typed
  under the panels is still on the line there; erase it or press `C-c`,
  and the panels get their keys back when you return. What you type in
  `C-o` after `Enter` may go to another program, so it does not count.
- When the shell exits (`exit`, or `C-d` on an empty line), kc starts a
  new one and says so; from `C-o` it returns to the panels first. A shell
  that exits within 2 seconds, or does not start (a `SHELL` that does not
  exist), is started again at once the first time, then after 1, 2 and 4
  seconds. After 5 such exits in a row kc stops and the shell line says
  why; `C-o` then starts the shell again for one try.
- The shell runs with `KUBECONFIG` set to a file kc generates, so
  `kubectl` talks to the context, namespace and identity of the active
  panel. A Describe, Manifest, Logs or Info panel gives the context of
  the panel it follows, or of its pin. The shell follows a change of the
  active panel, its context or its namespace from its next command on;
  a program already running keeps what it started with.
  `terminal.follow: false` leaves the shell's environment alone.

## Running commands and their result

- While a command runs in the shell, the line above the shell line
  says so in place of the panel's kubectl command:
  `running: kubectl get pods -w · C-o view · C-c stop`. It shows once
  the command has run for half a second, also for a command started in
  `C-o`. Keys typed on the shell line go to the command; `C-o` shows its
  output, `C-c` stops it. The name is the one the shell's marks give
  (see below), else the line you typed, else the command line of the
  process.
- When it ends, a notice on that line shows its exit status and its
  last line of output, red unless the status is 0:
  `exit 1 · error: the server doesn't have a resource type "nosuchthing" · C-o shows all`,
  `exit 0 · configmap/demo created · C-o shows all`. When the shell
  does not report the status (see below), the notice starts with
  `done`. In `C-o` the output is in view and no notice shows.
- Only the shell knows the exit status. kc reads it from OSC 133 marks
  (`C` before a command, `D;1` after it with the status). fish 4 sends
  them by itself; for bash, zsh, sh, dash, ash and fish 3, kc adds a
  small hook when it starts the shell (see below).
- kc sees that a command runs by asking the terminal which process
  group holds it, which works with every shell. A builtin such as
  `false` or `read` holds no process of its own, and a command that ends
  within a few milliseconds may end before kc looks. With the status
  marks both still end with a notice. Without them neither shows, and
  the notice of any other command says `done` and shows what the
  command printed while it held the terminal. A builtin that waits,
  such as `read`, does not show as running unless the shell sends a `C`
  mark before it, as fish 4 does.

## How kc gets the exit status

kc starts your shell so that it reads one more small script, as kitty,
Ghostty and VS Code do. The script first reads your usual startup files,
then adds one thing: before each prompt the shell prints an invisible
OSC 133 mark with the status of the last command.

- bash starts as `bash --rcfile ~/.kc/shell/…/kc.bash`. bash still
  reads `/etc/bash.bashrc` first where the system has one (Debian,
  Ubuntu, Arch). The script then reads `~/.bashrc` and puts its function
  first in `PROMPT_COMMAND`. Your own `PROMPT_COMMAND` still sees `$?`
  and `$_` of your command.
- zsh starts with `ZDOTDIR` pointing to kc's directory. kc's `.zshenv`
  sets `ZDOTDIR` back at once and reads yours; zsh then reads your other
  files as usual. At the first prompt kc's function goes first in
  `precmd_functions`.
- sh, dash and ash start with `ENV` pointing to kc's script. It sets
  `ENV` back, reads the file `ENV` named, and puts the mark in front of
  `PS1`.
- fish starts with `-C` and a `fish_postexec` handler; in fish 4 it does
  nothing.
- Other shells start unchanged.

Programs you run from the shell see your own `ZDOTDIR` and `ENV`. The
scripts are written to `~/.kc/shell`, readable only by you.

The status stays unknown when your startup files undo the hook: a
`.zshrc` that assigns `precmd_functions` as a whole instead of adding to
it, a `PS1` set again later in sh, or a startup file that runs `exec`
with another shell. A `PROMPT_COMMAND` hook after kc's that reads
`PIPESTATUS` sees one status, the command's `$?`. If your startup files
load your terminal's integration, the shell sends its marks as well;
that does no harm.

To start the shell exactly as before, set this in `~/.kc/config.yaml`:

```yaml
terminal:
  shellIntegration: false
```

## cd on the shell line

As in mc, `cd` typed on the shell line moves the active panel instead
of running in the shell:

- `cd pods`, `cd po`, `cd deploy/myapp`: a type (any name kubectl
  accepts) and optionally an object.
- `cd /namespaces/kube-system/pods`: an absolute path, as the panel
  title shows it. `cd ..` goes up; `cd ./name` stays relative.
- `cd -n kube-system svc`, `cd -A pods`: change the scope first.
- `cd -` returns to the place before the last jump; `cd` or `cd ~` goes
  to the root in the namespace kc started in.

kc waits up to 10 seconds for each part of the path to appear. A `cd`
that fails, such as `cd /namespaces/nope`, says why and leaves the
panel where it was, scope and cursor included, as a shell's `cd` does.
The marks stay too, unless the panel already showed a folder on the
way. Only
plain `cd` lines are taken over: after `Tab`, a cursor key, or with
shell syntax such as `&&` or `$`, the line goes to the shell.
`builtin cd` always reaches the shell.

## Shell and attach in a container

- `M-x` (or `Esc x`, or File > Shell in container) runs
  `kubectl exec -it` with `bash`, or `sh` when the image has no bash.
  `Enter` on a container's `shell` row does the same.
- `M-t` (or `Esc t`, or File > Attach to main process) runs
  `kubectl attach`, with `-i` and `-t` when the container has stdin and
  a TTY. It asks first in a red dialog that names the context,
  namespace, pod and container: keys go to the container's main
  process, not to a new shell, and `C-c`, `C-d` or `exit` there can end
  that process and the container with it. kubectl attach has no key to
  detach. `No` has the focus; `M-y` attaches, `M-n` or `Esc` cancels,
  and `y` alone does nothing.
- On a pod row kc picks the container named by the
  `kubectl.kubernetes.io/default-container` annotation, else the first
  one. Open the pod's `/containers` folder to pick another.
- kc prints the kubectl command, hands the terminal to kubectl and
  comes back when the session ends. `C-c` ends kubectl, not kc.

## Node shell

With `nodeShell.enabled: true` (optionally only for the contexts in
`nodeShell.contexts`), a node shows a `Start a node shell...` row.
`Enter` opens a red confirmation that names the context, node, pod and
image. kc then creates a privileged pod on that node and opens a root
shell in the host namespaces, full screen. `exit` or `C-]` ends it, and
kc deletes the pod. Quitting kc while a node shell is open or starting
asks first.

## Limits

- Shell and attach need `kubectl` in `PATH`. When the image has no
  shell, kc says so; the `/root` row can still browse the files.
- The node shell needs a namespace whose pod security allows privileged
  pods, and create and delete on pods and `pods/exec`.
- Read-only mode refuses `M-x`, `M-t` and the node shell, but not the
  integrated terminal.
- The `sh` kc keeps open to browse a container's files is separate from
  `M-x`. It closes after 60 seconds without use and opens again on the
  next listing.

## See also

- [Container files](container-fs.md)
- [Read-only mode](read-only.md)
- [Context and namespace](context-namespace.md)
- [Custom commands](custom-commands.md)
- [Panels](panels.md)
