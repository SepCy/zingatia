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

picture() {
	try "picture $1" screencapture -x "$out/$1.png"
}

mkdir -p "$HOME/.local/bin" "$out"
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
osascript -e 'tell application "Zingatia" to quit' || true
sleep 5
if runs; then quit=1; else quit=0; fi
check 'the app stops' "$quit"
pkill -x zing-app || true
cat "$out/app.log" || true
exit $failed
