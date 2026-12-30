#!/bin/sh
# Claude Code runs this hook when Claude stops and after each Bash command.
# It tells the user about new Zingatia items once. It always exits 0, so it never stops Claude.
# The OpenCode add-on runs it too, with ZING_PLAIN: then the text has only counts and names of tools.
here=$(dirname "$0")
dir=$(sh "$here/../zing-data.sh")
hook=$(cat)

# Claude Code does not show hook messages in every view, so a desktop notification carries them too.
notify() {
	if [ -n "${ZING_NOTIFY:-}" ]; then
		"$ZING_NOTIFY" "$1" "$2" >/dev/null 2>&1
		return
	fi
	# The text goes in as arguments, so AppleScript does not read it as code. macOS shows no markup.
	if command -v osascript >/dev/null; then
		osascript -e 'on run argv' \
			-e 'display notification (item 3 of argv) with title (item 1 of argv) subtitle (item 2 of argv)' \
			-e 'end run' Zingatia "$1" "$(printf '%s' "$2" | sed 's/&lt;/</g; s/&gt;/>/g; s/&amp;/\&/g')" >/dev/null 2>&1
		return
	fi
	command -v gdbus >/dev/null || return
	# zing watch writes the icon.
	icon=
	[ -f "$dir/icon.svg" ] && icon="file://$dir/icon.svg"
	gdbus call --session --timeout 2 --dest org.freedesktop.Notifications \
		--object-path /org/freedesktop/Notifications --method org.freedesktop.Notifications.Notify \
		Zingatia 0 "$icon" "$1" "$2" "[]" "{}" 10000 >/dev/null 2>&1
}
[ -f "$dir/new.tsv" ] || exit 0
lock="$dir/announced.lock"
# Two sessions can run this hook at the same time. mkdir is atomic, so only one of them announces.
tries=0
until mkdir "$lock" 2>/dev/null; do
	# A hook that was killed leaves its lock. Claude Code stops a hook after 5 s, so a lock that is minutes old is stale.
	[ -n "$(find "$lock" -prune -mmin +1 2>/dev/null)" ] && rmdir "$lock" 2>/dev/null && continue
	tries=$((tries + 1))
	[ "$tries" -gt 10 ] && exit 0
	sleep 0.1 2>/dev/null || { sleep 1; tries=10; }
done
trap 'rmdir "$lock" 2>/dev/null' EXIT
trap 'exit 0' HUP INT TERM
[ -f "$dir/announced.tsv" ] || : > "$dir/announced.tsv" 2>/dev/null || exit 0
tmp="$dir/announced.tsv.$$"
note="$dir/note.$$"
ZING_HOOK=$hook LC_ALL=C awk -v out="$tmp" -v note="$note" -v plain="${ZING_PLAIN:-}" -v told_file="$dir/announced.tsv" \
	-f "$here/zing-items.awk" -f "$here/zing-break.awk" "$dir/announced.tsv" "$dir/new.tsv" 2>/dev/null
[ -f "$tmp" ] && mv "$tmp" "$dir/announced.tsv" 2>/dev/null
if [ -s "$note" ]; then
	notify "$(head -n 1 "$note")" "$(tail -n +2 "$note")"
fi
rm -f "$tmp" "$note"
exit 0
