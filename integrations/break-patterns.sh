# The commands that count as a break. bash/zing.bash and zsh/zing.zsh source this file.
__zing_start='(^|[;&|(]) *([A-Za-z_][A-Za-z0-9_]*=[^ ]* +)*'
__zing_end='([ ;&|)]|$)'
__zing_commit="${__zing_start}git( +-[cC] +[^ ]+)* +commit${__zing_end}"
__zing_name='([^ ;&|]*[-_:/])?tests?([-_:][^ ;&|]*)?([ ;&|)]|$)'
__zing_push="${__zing_start}git( +-[cC] +[^ ]+)* +push${__zing_end}"
__zing_test="${__zing_start}((make|npm|pnpm|yarn|bun|go|cargo)( +[^ ;&|]+)* +${__zing_name}|((npx|uv run|poetry run|python3? -m) +)?(pytest|jest|vitest|tox)([ ;&|)]|\$))"

# Writes the kind of each break of the command line $2, which ended with the status $1.
__zing_tell() {
	local kinds=
	# Failed tests end a test run too. A status of 126 or more means that the tests did not run to their end.
	[[ $1 -lt 126 && $2 =~ $__zing_test ]] && kinds+=$'test\n'
	[[ $1 -eq 0 && $2 =~ $__zing_commit ]] && kinds+=$'commit\n'
	[[ $1 -eq 0 && $2 =~ $__zing_push ]] && kinds+=$'push\n'
	[[ -n $kinds && -d $__zing_dir ]] && printf '%s' "$kinds" 2>/dev/null >> "$__zing_dir/break"
	return 0
}
