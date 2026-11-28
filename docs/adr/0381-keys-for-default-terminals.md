# 0381. Reach every action from default macOS, tmux and VS Code terminals

- Status: Proposed
- Date: 2026-11-28
- Issue: #381
- Follows: [0046](0046-custom-command-hotkeys.md) for custom hotkeys, [0048](0048-menu-bar.md) for the menu bar, [0376](0376-keys-reach-the-shell.md) for the Esc prefix and the shell line

## Context

About 30 kc actions are on `M-` keys only, `F1` to `F10` need `fn` on a
Mac laptop, Mac keyboards have no `Insert`, and several terminals do not
send `C-1` and `C-2`. Out of the box:

- Option is not Meta in Terminal.app, iTerm2, kitty, Ghostty, Alacritty
  and VS Code. Option-f types `ƒ`, which starts a shell line.
- tmux before 3.5 (Ubuntu 22.04 and 24.04, Debian 12) waits 500 ms after
  `Esc` and joins `Esc` and a fast key into one Meta key. kc mapped no
  `alt+digit`, so a fast `Esc 3` did nothing.
- GNOME, KDE and Xfce keep `Alt-F1` and `Alt-F2`; VS Code takes `F1`,
  `F5` and `F6`; GNOME Terminal takes `F1` and `F10`.

The fallbacks had gaps. `Esc i` was documented but typed `i`. `M-F1` and
`M-F2` had no Esc form. The dashboard acted on `Esc` at once, so `Esc`
and a digit did not work there. Access (`M-k`), Overview (`M-i`), Attach
(`M-t`), container Shell (`M-x`) and Node actions (`M-n`, the only way to
cordon or drain) had no menu entry. Nothing showed that `C-x` or `Esc`
waited for a key, so a forgotten `C-x` took the next key unseen.

The issue left open what a composed Option character should do, how the
dashboard's `Esc` and a digit share one key, where the prefix marker
goes, and whether built-in keys get a remap table.

## Decision

1. **`Esc i` opens the overview**, as `M-i` does.
2. **`M-0` to `M-9` are the function keys** at the panels, in dialogs and
   viewers, and in the dashboard: `M-1` to `M-9` are `F1` to `F9` and
   `M-0` is `F10`, as `Esc` and a digit are. This makes a fast `Esc 3`
   under old tmux work. kc matches the key code with Alt and no other
   modifier. A custom command whose hotkey is `M-<digit>` runs first;
   the digits stay out of `builtinHotkeys`, so such hotkeys keep loading
   (`docs/commands.md` uses `M-1` as its example).
3. **`Esc F1` and `Esc F2` are `M-F1` and `M-F2`**, the panel options of
   the left and right panel.
4. **The dashboard waits for the key after `Esc`.** A lone `Esc` steps
   back (collapse, cursor, drilldown, close) when `input.escTimeout`
   passes, 1 second by default, as a lone `Esc` closes a viewer. `Esc`
   and a digit is the F-key. Any other key steps back at once and then
   does its job, so `Esc Esc` still takes two steps without waiting.
   When that step closed the dashboard, the key goes to the panels, as
   it did when `Esc` closed the dashboard at once. A click drops a
   pending `Esc`, and a timeout that finds the menus or a dialog open
   does not step back.
5. **The function key bar shows a pending prefix.** While `C-x` or `Esc`
   waits, the bar starts with ` C-x- ` or ` Esc- ` in yellow on black, as
   Emacs echoes a prefix; the slots take the rest of the row and clicks
   skip the marker. The panels and the dashboard show it. Dialogs and
   viewers keep their own Esc sequence and footers and show no marker.
6. **Any key ends the Esc prefix, and only its own timeout does.** Keys
   that kc handles before the Esc forms, such as `Tab`, used to leave the
   prefix armed, so `Esc Tab x` read `x` as `M-x`. Each prefix now has a
   number, and its timeout message carries it: the timeout of an earlier
   `Esc` does not end a newer one. Dialogs keep `EscTimeoutMsg`.
7. **A composed Option character shows a hint once.** When the shell
   line is empty and the key is a character macOS types for Option and a
   letter on the US layout (`ƒ`, `∂`, `∫` and the like) whose letter kc
   binds as `M-<letter>`, the info line shows for 10 seconds:
   `Option is not sent as Meta. Press Esc, then the letter, or turn on "Use Option as Meta" in your terminal.`
   The character still goes to the shell. The hint shows once per run.
   Option-e, i, n and u start a dead-key accent and type nothing alone,
   so they are not in the set; characters for unbound letters (`œ` for
   q, `˙` for h) and digits do not count.
8. **Every `M-` key and `C-x` chord of the panels has a menu entry.**
   File gains Shell in container (`M-x`), Attach to main process
   (`M-t`), Node actions (`M-n`) and Check access (`M-k`); Command gains
   Cluster overview (`M-i`). Shell and Attach are gray when the row has
   no container to exec into, Node actions when there is no node target.
   Select group moves its hotkey letter from `s` to `g` so that Node
   action`s` has one. A test walks `appconfig.BuiltinHotkeys()` and fails
   for a key without a menu entry. The keys that act only inside the
   logs viewer (`M-a`, `M-A`, `M-g`, `M-m`, `M-v`, `M-z`) count when the
   viewer's footer shows them, and `M-s` counts through `C-s`, Quick
   search.
9. **Tall menus scroll.** File and Command now have 24 rows with their
   separators, and an 80x24 terminal has room for 21 below the bar. A
   drop-down shows the entries that fit, draws an arrow in its top or
   bottom frame where more are, and scrolls as the highlight moves;
   `Home`, `End`, the wheel and clicks work on the scrolled list.
10. **A Terminal setup help topic** covers macOS Option and `fn`, tmux
    `escape-time` and `extended-keys`, GNU screen, VS Code
    `terminal.integrated.sendKeybindingsToShell`, and the GNOME Terminal
    `F10` accelerator. The help index and the README quick start link it,
    and `input.escTimeout` is now in `docs/configuration.md`.
11. **No `keys:` remap table.** See below.

## Alternatives considered

- **Reserve `M-0` to `M-9` for kc.** Custom commands that use them,
  including the documented example, would be refused at startup. A
  command that takes a digit has chosen it; the F-key is still on the
  function key and `Esc` and the digit.
- **Drop the composed character, or run the `M-` action instead.** kc
  cannot tell `ƒ` meant as Meta from `ƒ` meant as text, and swallowing
  typed text is worse than one hint. Showing the hint on every such key
  is noise once the user knows.
- **Detect whether Option sends Meta.** No terminal query reports it.
  The kitty keyboard protocol would tell, but Terminal.app and VS Code
  do not speak it.
- **Close the dashboard on `Esc Esc`, as dialogs do.** `Esc` steps back
  one level in the dashboard, and two presses for one step changes that
  for everyone. The viewer's rule, a lone `Esc` acts on the timeout,
  keeps one press per step.
- **Put the marker on the command line or the menu bar.** The command
  line shows the kubectl command and the menu bar can be hidden; the
  function key bar is always on screen and is where mc users look for
  keys.
- **Split File into two menus.** mc's five menus are part of the model,
  and the Left and Right menus (22 rows) and Command (23 rows) already
  ran off an 80x24 screen; scrolling fixes every menu.
- **A `keys:` table to remap built-in keys.** Built-in keys are matched
  as strings in the panel switch, the dashboard, each viewer and each
  dialog, not through one table. A remap needs a dispatch layer in all
  of them, menu labels and footer hints that follow the mapping, help
  pages that name the user's key, and conflict checks against custom
  hotkeys. The Esc forms and the menus already reach every action, and
  the issue marked the table optional. It stays open for when users ask
  for it.

## Consequences

- A lone `Esc` in the dashboard acts after the Esc timeout, not at once.
  `input.escTimeout` sets the delay for the panels, viewers and the
  dashboard alike.
- `M-<digit>` no longer reaches the shell from an empty shell line. With
  text on the line it still goes to the shell, as every `M-` key does.
- The hint knows only the US layout. Other layouts compose other
  characters for Option and get no hint; the help topic still applies.
- The hint is one line of 105 columns, like every kc message on the
  command line. A narrower terminal cuts it after the Esc advice, at
  80 columns in the middle of "Use Option as Meta".
- A new built-in `M-` key or `C-x` chord fails the menu test until it has
  a menu entry or, for a viewer key, a footer hint.
- Real terminal emulators were not tested; the terminal settings in the
  help topic come from their documentation.
