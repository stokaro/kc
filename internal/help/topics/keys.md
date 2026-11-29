# Keys

The keys of the panels, from kc's own key tables. A dialog or a viewer
shows its keys in its bottom bar, and its help page lists them.

When the terminal does not send a key, `Esc` and a digit is the function
key and `Esc` and a letter the `M-` key; the bar at the bottom shows
`Esc-` while kc waits for it. Every `M-` key and `C-x` chord of the
panels is also in the `F9` menus. See [Terminal setup](terminal-setup.md)
and [Menu bar](menu-bar.md).

While the shell line holds typed text, it takes every key but the
function keys, `C-o`, `C-1`, `C-2`, `Up`, `Down`, `PgUp` and `PgDn`; see
[Shell, terminal and attach](shell.md).

## Function keys

- `F1`, `Esc 1`, `M-1`: help for what has focus: the dialog, the panel mode, the folder or the row
- `F2`, `Esc 2`, `M-2`: the user menu of custom commands; in a Logs panel, its options
- `F3`, `Esc 3`, `M-3`: view the row: YAML, logs, a file; in a Logs panel, its stream full screen
- `F4`, `Esc 4`, `M-4`: edit the object with kubectl edit, or a local file in the editor
- `F5`, `Esc 5`, `M-5`: copy to a local file, or between a container and a local panel
- `F6`, `Esc 6`, `M-6`: not used
- `F7`, `Esc 7`, `M-7`: create a namespace, in /namespaces
- `F8`, `Esc 8`, `M-8`: delete the marked rows, else the row under the cursor; stop a port forward
- `F9`, `Esc 9`, `M-9`: the menu bar
- `F10`, `Esc 0`, `M-0`: quit; asks first while port forwards, a node shell or a copy run
- `M-F1`, `M-F2`, `Esc F1`, `Esc F2`: the panel options of the left or right panel

A custom command whose hotkey is `M-<digit>` takes that key instead.

## Moving, marking and the panels

- `Enter`: enter the row; on /.. go up; on a row that cannot be entered, what F3 does
- `Up`, `Down`, `PgUp`, `PgDn`, `Home`, `End`: move the cursor
- `Left`, `Right`: scroll a list sideways when its columns are wider than the panel
- `Tab`: switch to the other panel; with one panel at full width, show both again
- `Ins`, `C-t`: mark the row and move down
- `C-a`: mark every row
- `+`, `-`: mark or unmark the rows whose name matches a pattern
- `*`: invert the marks
- `C-s`: quick search: type the start of a name
- `C-r`: read the panel again
- `C-z`: only the rows in a fault state, or all rows again
- `C-w`: columns normal or wide
- `C-u`: swap the panels
- `C-1`, `C-2`: the next mode of the left or right panel
- `C-o`: the shell full screen, and back
- `C-\`: the hotlist of saved locations
- `C-c`: goes to the shell: cancels its line or stops its command; kc does not quit

## Meta keys

Some act only in a viewer, as their text says.

- `M-a`, `Esc a`: copy all in the viewer
- `M-A`, `Esc A`: copy the original log records in the logs viewer
- `M-b`, `Esc b`: used-by objects
- `M-c`, `Esc c`: copy the kubectl command
- `M-d`, `Esc d`: required objects; the fields of a log line in the viewer
- `M-e`, `Esc e`: explain fields
- `M-f`, `Esc f`: row filter
- `M-g`, `Esc g`: the filter of the logs viewer
- `M-H`, `Esc H`: history list
- `M-i`, `Esc i`: the cluster overview
- `M-j`, `Esc j`: owners
- `M-k`, `Esc k`: access view
- `M-l`, `Esc l`: local directory panel
- `M-m`, `Esc m`: show one source of a merged log alone in the viewer
- `M-n`, `Esc n`: node actions
- `M-o`, `Esc o`: sort by the next column
- `M-p`, `Esc p`: port forward
- `M-r`, `Esc r`: reverse sort
- `M-s`, `Esc s`: quick search; the sources of a merged logs viewer
- `M-t`, `Esc t`: attach to a container
- `M-u`, `Esc u`: history forward
- `M-v`, `Esc v`: raw or formatted lines in the logs viewer
- `M-w`, `Esc w`: the width of the active panel
- `M-x`, `Esc x`: shell in a container
- `M-y`, `Esc y`: history back
- `M-z`, `Esc z`: undo the last log field action in the viewer

## C-x chords

`C-x`, then the second key. The bar at the bottom shows `C-x-` while
kc waits for it.

- `C-x a`: compare whole lists
- `C-x c`: compare a list with another context
- `C-x C-d`: compare manifests
- `C-x d`: compare lists
- `C-x f`: freeze a panel's display
- `C-x g`: dashboard
- `C-x m`: metric sources
- `C-x n`: NetworkPolicy between two pods
- `C-x p`: pin a panel's target
- `C-x w`: investigation window

## See also

- [Panels and object lists](panels.md)
- [Custom commands and the user menu](custom-commands.md)
- [Help](help.md)
