#!/bin/sh
# Starts the real desktop app on a Mac with example data, and takes pictures of it. Only for a test computer:
# it writes to the home folder of the user, so it stops when Zingatia has data there.
# Usage: sh bin/mac-test.sh <Zingatia.app> <folder with zing and zingd> <folder for the pictures>
set -eu
[ "$(uname -s)" = Darwin ] || { echo 'mac-test: this test needs macOS.' >&2; exit 1; }
[ $# -eq 3 ] || { echo 'mac-test: give Zingatia.app, the folder of zing and the folder for the pictures.' >&2; exit 1; }
app=$1 programs=$2 out=$3
[ ! -e "$HOME/.local/share/zingatia" ] || { echo 'mac-test: this user has data of Zingatia. Use a test computer.' >&2; exit 1; }
failed=0

check() {
	# GitHub shows a line with ::error:: on the public page of the run.
	if [ "$2" = 0 ]; then printf 'ok   %s\n' "$1"; else printf '::error::FAIL %s\n' "$1"; failed=1; fi
}

runs() {
	pgrep -x zing-app >/dev/null
}

# try <name> <command>: runs the command and reports its status.
try() {
	name=$1
	shift
	status=0
	"$@" || status=$?
	check "$name" "$status"
}

# popup <name>: clicks the icon in the menu bar. The small window must keep its size and be at the top of the screen.
popup() {
	box=$(osascript - 2>> "$out/popup.log" <<'SCRIPT'
tell application "System Events" to tell process "zing-app"
	set spot to missing value
	repeat with bar in menu bars
		repeat with entry in menu bar items of bar
			if subrole of entry is "AXMenuExtra" then set spot to {position of entry, size of entry}
		end repeat
	end repeat
	set {{x, y}, {w, h}} to spot
end tell
return ((x + w div 2) as text) & " " & ((y + h div 2) as text)
SCRIPT
	) || box=
	check "$1: the menu bar has the icon" "$([ -n "$box" ] && echo 0 || echo 1)"
	[ -n "$box" ] || return 0
	before=$("$out/../mac-click" windows | tr '\n' ';')
	try "$1: click" "$out/../mac-click" $box
	sleep 1
	soon=$("$out/../mac-click" windows | tr '\n' ';')
	sleep 2
	picture "$1"
	size=$("$out/../mac-click" windows | tr '\n' ';')
	# macOS makes the window of 420x540 one point smaller.
	case $size in *'419x539 top'* | *'420x540 top'*) small=0 ;; *) small=1 ;; esac
	check "$1: the small window is below the menu bar. Icon: $box. Before: $before After 1 s: $soon After 3 s: $size" "$small"
}

picture() {
	try "picture $1" screencapture -x "$out/$1.png"
}

mkdir -p "$HOME/.local/bin" "$out"
swiftc -o "$out/../mac-click" "$(dirname "$0")/mac-click.swift"
cp "$programs/zing" "$programs/zingd" "$HOME/.local/bin/"
"$HOME/.local/bin/zing" remind 'Send the invoice to the bakery' tomorrow
"$HOME/.local/bin/zing" remind 'Call Ana about the new oven' tomorrow

try 'Info.plist is correct' plutil -lint "$app/Contents/Info.plist"
try 'the signature is correct' codesign --verify --strict "$app"
# open starts the app as Finder does: with the short PATH, and with no terminal.
try 'the app starts' open --stdout "$out/app.log" --stderr "$out/app.log" "$app"
sleep 15
try 'the app runs after 15 seconds' runs
picture window
# A second start must not make a second app.
open -n "$app" --args --digest || true
sleep 5
try 'there is one app' test "$(pgrep -x zing-app | wc -l)" -eq 1
picture digest
popup popup
# A click on the icon closes the small window again, so the next test starts without it.
osascript -e 'tell application "Finder" to activate' || true
sleep 2
# macOS gave the small window a full screen of its own when another app was full screen.
open -a TextEdit "$0"
sleep 5
try 'TextEdit is full screen' osascript -e 'tell application "System Events" to tell process "TextEdit" to set value of attribute "AXFullScreen" of window 1 to true'
sleep 5
picture full
popup popup-full
osascript -e 'tell application "Zingatia" to quit' || true
sleep 5
if runs; then quit=1; else quit=0; fi
check 'the app stops' "$quit"
pkill -x zing-app || true
cat "$out/app.log" || true
exit $failed
