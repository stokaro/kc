# kc's status hook for bash (docs/adr/0383-shell-integration-hook.md).
#
# kc starts bash with --rcfile pointing to this file, which bash then reads
# in place of ~/.bashrc. It reads ~/.bashrc as bash would and puts
# __kc_osc133_prompt first in PROMPT_COMMAND. Before each prompt the
# function sends an OSC 133 D mark with the status of the last command.
# It returns that status and is called with "$_", so the rest of
# PROMPT_COMMAND still sees $? and $_ of the user's command.
#
# The function is defined before ~/.bashrc runs, so aliases defined there
# do not change it.
#
# Where bash is built with SYS_BASHRC (/etc/bash.bashrc on Debian, Ubuntu
# and Arch), bash reads that file by itself before this one, as before any
# rc file; reading it here would run it twice.

__kc_osc133_prompt() {
	local __kc_status=$?
	builtin printf '\033]133;D;%s\007' "$__kc_status"
	return "$__kc_status"
}

if [ -f ~/.bashrc ]; then
	. ~/.bashrc
fi

# A newline keeps any PROMPT_COMMAND valid after the hook. For an array
# (bash 5.1+) this replaces element 0 and keeps the others.
case ${PROMPT_COMMAND-} in
*__kc_osc133_prompt*) ;;
*) PROMPT_COMMAND=$'__kc_osc133_prompt "$_"\n'"${PROMPT_COMMAND-}" ;;
esac
