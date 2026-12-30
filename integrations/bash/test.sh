#!/bin/bash
# Tests zing.bash in real interactive shells, with fake commands and a temporary data folder.
here=$(cd "$(dirname "$0")" && pwd)
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
failed=0

cat > "$root/rc" <<'RC'
PROMPT_COMMAND='seen=$?'
HISTCONTROL=ignoreboth
HISTFILE=
git() { return "${code:-0}"; }
go() { return "${code:-0}"; }
make() { return "${code:-0}"; }
npm() { return "${code:-0}"; }
pytest() { return "${code:-0}"; }
uv() { return "${code:-0}"; }
RC
printf '. "%s/zing.bash"\n. "%s/zing.bash"\n' "$here" "$here" >> "$root/rc"

typed() {
	rm -rf "$root/data"
	mkdir "$root/data"
	printf '%s\n' "$@" | ZING_DATA=$root/data bash --noprofile --rcfile "$root/rc" -i 2>/dev/null
}

. "$here/../break-cases.sh"

rm -rf "$root/data"; mkdir "$root/data"
ZING_DATA=$root/data bash -c '. "$1/zing.bash"; git() { :; }; git push' _ "$here"
if [ -e "$root/data/break" ] ; then
	printf 'FAIL a script is not a person at a prompt\n'
	failed=1
else
	printf 'ok   a script is not a person at a prompt\n'
fi
exit $failed
