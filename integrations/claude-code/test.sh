#!/bin/sh
# Tests zing-break.sh and zing-badge.sh with temporary data folders.
here=$(cd "$(dirname "$0")" && pwd)
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
failed=0
n=0

stop='{"session_id":"s","hook_event_name":"Stop","stop_hook_active":false}'
commit='{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"make lint test && git commit -m \"Add x\""},"tool_response":{"stdout":"ok"}}'
push='{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"git -C ../repo push origin main"}}'
ls_cmd='{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"ls -la"},"tool_response":{"stdout":"git commit"}}'
log_cmd='{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"git log --grep commit"}}'

fresh() {
	n=$((n + 1))
	dir="$root/$n"
	mkdir "$dir"
	: > "$dir/status.txt"
}

item() {
	printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$@" >> "$dir/new.tsv"
}

urgent_item() {
	printf '%s\t%s\t%s\t%s\t%s\t%s\n' urgent "$@" >> "$dir/urgent.tsv"
}

# Tests never show a real notification: the hook calls this recorder in place of gdbus.
cat > "$root/notify" <<'REC'
#!/bin/sh
printf '%s|%s\n' "$1" "$2" >> "$ZING_DATA/notified"
REC
chmod +x "$root/notify"
export ZING_NOTIFY="$root/notify"

notified() {
	cat "$dir/notified" 2>/dev/null
}

hook() {
	printf '%s' "$1" | ZING_DATA=$dir sh "$here/zing-break.sh"
}

badge() {
	ZING_DATA=$dir sh "$here/zing-badge.sh"
}

check() {
	if [ "$2" = "$3" ]; then
		printf 'ok   %s\n' "$1"
	else
		printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$1" "$3" "$2"
		failed=1
	fi
}

valid_json() {
	if command -v python3 >/dev/null; then
		printf '%s' "$1" | python3 -c 'import json, sys; print(json.load(sys.stdin)["systemMessage"])' 2>&1
	else
		printf '%s' "$1"
	fi
}

fresh
item for_you telegram:1 telegram "Mira" 2026-12-18T08:00:00Z "Mira: a secret"
item for_you telegram:2 telegram "Juma" 2026-12-18T08:00:00Z "Juma: a secret"
item urgent sentry:API-2 sentry shop 2026-12-18T08:00:00Z "TimeoutError"
plain=$(printf '{}' | ZING_PLAIN=1 ZING_DATA=$dir sh "$here/zing-break.sh")
check "the plain text has only counts and tools" "$(valid_json "$plain")" "zing: 1 urgent, 2 new for you (Telegram, Sentry)."
check "the plain notification has no text of a person" "$(notified)" "zing: 1 urgent, 2 new for you (Telegram, Sentry).|"
check "the plain text comes once" "$(printf '{}' | ZING_PLAIN=1 ZING_DATA=$dir sh "$here/zing-break.sh")" ""

fresh
check "missing new.tsv prints nothing" "$(hook "$stop")" ""
check "missing new.tsv makes no file" "$(ls "$dir")" "status.txt"
check "missing new.tsv gives no badge" "$(badge)" ""

fresh
: > "$dir/new.tsv"
check "empty new.tsv prints nothing" "$(hook "$stop")" ""
check "empty new.tsv gives no badge" "$(badge)" ""

fresh
item for_you telegram:42 telegram Mira 2026-12-18T09:00:00Z "Mira: 2 unread"
item for_you gitlab:acme/app#1234 gitlab acme/app 2026-12-18T08:00:00Z "Fix search"
check "Stop announces new items" "$(hook "$stop")" \
	'{"systemMessage": "zing: 2 new for you. Telegram Mira: 2 unread. GitLab #1234: Fix search."}'
check "Stop shows a desktop notification" "$(notified)" \
	"$(printf 'zing: 2 new for you|Telegram Mira: 2 unread.\nGitLab #1234: Fix search.')"
check "Stop announces each item once" "$(hook "$stop")" ""
check "nothing new gives no second notification" "$(notified | wc -l | tr -d ' ')" 2
check "badge names the first two items" "$(badge)" "✉ Mira · #1234 "

sed 's/2026-12-18T09:00:00Z/2026-12-18T09:05:00Z/' "$dir/new.tsv" > "$dir/x" && mv "$dir/x" "$dir/new.tsv"
check "changed updated announces again" "$(hook "$stop")" \
	'{"systemMessage": "zing: 1 new for you. Telegram Mira: 2 unread."}'

: > "$dir/new.tsv"
hook "$stop" > /dev/null
check "announced.tsv keeps only items in new.tsv" "$(cat "$dir/announced.tsv")" ""

fresh
item for_you gitlab:acme/app#1 gitlab acme/app 2026-12-18T08:00:00Z "One"
check "PostToolUse with ls prints nothing" "$(hook "$ls_cmd")" ""
check "PostToolUse with git log prints nothing" "$(hook "$log_cmd")" ""
check "PostToolUse with ls keeps the item for later" "$(cat "$dir/announced.tsv")" ""
check "PostToolUse with git commit announces" "$(hook "$commit")" \
	'{"systemMessage": "zing: 1 new for you. GitLab #1: One."}'
item for_you gitlab:acme/app#2 gitlab acme/app 2026-12-18T08:00:00Z "Two"
check "PostToolUse with git -C push announces" "$(hook "$push")" \
	'{"systemMessage": "zing: 1 new for you. GitLab #2: Two."}'

fresh
item urgent sentry:API-1F sentry api 2026-12-18T10:00:00Z "$(printf 'Key "user" in C:\\tmp\033[2J end\001')"
out=$(hook "$stop")
check "title with quotes, backslash and control characters gives valid JSON" "$(valid_json "$out")" \
	"$(printf 'zing: 1 urgent. ⚑ Sentry API-1F: Key "user" in C:\\tmp [2J end .')"

fresh
for i in 1 2 3 4 5 6 7; do
	item for_you "gitlab:acme/app#$i" gitlab acme/app 2026-12-18T08:00:00Z "Issue $i"
done
item urgent sentry:API-2 sentry api 2026-12-18T10:00:00Z "Crash"
out=$(hook "$stop")
check "urgent first, at most 5 items, then the rest as a count" "$(valid_json "$out")" \
	"$(printf 'zing: 1 urgent, 7 new for you.\n⚑ Sentry API-2: Crash. GitLab #1: Issue 1. GitLab #2: Issue 2. GitLab #3: Issue 3. GitLab #4: Issue 4. And 3 more.')"
urgent_item sentry:API-2 sentry api 2026-12-18T10:00:00Z "Crash"
check "badge names the urgent items in apricot, then the new items for you" "$(badge)" \
	"$(printf '\033[1;38;2;36;55;61;48;2;217;154;91m ⚑ API-2 \033[0m ✉ #1 · #2 +5 ')"

fresh
urgent_item telegram:-100 telegram "Nordwind Coffee Roasters" 2026-12-15T10:00:00Z "Nordwind Coffee Roasters: 1 unread"
urgent_item telegram:7 telegram Mira 2026-12-18T10:00:00Z "Mira: 2 unread"
urgent_item telegram:8 telegram Ana 2026-12-18T10:00:00Z "Ana: 1 unread"
check "badge names seen urgent items, with no new.tsv" "$(badge)" \
	"$(printf '\033[1;38;2;36;55;61;48;2;217;154;91m ⚑ Nordwind Coffee Roas… · Mira +1 \033[0m ')"

fresh
item for_you jmap:9 jmap inbox 2026-12-18T08:00:00Z "aПривет, это очень длинная тема письма"
out=$(hook "$stop")
check "a long title is cut on a character boundary" "$(valid_json "$out")" \
	"zing: 1 new for you. Mail: aПривет, это очень дли…."

fresh
item for_you gitlab:acme/app#1 gitlab acme/app 2026-12-18T08:00:00Z "One"
urgent_item sentry:API-2 sentry api 2026-12-18T10:00:00Z "Crash"
rm "$dir/status.txt"
check "badge prints nothing when status.txt is missing" "$(badge)" ""
touch -d '3 minutes ago' "$dir/status.txt"
check "badge prints nothing when status.txt is older than 2 minutes" "$(badge)" ""
touch -d '90 seconds ago' "$dir/status.txt"
check "badge shows items when status.txt is recent" "$(badge)" \
	"$(printf '\033[1;38;2;36;55;61;48;2;217;154;91m ⚑ API-2 \033[0m ✉ #1 ')"

fresh
item for_you gitlab:acme/app#1 gitlab acme/app 2026-12-18T08:00:00Z "One"
mkdir "$dir/announced.lock"
start=$(date +%s%N)
check "busy lock prints nothing" "$(hook "$stop")" ""
ms=$(( ($(date +%s%N) - start) / 1000000 ))
check "busy lock gives up in about 1 s" "$([ "$ms" -lt 2000 ] && echo yes || echo "no, $ms ms")" yes
check "busy lock keeps the item for later" "$(cat "$dir/announced.tsv" 2>/dev/null)" ""
touch -d '3 minutes ago' "$dir/announced.lock"
check "stale lock is removed and the item is announced" "$(hook "$stop")" \
	'{"systemMessage": "zing: 1 new for you. GitLab #1: One."}'
check "hook removes its lock" "$([ -d "$dir/announced.lock" ] && echo yes || echo no)" no

fresh
item for_you gitlab:acme/app#1 gitlab acme/app 2026-12-18T08:00:00Z "One"
for i in 1 2 3 4 5 6 7 8; do
	hook "$stop" > "$dir/out.$i" &
done
wait
check "eight hooks at the same time announce an item once in total" "$(cat "$dir"/out.* | grep -c systemMessage)" 1

fresh
item for_you gitlab:acme/app#1 gitlab acme/app 2026-12-18T08:00:00Z "One"
start=$(date +%s%N)
for i in 1 2 3 4 5 6 7 8 9 10; do badge > /dev/null; done
ms=$(( ($(date +%s%N) - start) / 10000000 ))
check "badge runs in less than 20 ms" "$([ "$ms" -lt 20 ] && echo yes || echo "no, $ms ms")" yes

fresh
item urgent telegram:9 telegram Ana 2026-12-18T09:00:00Z "Ana: <b>hi</b> & bye"
hook "$stop" > /dev/null
check "notification escapes markup and marks urgent items" "$(notified)" \
	"zing: 1 urgent|⚑ Telegram Ana: &lt;b&gt;hi&lt;/b&gt; &amp; bye."

fresh
mkdir "$root/mac"
cat > "$root/mac/osascript" <<'REC'
#!/bin/sh
shift 6
printf '%s|' "$@" > "$ZING_DATA/notified"
REC
chmod +x "$root/mac/osascript"
item urgent telegram:9 telegram Ana 2026-12-18T09:00:00Z "Ana: <b>hi</b> & \"bye\""
printf '%s' "$stop" | ZING_NOTIFY='' PATH="$root/mac:$PATH" ZING_DATA=$dir sh "$here/zing-break.sh" > /dev/null
check "macOS gets the notification from osascript, without markup" "$(notified)" \
	'Zingatia|zing: 1 urgent|⚑ Telegram Ana: <b>hi</b> & "bye".|'

exit $failed
