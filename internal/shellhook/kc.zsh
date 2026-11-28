# kc's status hook for zsh (docs/adr/0383-shell-integration-hook.md).
#
# kc starts zsh with ZDOTDIR pointing to the directory of this file, which
# zsh reads as .zshenv. It puts ZDOTDIR back as it was and reads the
# user's .zshenv; zsh then reads the other startup files from the user's
# ZDOTDIR as usual. In an interactive shell it adds __kc_osc133_init to
# precmd_functions. At the first prompt, after .zshrc ran, that puts
# __kc_osc133_precmd first in precmd_functions. Before each prompt
# __kc_osc133_precmd sends an OSC 133 D mark with the status of the last
# command; zsh gives every precmd hook that status.
#
# Builtins are quoted so that aliases do not change them.

if [[ -n "${KC_ORIG_ZDOTDIR+x}" ]]; then
	'builtin' 'export' ZDOTDIR="$KC_ORIG_ZDOTDIR"
	'builtin' 'unset' 'KC_ORIG_ZDOTDIR'
else
	'builtin' 'unset' 'ZDOTDIR'
fi

{
	# zsh reads .zshenv from ZDOTDIR, else from HOME, and skips a file it
	# cannot read.
	'builtin' 'typeset' __kc_file="${ZDOTDIR-$HOME}/.zshenv"
	[[ ! -r "$__kc_file" ]] || 'builtin' 'source' -- "$__kc_file"
} always {
	'builtin' 'unset' '__kc_file'
	if [[ -o interactive ]]; then
		__kc_osc133_precmd() {
			'builtin' 'printf' '\e]133;D;%s\a' "$?"
		}
		__kc_osc133_init() {
			'builtin' 'emulate' -L zsh
			precmd_functions=(__kc_osc133_precmd ${precmd_functions:#(__kc_osc133_init|__kc_osc133_precmd)})
			'builtin' 'unfunction' __kc_osc133_init
			# The mark at the first prompt tells kc that marks follow.
			__kc_osc133_precmd
		}
		'builtin' 'typeset' -ga precmd_functions
		precmd_functions+=(__kc_osc133_init)
	fi
}
