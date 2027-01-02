#!/bin/sh
# Tests the pages of the desktop app in a headless Chrome of the host, and in WebKitGTK when Python has it, with the example data of internal/app/testdata/bridge.js.
# Usage: sh bin/page-test.sh [folder for the pictures]
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
out=${1:-}
chrome=$(command -v google-chrome || command -v chromium || command -v chrome) || { echo 'page-test: install Chrome or Chromium.' >&2; exit 1; }
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
cp -R "$here/internal/app/page/." "$root/"
cp "$here/internal/app/testdata/bridge.js" "$here/internal/app/testdata/check.js" "$root/"
for page in index tray; do
	sed 's#</head>#<script type="module" src="check.js"></script></head>#' "$root/$page.html" > "$root/$page.tmp"
	mv "$root/$page.tmp" "$root/$page.html"
done

run() {
	name=$1 page=$2 size=$3
	"$chrome" --headless=new --disable-gpu --hide-scrollbars --allow-file-access-from-files --user-data-dir="$root/profile-$name" \
		--virtual-time-budget=4000 --window-size="$size" --dump-dom "file://$root/$page" 2>/dev/null |
		sed -n 's/.*<pre id="result"[^>]*>\(.*\)<\/pre>.*/\1/p' > "$root/$name.txt"
	[ -z "$out" ] || "$chrome" --headless=new --disable-gpu --hide-scrollbars --allow-file-access-from-files --user-data-dir="$root/shot-$name" \
		--virtual-time-budget=4000 --window-size="$size" --screenshot="$out/$name.png" "file://$root/$page" 2>/dev/null
}

tests='calendar|index.html?check=calendar|1360,860
calnarrow|index.html?check=task|700,860
task|index.html?check=task|1360,860
agent|index.html?check=agent&agent|1360,860
agentnarrow|index.html?check=agent&agent|700,860
hours|index.html?check=hours|1360,860
hoursnarrow|index.html?check=hours|700,860
sunday|index.html?check=sunday&sunday|1360,860
pulledge|index.html?check=pulledge|1360,860
monday|index.html?check=monday&monday|1360,860
mondaynarrow|index.html?check=monday&monday|700,860
labels|index.html?check=labels|1360,860
switcher|index.html?check=switcher|1360,860
longwindow|index.html?check=longwindow&many|800,860
move|index.html?check=move|1360,860
movenarrow|index.html?check=move|700,860
nomove|index.html?check=nomove&fail|1360,860
past|index.html?check=past|1360,860
goals|index.html?check=goals|1360,860
goalsfirst|index.html?check=goalsfirst&fail|1360,860
calempty|index.html?check=calempty&empty|1360,860
dashboard|index.html?check=dashboard|1360,860
digest|index.html?check=digest&digest|1360,860
digestnarrow|index.html?check=digest&digest|700,860
digeststart|index.html?check=digeststart&digest#digest|1360,860
idle|index.html?check=idle&stopped|1360,860
idlenarrow|index.html?check=idle&stopped|700,860
light|index.html?check=light|1360,860
narrow|index.html?check=dashboard|700,860
inbox|index.html?check=inbox|1360,860
quiet|index.html?check=quiet&auto|1360,860
quietnarrow|index.html?check=quiet&auto|700,860
quiettray|tray.html?check=quiettray&auto|420,540
group|index.html?check=group&group|1360,860
groupnarrow|index.html?check=group&group|700,860
grouplight|index.html?check=group&group&light|1360,860
actions|index.html?check=actions|1360,860
later|index.html?check=later|1360,860
laternarrow|index.html?check=later|700,860
latertray|tray.html?check=latertray|420,540
search|index.html?check=search|1360,860
fail|index.html?check=fail&fail|1360,860
empty|index.html?check=empty&empty|1360,860
waits|index.html?check=waits&waits|1360,860
rules|index.html?check=rules|1360,1300
rulesnarrow|index.html?check=rules|700,860
rulesfile|index.html?check=rulesfile&file|1360,860
rulesempty|index.html?check=empty&empty|1360,860
rule|index.html?check=rule|1360,860
projects|index.html?check=projects|1360,860
suggest|index.html?check=suggest&fail|700,860
names|index.html?check=names|1360,860
setup|index.html?check=setup&setup|1360,860
setupnarrow|index.html?check=setup&setup|700,860
setuptools|index.html?check=setuptools|1360,860
setuphome|index.html?check=setuphome&setup|1360,860
setuphomenarrow|index.html?check=setuphome&setup|700,860
setuprules|index.html?check=setuprules|1360,860
setup1narrow|index.html?check=setupshot&setup&at=1|700,860
setup1|index.html?check=setupshot&setup&at=1|1360,860
setup1a|index.html?check=setupshot&setup&at=1-telegram|1360,860
setup1b|index.html?check=setupshot&setup&at=1-sentry|1360,860
setup0|index.html?check=setupwelcome&setup|1360,860
setup2|index.html?check=setupshot&setup&at=2|1360,860
setup3|index.html?check=setupshot&setup&at=3|1360,860
setup4|index.html?check=setupshot&setup&at=4|1360,860
setuplight|index.html?check=setupshot&setup&at=4&light|1360,860
reports|index.html?check=reports|1360,1240
reportsnarrow|index.html?check=reports|700,860
reportsempty|index.html?check=reportsempty&empty|1360,860
reportslight|index.html?check=reportslight|1360,1000
file|index.html?check=file|1360,860
finding|index.html?check=finding|1360,860
findingcard|index.html?check=findingcard&finding|1360,860
tray|tray.html?check=tray|420,540
trayempty|tray.html?check=empty&empty|420,540'

# The app uses WebKitGTK on Linux, and it does not always draw a page as Chrome does. Broadway is a display that nobody sees.
webkit() {
	mkdir -m 700 "$root/display"
	export XDG_RUNTIME_DIR="$root/display"
	gtk4-broadwayd --unixsocket="$root/display/http" :1 >/dev/null 2>&1 &
	display=$!
	sleep 0.5
	printf '%s\n' "$tests" | BROADWAY_DISPLAY=:1 GDK_BACKEND=broadway python3 "$here/bin/webkit-test.py" "$root" 2>/dev/null
	code=$?
	kill "$display"
	return "$code"
}

engine=
if command -v gtk4-broadwayd >/dev/null && python3 -c 'import gi; gi.require_version("WebKit", "6.0")' 2>/dev/null; then
	(set +e; webkit > "$root/webkit.log") &
	engine=$!
else
	echo 'page-test: only Chrome tests the pages. For WebKit, install gtk4-broadwayd, and WebKitGTK 6.0 for Python.' >&2
fi
printf '%s\n' "$tests" | { n=0; while IFS='|' read -r name page size; do run "$name" "$page" "$size" & n=$((n + 1)); [ $((n % 12)) -ne 0 ] || wait; done; wait; }
failed=0
for name in $(printf '%s\n' "$tests" | cut -d'|' -f1); do
	result=$(cat "$root/$name.txt")
	[ "$result" = ok ] || failed=1
	printf '%-10s %s\n' "$name" "${result:-no result}"
done
if [ -n "$engine" ]; then
	wait "$engine" || failed=1
	sed 's/^/webkit /' "$root/webkit.log"
fi
exit $failed
