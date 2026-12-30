#!/bin/sh
# Tests how the integration scripts find the data folder, in copies of both layouts.
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$root"' EXIT
failed=0

home="$root/my home"
data="$home/.local/share/zingatia"
repo="$root/my repo"
mkdir -p "$data" "$repo/.data"
cp -R "$here" "$data/integrations"
cp -R "$here" "$repo/integrations"

check() {
	if [ "$2" = "$3" ]; then
		printf 'ok   %s\n' "$1"
	else
		printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$1" "$3" "$2"
		failed=1
	fi
}

clean() {
	env -u XDG_DATA_HOME -u ZING_DATA HOME="$home" "$@"
}

find_data() {
	script=$1
	shift
	clean "$@" sh "$script/integrations/zing-data.sh"
}

fill() {
	: > "$1/status.txt"
	printf 'for_you\tgitlab:a/b#%s\tgitlab\ta/b\t2026-12-18T08:00:00Z\tOne\n' "$2" > "$1/new.tsv"
}

check "an installed script uses the standard folder" "$(find_data "$data" A=)" "$data"
check "an installed script obeys XDG_DATA_HOME" "$(find_data "$data" XDG_DATA_HOME=/x)" "/x/zingatia"
check "a relative XDG_DATA_HOME does not count" "$(find_data "$data" XDG_DATA_HOME=x)" "$data"
check "a checkout uses its .data folder" "$(find_data "$repo" XDG_DATA_HOME=/x)" "$repo/.data"
check "ZING_DATA wins" "$(find_data "$repo" ZING_DATA=/z)" "/z"

fill "$data" 1
fill "$repo/.data" 2
check "the installed badge reads the standard folder" \
	"$(clean sh "$data/integrations/claude-code/zing-badge.sh")" "✉ #1 "
check "the badge of a checkout reads .data" \
	"$(clean sh "$repo/integrations/claude-code/zing-badge.sh")" "✉ #2 "

cat > "$root/notify" <<'REC'
#!/bin/sh
REC
chmod +x "$root/notify"
for layout in "$data" "$repo"; do
	printf '{"hook_event_name":"Stop"}' | clean ZING_NOTIFY="$root/notify" sh "$layout/integrations/claude-code/zing-break.sh" > /dev/null
	printf 'git() { :; }\n. "%s/integrations/bash/zing.bash"\n' "$layout" > "$root/rc"
	printf 'git push\n' | clean HISTFILE= bash --noprofile --rcfile "$root/rc" -i > /dev/null 2>&1
done
for dir in "$data" "$repo/.data"; do
	check "the hook and the bash add-on write in ${dir#"$root/"}" \
		"$(cd "$dir" && ls announced.tsv break 2>/dev/null | tr '\n' ' ')" "announced.tsv break "
done
exit $failed
