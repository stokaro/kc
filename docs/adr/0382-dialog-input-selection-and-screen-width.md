# 0382. Prefilled inputs start selected, dialogs use the screen width, Scale checks for HPAs

- Status: Accepted; the consequence that a resize keeps the dialog's size is amended by [0382-dialogs-follow-a-resize](0382-dialogs-follow-a-resize.md) (open dialogs are fitted to the new screen)
- Date: 2026-11-28
- Issue: #382
- Follows: [0033](0033-workload-actions.md) for the Scale dialog, [0056](0056-namespace-scoped-access.md) for the HPA read

## Context

Three problems showed up in the Scale flow, and each one also affects
other dialogs:

- A prefilled input took typed keys at the end of its value. Scale offers
  the current count, so typing `3` over `2` asked for 23. The select group
  dialog offers `*`, so typing `web-*` gave `*web-*`. mc selects a
  prefilled value: the first printable key replaces it, a cursor key keeps
  it for editing.
- Windowed dialogs could be no wider than their panel. At 80x24 a panel
  is 40 columns, so the Scale confirmation cut its notes and the kubectl
  command. At 120x36 the port forward dialog showed
  `kubectl port-forward -n shop pod` and the filter dialog lost the end of
  its hint. Lines that did not fit were cut, not wrapped.
- Scale accepted the current count and opened a `2 -> 2` confirmation.
  The confirmation always said that an HPA may change the count, also for
  a Deployment that no HPA targets.

## Decision

1. **A value the program puts in an input starts selected.** All dialog
   inputs use `dialog.Field`, which wraps the bubbles text input. A
   non-empty value set by `NewInput` or `SetValue` (a default, the last
   search, a candidate from Find) is selected and drawn in the skin's mark
   colors (cyan on black, mc's `inputmark`).
   - A printable key or a paste replaces the value.
   - Backspace, Delete, `C-w`, `C-u` and `C-k` clear it.
   - Left, Right, Home, End and the word moves keep it and move the
     cursor, so the next key edits.
   - Keys the input does not use (Tab, Enter, Up, Down, function keys)
     and mouse clicks leave the selection as it is. A blurred input keeps
     its selection until it has the focus again.
   - An empty input has nothing to select; typing appends as before.

   This covers every prefilled dialog: Scale, select and unselect group,
   the command prompts, copy to local, the copy into a container, saved
   views, the visibility save, metric sources, the logs filter and limit,
   and the viewer's search dialog (`F7`), which offers the last search.
2. **Windowed dialogs are limited by the screen, not the panel.** A
   dialog may be as wide as the screen less two columns on each side. One
   that fits its panel stays centered over it, as before; a wider one is
   centered on the screen.
3. **Confirmation and input dialogs wrap long lines at spaces.** The
   title, notes and kubectl command of a red confirmation, and the
   description and error of an input dialog, wrap to the dialog width. A
   detail value continues under the value column; a note or the command
   continues two columns in. Only spaces break a line, so a wrapped
   command still reads the same when it is copied. A word longer than the
   line is cut into pieces. The opt-in
   `TextInputModalConfig.WrapDescription` is gone, since every
   description wraps. Scale, Restart
   and Roll back put their kubectl command in `Confirmation.Command`
   whole instead of wrapping it into the notes at 50 columns, so the
   dialog grows to the command and wraps it only when the screen is too
   narrow. Their notes stay wrapped at 50 columns, so prose does not set
   the dialog width.
4. **A dialog whose wrapped text changes height is fitted again.** The
   port forward dialog shows the command for the typed ports, so its
   wrapped hint can grow by a line. Content that implements
   `NeedsRefit() bool` is asked after each update of the active dialog,
   and when the height changed the window is sized and placed again. The
   buttons stay in view.
5. **Scale refuses the current count.** The value dialog shows
   `web already has 2 replicas` and stays open. `1 replica` is singular.
6. **Scale notes an HPA only when one targets the object.** Prepare runs
   on the command goroutine, off the UI loop. It starts the HPA check in
   parallel with the scale read and waits for it up to 2 seconds. The
   check lists HPAs in the namespace with the per-type scope decision of
   0056: the shared cache, a namespace cache, or Forbidden without a
   request. It keeps the HPAs whose `scaleTargetRef` names the group, kind
   and name of the object. The confirmation then says one of:
   - nothing, when no HPA targets the object;
   - `HorizontalPodAutoscaler web-hpa targets web (min 2, max 10) and may
     change the count again.` (min defaults to 1), or the names of
     several;
   - `kc may not list HorizontalPodAutoscalers in shop; one that targets
     web may change the count again.` when RBAC denies the list;
   - `kc could not check for a HorizontalPodAutoscaler (<why>); one that
     targets web may change the count again.` when the list failed, did
     not finish in 2 seconds, or no reader exists for this panel.

   The hedged notes keep the old warning where kc does not know. The
   dialog itself stays static: what Prepare learned is what it shows.

## Alternatives considered

- **Put the cursor at the start of a prefilled value, or clear it.** At
  the start, typing still mixes old and new text. A cleared input loses
  the default that the dialog offers for a reason (the current count, the
  last search). The mc rule keeps both.
- **Select only in the dialogs of the issue.** The append behavior came
  from one constructor; fixing it there fixes every dialog that uses it,
  and a dialog that kept appending would surprise users who learned the
  rule elsewhere.
- **Keep the panel limit and only wrap.** At 80x24 a 40-column window
  wraps a kubectl command over three or four lines and pushes the buttons
  off a short screen. A screen-wide window wraps it once at most.
- **Look up HPAs in the background and update the open dialog.** The
  confirmation would change under the user's eyes, possibly after they
  read it, and the dialog would need stale-result handling for a value
  that matters only before the user confirms. A bounded wait in Prepare
  is simpler. The informer is usually warm, since the HPA list and the
  HPA diagnosis read the same cache.
- **Skip the HPA note when the check fails.** A user without list rights
  on HPAs would get no warning at all, which is worse than before.
- **Warn about an unchanged count in the confirmation.** The value dialog
  already has the error line, and a `2 -> 2` confirmation asks a question
  with no useful answer.

## Consequences

- Anyone used to appending must press End (or Right) first. Tests that
  typed after a prefilled value now press End or expect the new value.
- A cold HPA informer on a slow cluster can delay the confirmation by up
  to 2 seconds, and then the dialog says the check did not finish. A
  check that outlives the wait finishes in the background and is dropped.
- A dialog wider than its panel no longer sits over it, so it may cover
  both panels.
- A terminal resize while a dialog is open keeps the dialog's size; only
  a change of its wrapped text fits it again. Fitting dialogs on resize
  is follow-up work.
- An HPA whose `scaleTargetRef` names an old API group of the same kind
  (such as `extensions/v1beta1` Deployments) does not match. The HPA
  controller could not resolve such a reference on a current cluster
  either.
