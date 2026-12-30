#!/bin/sh
# Tests that make creates the cache folder before Docker can create it as root.
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$root"' EXIT
failed=0
# make test runs this script, and its flags must not change the make below.
unset GIT_DIR GIT_INDEX_FILE GIT_WORK_TREE MAKEFLAGS MAKELEVEL MFLAGS

check() {
	if [ "$2" = "$3" ]; then
		printf 'ok   %s\n' "$1"
	else
		printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$1" "$3" "$2"
		failed=1
	fi
}

repo=$root/repo
mkdir -p "$repo/.bin" "$root/fake"
cp "$here/../Makefile" "$repo/"
git init --quiet --initial-branch=main "$repo"
git -C "$repo" -c user.email=ana@example.org -c user.name=Ana commit --quiet --allow-empty --no-gpg-sign --message one
git -C "$repo" worktree add --quiet "$repo/.worktrees/two" 2>/dev/null
cp "$here/../Makefile" "$repo/.worktrees/two/"
# The real docker makes a missing folder as root, so the fake one tells if the folder was there.
cat > "$root/fake/docker" <<'FAKE'
#!/bin/sh
[ -d "$ZCACHE" ] && echo "found $ZCACHE" >> "$LOG" || echo "missing $ZCACHE" >> "$LOG"
FAKE
chmod +x "$root/fake/docker"

# first_docker <folder> <target>: what the first docker command of the target sees.
first_docker() {
	rm -rf "$repo/.cache" "$root/log"
	(cd "$1" && LOG="$root/log" PATH="$root/fake:$PATH" make "$2" > /dev/null 2>&1)
	head -n 1 "$root/log"
}

for target in fmt install lint release shell test tidy up vuln zing; do
	check "make $target makes .cache first" "$(first_docker "$repo" "$target")" "found $repo/.cache"
done
check "a worktree uses the cache of the main checkout" "$(first_docker "$repo/.worktrees/two" lint)" "found $repo/.cache"
rm -rf "$repo/.cache"
(cd "$repo" && make help > /dev/null)
check "make help makes no folder" "$([ -e "$repo/.cache" ] && echo yes || echo no)" no

exit $failed
