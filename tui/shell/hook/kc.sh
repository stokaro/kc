# kc's status hook for sh, dash and ash (docs/adr/0383-shell-integration-hook.md).
#
# kc starts the shell with ENV pointing to this file, which an interactive
# shell reads at start. It puts ENV back as it was, reads the file ENV
# named, and puts an OSC 133 D mark with $? in front of PS1, so the shell
# sends the status of the last command with each prompt.

if [ -n "${KC_ORIG_ENV+x}" ]; then
	ENV=$KC_ORIG_ENV
	unset KC_ORIG_ENV
else
	unset ENV
fi

if [ -n "${ENV-}" ]; then
	# The shell expands ENV before it reads the file, and skips a file it
	# cannot read.
	case $ENV in
	*[\"\`\\]*) __kc_env=$ENV ;;
	*) eval "__kc_env=\"$ENV\"" ;;
	esac
	case $__kc_env in
	*/*) ;;
	*) __kc_env=./$__kc_env ;;
	esac
	if [ -r "$__kc_env" ]; then
		. "$__kc_env"
	fi
	unset __kc_env
fi

case ${PS1-} in
*'133;D;'*) ;;
*)
	if [ -n "${BASH_VERSION-}" ]; then
		# bash in POSIX mode: \[ \] tell its line editor that the mark
		# takes no room.
		PS1='\[\033]133;D;$?\007\]'"${PS1-}"
	else
		PS1="$(printf '\033]133;D;%s\007' '$?')${PS1-}"
	fi
	;;
esac
