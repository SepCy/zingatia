#!/bin/bash
# Tests zing.zsh in real interactive shells, with fake commands and a temporary data folder.
here=$(cd "$(dirname "$0")" && pwd)
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
failed=0

cat > "$root/.zshrc" <<'RC'
precmd() { seen=$?; }
HISTFILE=
PROMPT=
git() { return "${code:-0}"; }
go() { return "${code:-0}"; }
make() { return "${code:-0}"; }
npm() { return "${code:-0}"; }
pytest() { return "${code:-0}"; }
uv() { return "${code:-0}"; }
RC
printf '. "%s/zing.zsh"\n. "%s/zing.zsh"\n' "$here" "$here" >> "$root/.zshrc"

typed() {
	rm -rf "$root/data"
	mkdir "$root/data"
	printf '%s\n' "$@" | ZDOTDIR=$root ZING_DATA=$root/data zsh -d -i 2>/dev/null
}

. "$here/../break-cases.sh"

rm -rf "$root/data"; mkdir "$root/data"
ZING_DATA=$root/data zsh -f -c '. "$1/zing.zsh"; git() { :; }; git push' _ "$here"
if [ -e "$root/data/break" ]; then
	printf 'FAIL a script is not a person at a prompt\n'
	failed=1
else
	printf 'ok   a script is not a person at a prompt\n'
fi

mkdir -p "$root/my repo/.data" "$root/home"
cp -R "$here/.." "$root/my repo/integrations"
printf 'git() { :; }\n. "%s/integrations/zsh/zing.zsh"\n' "$root/my repo" > "$root/home/.zshrc"
printf 'git push\n' | env -u ZING_DATA ZDOTDIR="$root/home" zsh -d -i > /dev/null 2>&1
if [ -e "$root/my repo/.data/break" ]; then
	printf 'ok   the add-on finds the data folder of its checkout\n'
else
	printf 'FAIL the add-on finds the data folder of its checkout\n'
	failed=1
fi
exit $failed
