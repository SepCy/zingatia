# Tells zing watch about a break when you finish a commit, a push or a test run. Source it in ~/.zshrc.
# It reads only the commands that a person types at a prompt. Commits by Claude Code are not breaks
# of the user, and the Claude Code hook already tells the news when Claude stops.
[[ -o interactive && -z ${__zing_start:-} ]] || return 0

# %x is the path of this file, also when an option changes $0.
__zing_here=${${(%):-%x}:A:h}
__zing_dir=${ZING_DATA:-$(sh "$__zing_here/../zing-data.sh")}
. "$__zing_here/../break-patterns.sh"

# zsh does not call preexec for an empty line, so an empty line does not count the last command again.
__zing_preexec() {
	# $1 is empty when the history is off. $3 is the command after the aliases.
	__zing_line=${1:-$3}
}

__zing_precmd() {
	local code=$?
	# The options of the user must not change the patterns.
	emulate -L zsh
	local line=$__zing_line
	__zing_line=
	__zing_tell "$code" "$line"
	return $code
}

__zing_line=
autoload -Uz add-zsh-hook
add-zsh-hook preexec __zing_preexec
add-zsh-hook precmd __zing_precmd
