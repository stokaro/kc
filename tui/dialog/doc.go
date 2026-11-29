// Package dialog draws the widgets of Midnight Commander's dialogs and runs
// their keys: lines of text, input lines, check boxes, separator rules and
// a row of push buttons, with the default button drawn "[< OK >]".
//
// A program builds a Form from Items (Text, Input, Check, Rule and
// Buttons), passes it key and mouse messages with Update, and draws it with
// View at the width of its dialog window. Update returns an Event that
// names the button pressed or the check box toggled; the program reads the
// values from the Fields and the bools it put in the Items. The Form
// handles what mc dialogs share: Tab, Shift-Tab, Up and Down move the
// focus, Left and Right move along the buttons, Space toggles or presses,
// Enter presses the focused button or else the default one, and
// M-<letter> picks the widget whose Label has that hotkey. Esc, the frame
// and the title belong to the program. View also returns the rows of the
// Rules, so that the frame can join them with tees.
//
// A Skin is the color set of one kind of dialog: Normal is mc's black on
// light gray, Danger its white on red. Field is an input line built on the
// bubbles text input; a value the program puts in it starts selected, as
// in mc, so the first key typed replaces it. RenderButtons, RenderCheckbox
// and RenderRule draw single widgets for a dialog laid out by hand.
//
// The standard dialogs are contents for a modal.Window: Question asks a
// red Yes/No question, TextInput reads one line of text, and Confirm
// confirms a change and names the command that does the same. Each
// reports its answer through a callback or a message, and the program
// closes the window.
package dialog
