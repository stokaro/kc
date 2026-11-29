// Package hook makes a shell that a terminal program starts report the
// exit status of each command. With the hook, bash, zsh, sh, dash, ash and
// fish 3 send an OSC 133 D mark with the status before each prompt, and
// the program reads it from the shell's output, to show whether the last
// command failed, for example. fish 4 sends the marks itself.
//
// The program builds the exec.Cmd that starts the user's shell and, before
// it starts the command, calls Prepare with it and a directory the program
// owns. Prepare finds the shell from the command's name, writes the
// shell's startup script into a directory under root named after the
// version of the scripts, and adds what makes the shell read it: bash
// reads kc.bash given with --rcfile, zsh reads kc.zsh as .zshenv from
// ZDOTDIR, sh reads kc.sh from ENV, and fish runs kc.fish given with -C.
// Each script reads the user's own startup file first and leaves no trace
// in the environment. A shell the package does not know starts unchanged.
// Set cmd.Env before the call, to os.Environ() for the program's own
// environment: for zsh and sh, Prepare adds a variable to it, and a nil
// Env would then hold only that variable.
//
// The directories are private to the user (0700) and the files 0600. A
// file with other content is replaced atomically, so several programs and
// versions can share root, and nothing removes the files. The scripts and
// the variables they use are named after kc, the program they were
// written for.
package hook
