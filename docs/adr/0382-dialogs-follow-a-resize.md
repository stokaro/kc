# 0382. Open dialogs follow a terminal resize

- Status: Proposed
- Date: 2026-11-29
- Issue: #382, follow-up to PR #411
- Amends: [0382](0382-dialog-input-selection-and-screen-width.md), the consequence that a resize keeps the dialog's size

## Context

[0382](0382-dialog-input-selection-and-screen-width.md) sizes a windowed
dialog to the screen when it opens, and fits it again when its wrapped
text changes height. A terminal resize while a dialog was open only told
the dialog the new screen size. The window kept its width, its height,
its place and the wrapping of its text:

- From 120x40 to 80x24, the Scale confirmation stayed 78 columns wide,
  wider than the screen less two columns on each side that 0382 allows,
  and lower than a dialog opened at 80x24. A namespace picker over the
  right panel stayed at the right edge of the screen; opened at 80x24 it
  is too wide for the panel and sits in the middle.
- A dialog opened at 80x24 kept the width and place it got there when
  the screen grew: a confirmation wrapped for 80 columns stayed narrow
  and off center at 120x40.
- The help window kept its size and the screen it was opened over, so
  at 80x24 it drew a 120x40 background and more lines than the screen.
- Only the top dialog was told the new size. A viewer under a dialog
  drew at the old size behind it, and the viewer options drew a snapshot
  of the viewer taken when they opened; after a resize they drew the
  panels instead.
- The dashboard did not hear a resize while a dialog covered it. It
  kept its old size behind the help window, and after the dialog closed
  until the next resize.
- The confirmation of a custom command wrapped the command at the width
  of the screen when it opened and kept the wrapped lines. Measured
  again after a resize, they gave the old width.

The F8 dialog and the view options had their own resize code; every
other dialog did not follow.

## Decision

1. **A resize fits every open dialog as if it were opened at the new
   size.** The code that sizes a window when the dialog opens stays with
   the modal as `Modal.refit`. After a resize, kc runs it for each dialog
   on the stack, bottom first, once the panels and the shell line have
   their new size. Full-screen modals, the viewers, take the new screen
   size. The window gets the size and place `fitModalWindow` gives a
   dialog that opens at this size: over its panel when it fits there,
   else centered on the screen.
2. **A fallback size that depends on the screen is computed at each
   fit.** Some dialogs give a fallback width of "the content, within the
   screen less three columns on each side": the confirmations, the
   command prompts and the copy dialog. The view options take half their
   panel. They pass the fallback as a function
   (`configureModalWindowFunc`), so a resize computes it for the new
   screen.
3. **The F8 dialog and the help window follow too.** They size their
   windows themselves and set `refit` to that code. The help window
   takes its background again at the new size: the panels when dialogs
   are open under it, else the screen as it is (the panels or the
   dashboard).
4. **The content keeps its state.** A refit gives the content new
   dimensions and asks its preferred size; it does not rebuild it. Typed
   text, the cursor, the selected prefill, the focused button, the
   scroll and the selection in a picker stay. Text wraps again at the
   new width. A picker keeps its scroll, but when the window grew it
   leaves no empty rows under its last entry while entries above are
   hidden; it scrolls up just enough. Content does not wrap its text for
   the screen when it opens: the confirmation of a custom command passes
   the command lines whole, and the dialog wraps them when it draws, as
   it does for the other confirmations.
5. **A dialog over a viewer draws the viewer live.** The viewer options
   draw the viewer behind them on each frame, as the log filter, log
   sources and log fields dialogs already did, so the viewer behind
   follows the resize.
6. **The dashboard takes a resize under a dialog too.** It gets the new
   size while a dialog is open, so the help window draws it at the new
   size and it fits the screen when the dialog closes.

## Alternatives considered

- **Clamp the old window when it is drawn.** That was the behavior: the
  frame was cut at the screen's edge and its text was wrapped for the
  old width. A smaller window that is not wrapped again loses the end
  of its lines.
- **Send the resize to each dialog's content.** Each of the dialogs
  would need its own code, and the content does not know the panels or
  the place of its window. The window sizing is already in one place.
- **Open the dialog again at the new size.** The openers do more than
  size a window: they start requests, record pending actions and
  register the modal. Typed text, focus and scroll would have to be
  carried over by hand.
- **Fit only the top dialog.** A dialog under it came back at the old
  size when the top one closed, and a viewer drew at the old size behind
  the dialog over it.
- **Draw the help background live.** It would change more than the
  resize: the help window keeps the snapshot it took when it opened and
  takes it again only on a resize.

## Consequences

- A resize can move a dialog between its panel and the middle of the
  screen, the same choice `fitModalWindow` makes when a dialog opens.
- A wrapped confirmation can get taller or shorter on a resize; at a
  small size it is cut at the bottom as when it opens there.
- Code that sizes a window must go through `configureModalWindow`,
  `configureModalWindowFunc`, or set `Modal.refit` itself; a window
  sized another way keeps its size on a resize.
- A picker that grows may scroll up to fill its rows, so its top entry
  can change.
- Content that bakes the screen width into its text when it opens does
  not follow a resize; it should wrap when it draws.
