# 0380. A message log keeps the recent messages

- Status: Accepted
- Date: 2026-11-28
- Issue: #380 (the message log; the lists, the frame of a bad connection
  and port forwards of deleted pods are separate changes)

## Context

kc shows errors and confirmations on the bottom line for a few seconds.
A message longer than the terminal is cut at its width, and once it is
gone it cannot be read again: a user who looked at the panels missed it,
and kc writes messages nowhere else. #380 asks for a place where the
recent messages can be read.

## Decision

1. **The app keeps the last 200 messages of the bottom line.** Every
   `showToastMsg`, error or confirmation, is kept with the time it was
   shown, in memory, on the UI goroutine, so no lock is needed. The same
   text shown again in a row is one entry with a count and the time it
   was first shown, so a retry loop that repeats its error does not push
   out the others. The oldest entry is dropped first.
2. **Command > Message log opens them in the text viewer**, newest
   first, with the local time before each message and long lines
   wrapped, so a message the bottom line cut is read whole. The viewer
   searches (`F7`) and copies (`M-a`, or a selection) as for any other
   text; `Esc` closes it.
3. The log is not saved between runs and has no key of its own; the
   menu entry is enough for something read now and then.

## Alternatives considered

- **A panel mode.** It would stay open next to the lists, but it needs
  its own widget, refresh and key handling for a list that changes a
  few times a minute.
- **Write the messages to a file.** It survives the run, but the user
  has to find and open it, and it needs a place and a size limit.

## Consequences

- A message missed on the bottom line can be read later in full.
- Up to 200 short strings stay in memory for the whole run.
