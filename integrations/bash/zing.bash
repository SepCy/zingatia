# Tells zing watch about a break when you finish a commit, a push or a test run. Source it in ~/.bashrc.
# It reads only the commands that a person types at a prompt. Commits by Claude Code are not breaks
# of the user, and the Claude Code hook already tells the news when Claude stops.
[[ $- == *i* && -z ${__zing_start:-} ]] || return 0

__zing_dir=${ZING_DATA:-$(sh "$(dirname "${BASH_SOURCE[0]}")/../zing-data.sh")}
. "$(dirname "${BASH_SOURCE[0]}")/../break-patterns.sh"

__zing_break() {
	local status=$? line
	[[ -n $__zing_ran ]] || return "$status"
	__zing_ran=
	line=$(HISTTIMEFORMAT='' builtin history 1)
	[[ $line =~ ^\ *[0-9]+\*?\ *(.*) ]] && line=${BASH_REMATCH[1]}
	__zing_tell "$status" "$line"
	return "$status"
}

# Bash expands PS0 before it runs a command, but not for an empty line, so an empty line does not
# count the last command again. The arithmetic sets the variable, and the length 0 prints nothing.
__zing_ran=
PS0="${PS0:-}"'${PS1:$((__zing_ran=1, 0)):0}'
PROMPT_COMMAND="__zing_break${PROMPT_COMMAND:+; $PROMPT_COMMAND}"
