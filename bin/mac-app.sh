#!/bin/sh
# Puts a zing-app for macOS into Zingatia.app. It also runs on Linux. The app has no signature from Apple.
set -eu
[ $# -eq 3 ] || { echo 'mac-app: give the program, the version and the folder for Zingatia.app.' >&2; exit 1; }
program=$1
# Apple accepts only numbers and points here, so 0.3.0-beta.1 becomes 0.3.0.
version=${2%%-*}
case $version in
'' | *[!0-9.]*) printf 'mac-app: the version "%s" is not correct.\n' "$2" >&2; exit 1 ;;
esac
app=$3/Zingatia.app
from=$(cd "$(dirname "$0")/../cmd/zing-app/macos" && pwd)

[ ! -e "$app" ] || { printf 'mac-app: %s exists. Remove it first.\n' "$app" >&2; exit 1; }
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
sed "s/@VERSION@/$version/" "$from/Info.plist" > "$app/Contents/Info.plist"
cp "$from/icon.icns" "$app/Contents/Resources/icon.icns"
cp "$program" "$app/Contents/MacOS/zing-app"
chmod 755 "$app/Contents/MacOS/zing-app"
