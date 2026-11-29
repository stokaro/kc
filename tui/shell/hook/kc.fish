# kc's status hook for fish 3 (docs/adr/0383-shell-integration-hook.md).
# kc passes it to fish with -C, which runs it after the configuration.
# fish 4 sends OSC 133 marks itself, so this does nothing there. In fish 3
# a fish_postexec handler sends an OSC 133 D mark with the status of each
# command; the mark sent at once tells kc that marks follow.
if string match -qr '^[0-3]\.' -- $version
    function __kc_osc133_postexec --on-event fish_postexec
        printf '\e]133;D;%s\a' $status
    end
    printf '\e]133;D;0\a'
end
