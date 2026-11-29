# 0383. kc adds a status hook to the start of the shell

- Status: Proposed
- Date: 2026-11-28
- Issue: #383
- Related: [0383](0383-shell-line-command-status.md) (shell line), [0375](0375-quit-shell-exit-attach.md) (shell restart)

## Context

The shell line says `exit 1 · …` in red when the shell reports a
command's exit status with an OSC 133 `D;<status>` mark (0383, shell
line). fish 4 sends the marks by itself. bash, zsh, sh and fish 3 send
none, so their commands end with `done · …`, and a builtin such as `cd`
shows nothing.

Only the shell knows the status, so something has to run in the shell
before each prompt. kitty, Ghostty, WezTerm and VS Code add such a hook
when they start the shell. The user decided that kc does the same by
default, with a configuration switch to turn it off.

A probe ran a hook in each shell on a pty, with startup files whose own
prompt hooks reset `$?`, and read the marks: bash 3.2 and 5.2, zsh 5.9,
dash, macOS `/bin/sh` (bash in POSIX mode), busybox ash, fish 3.6 and
3.7. It found:

- bash: a function first in `PROMPT_COMMAND` sees the command's `$?`.
  A mark in `PS1` sees the status of `PROMPT_COMMAND` instead, and
  starship and similar tools rewrite `PS1` before every prompt.
- zsh: every function in `precmd_functions` sees the command's `$?`,
  whatever the functions before it return. zsh prints its `PROMPT_SP`
  mark (`%`, spaces, carriage returns) before it runs them.
- dash, ash, sh: `$?` in `PS1` is expanded before any other part of the
  prompt.
- fish 3: a `fish_postexec` handler sees the command's `$status`.
- zsh with `ZDOTDIR` pointing at a directory of its own until `.zshrc`
  ran, as VS Code does it: macOS `/etc/zshrc` runs in between and sets
  `HISTFILE=${ZDOTDIR:-$HOME}/.zsh_history`, so the history went into
  that directory.

## Decision

1. **`terminal.shellIntegration`, default `true`.** With `false`, and for
   a shell kc does not know (by the name it is started with, from
   `$SHELL`), kc starts the shell exactly as before.
2. **The hook only sends `D;<status>`**, before each prompt, also before
   the first one, so that kc knows marks follow. It sends no `A`, `B` or
   `C`: a `C` mark needs a hook before each command, which bash 3.2 can
   only get from a `DEBUG` trap that users and tools set themselves. The
   watch already handles a shell that sends `D` only: a `D` after Enter
   with no process of the command seen ends the line with its status
   (a builtin, or a command that ended before kc looked).
3. **Each shell gets the hook through the way it finds its startup
   files**, and the script reads the user's own file first:

   | Shell | Start | Hook |
   | --- | --- | --- |
   | bash | `bash --rcfile kc.bash` | reads `~/.bashrc`, then puts `__kc_osc133_prompt "$_"` and a newline in front of `PROMPT_COMMAND` |
   | zsh | `ZDOTDIR=<dir>/zsh` | `.zshenv` puts `ZDOTDIR` back and reads the user's `.zshenv`; at the first prompt, after `.zshrc`, `__kc_osc133_precmd` goes first in `precmd_functions` |
   | sh, dash, ash | `ENV=kc.sh` | puts `ENV` back, reads the file it names, and puts the mark with `$?` in front of `PS1` |
   | fish | `fish -C kc.fish` | a `fish_postexec` handler, only in fish 3 |

   - The user's value of a variable kc borrows travels in
     `KC_ORIG_ZDOTDIR` or `KC_ORIG_ENV`; the script restores it, or unsets
     the variable when the user had none, and removes the carrier. Shells
     and programs started from the shell see the user's environment.
   - bash: the function returns the status it read and gets `$_` as its
     argument, so the rest of `PROMPT_COMMAND` still sees `$?` and `$_`
     of the user's command. It is defined before `~/.bashrc` runs, so
     aliases there do not change it. A newline after it keeps any
     `PROMPT_COMMAND` valid; in an array (bash 5.1+) the hook goes in
     front of element 0 and the other elements stay.
   - bash: `--rcfile` replaces only `~/.bashrc`. Where bash is built with
     `SYS_BASHRC` (`/etc/bash.bashrc` on Debian, Ubuntu and Arch), bash
     reads that file by itself before the `--rcfile` file, as it does
     before `~/.bashrc` (checked with bash 5.2 on Debian 12 and Ubuntu
     24.04). kc.bash does not read it again, which would run it twice:
     bash-completion and command-not-found would load twice. macOS and
     Fedora have no such file. A test checks that `~/.bashrc` finds the
     same `PS1` with and without the hook.
   - zsh: `ZDOTDIR` is restored in `.zshenv`, so `/etc/zshrc`, `.zshrc`
     and the history see the user's `ZDOTDIR`. Builtins in the script are
     quoted, as kitty's are, so aliases do not change them.
   - sh: the script expands the user's `ENV` as the shell would and skips
     a file it cannot read. bash in POSIX mode gets `\[ \]` around the
     mark, so its line editor does not count it.
4. **The scripts are embedded in kc and written to
   `~/.kc/shell/<version>/`**, where `<version>` is a hash of all
   scripts. The directories are 0700 and the files 0600. Before each
   start kc checks that the directories are the user's and not symbolic
   links, and replaces a file whose content or mode differs, atomically.
   This runs in the command that starts the shell, not on the update
   loop. Nothing removes the files: the shell reads them only while it
   starts.

   `~/.kc` is kc's own directory (configuration, debug log). Under the
   home directory no other user can put a file the shell would run, as
   one could in a shared temporary directory. A file per kc version
   needs no teardown, so a crash leaves nothing behind, and two kc
   versions running at once never read each other's scripts.
5. **Another integration may send marks too.** A startup file may load
   a terminal's integration (iTerm2, kitty, Ghostty) that sends its own
   `D` marks; kc cannot tell reliably and does not try. The shell then
   sends two `D` marks per prompt with the same status: the first ends
   the command, the second finds no command and changes nothing. In zsh
   and plain bash, kc's mark comes first.
6. **With `D` marks the last line is read up to the mark.** For a
   command ended by a `D` mark without a `C` mark, kc keeps all the
   shell printed from Enter to the mark, not only what it read while the
   command held the terminal: kc may read the last line after the shell
   took the terminal back (on Linux, `sh -c 'echo error: boom; exit 3'`
   ended as `exit 3` without its line). A builtin's last line comes from
   the same text. kc records Enter before the shell reads it, so the
   text up to the first newline after Enter is the echo of the typed
   line, or the part of it kc had not read yet; it is left out. #421
   left out only a whole echoed line, and an echo read in parts showed
   as the last line (`p 2` after `sleep 2`). A last line that ends with a
   carriage return is left out too: that is zsh's `PROMPT_SP` mark,
   printed before the precmd hooks, which `lastOutputLine` read as the
   line `%`.

## Alternatives considered

- **No hook; document how to add one.** The user decided against it:
  most users would never see an exit status.
- **A mark in `PS1` for bash.** Wrong status after a `PROMPT_COMMAND`,
  and prompt tools rewrite `PS1`.
- **Keep `ZDOTDIR` at kc's directory until `.zshrc`, with a kc file for
  each of `.zshenv`, `.zshrc` (VS Code).** It survives a `.zshrc` that
  replaces `precmd_functions`, but `/etc/zshrc` and anything else that
  runs in between see kc's directory: the history moved there on macOS.
- **A temporary directory per kc process, removed at exit.** It needs a
  teardown and reaping after a crash, and a shared temporary directory
  needs care against files planted by other users.
- **Also send `C` marks**, for the command name and the output of
  builtins. Not possible in bash 3.2 without a `DEBUG` trap; the
  watch gets the name from the typed line or the process.
- **Skip the hook when another integration is loaded.** There is no
  reliable sign of one, and duplicate marks do no harm.

## Consequences

- With the default, bash, zsh, sh, dash, ash and fish 3 show
  `exit N · …`, and a builtin shows its status too. How the shell starts
  is visible in `ps`: `bash --rcfile …/kc.bash`, `fish -C …`.
- Limits, each of which leaves the notice at `done · …` or shows less:
  - zsh: a `.zshrc` that assigns `precmd_functions` as a whole, instead
    of adding to it, removes kc's hook. A system `zshenv` that sets
    `ZDOTDIR` only when it is unset, without exporting it, is bypassed:
    zsh then reads the user's files from `$HOME`.
  - bash: a later `PROMPT_COMMAND` hook that reads `PIPESTATUS` sees one
    status, the command's `$?`. Commands still see `PIPESTATUS`
    unchanged; bash restores it after `PROMPT_COMMAND`.
  - A startup file that runs `exec` with another shell skips the rest of
    kc's script; that shell starts without the hook.
  - sh: setting `PS1` later in the session drops the mark.
  - An integration that sends a `D` mark without a status before kc's
    (bash-preexec runs its hooks first) ends the command without one.
  - In zsh, output that does not end with a newline is lost with the
    `PROMPT_SP` mark that follows it.
- Tests start each shell that is installed (bash, zsh, sh, dash, busybox
  ash, fish) through kc's start path with a temporary HOME of fake
  startup files; CI installs zsh, fish and busybox for them.
