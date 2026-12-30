#!/bin/sh
# Tests public-export.sh on a temporary repo with a private history.
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$root"' EXIT
failed=0
unset GIT_AUTHOR_EMAIL GIT_AUTHOR_NAME GIT_COMMITTER_EMAIL GIT_COMMITTER_NAME GIT_DIR GIT_INDEX_FILE GIT_WORK_TREE
export GIT_CONFIG_NOSYSTEM=1 HOME="$root/home" TZ=Asia/Tokyo XDG_CONFIG_HOME="$root/home/.config"

check() {
	if [ "$2" = "$3" ]; then
		printf 'ok   %s\n' "$1"
	else
		printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$1" "$3" "$2"
		failed=1
	fi
}

export_to() {
	sh "$root/repo/bin/public-export.sh" "$@" 2>&1
}

# These settings of the user must not change the new repo.
mkdir -p "$HOME" "$root/hooks" "$root/repo/bin"
printf '#!/bin/sh\ntouch "%s/hook-ran"\n' "$root" > "$root/hooks/pre-commit"
chmod +x "$root/hooks/pre-commit"
printf '*.log\n' > "$root/ignore"
git config --global core.excludesFile "$root/ignore"
git config --global user.email private@example.com
git config --global user.name Private

cp "$here/public-export.sh" "$root/repo/bin/"
printf 'old secret\n' > "$root/repo/a.txt"
printf '.env\n' > "$root/repo/.gitignore"
git init --quiet --initial-branch=main "$root/repo"
git -C "$root/repo" add .
git -C "$root/repo" commit --quiet --message 'private one'
printf 'public\n' > "$root/repo/a.txt"
printf 'tracked\n' > "$root/repo/b.log"
git -C "$root/repo" add --force .
git -C "$root/repo" commit --quiet --message 'private two'
git -C "$root/repo" remote add origin https://example.com/private.git
printf 'TOKEN=secret\n' > "$root/repo/.env"
git config --global commit.gpgSign true
git config --global core.hooksPath "$root/hooks"

new="$root/new folder"
out=$(export_to "$new" 'Ana Public' ana@example.org)
check "the export works" "$?" 0
check "the output names the folder" "$(printf '%s\n' "$out" | head -n 1)" "The new repo is in $new. It has one commit and no remote."
check "one commit" "$(git -C "$new" rev-list --all --count)" 1
check "the author and the committer are the arguments, in UTC" \
	"$(git -C "$new" log -1 --date=format:%z --format='%an %ae %ad %cn %ce %cd')" \
	'Ana Public ana@example.org +0000 Ana Public ana@example.org +0000'
check "the same files as the commit" "$(git -C "$new" rev-parse 'HEAD^{tree}')" "$(git -C "$root/repo" rev-parse 'HEAD^{tree}')"
check "a file that git ignores stays out" "$([ -e "$new/.env" ] && echo yes || echo no)" no
check "no remote" "$(git -C "$new" remote)" ''
check "no hook of the user runs" "$([ -e "$root/hook-ran" ] && echo yes || echo no)" no
check "the next commit uses the public email" "$(git -C "$new" config user.email)" ana@example.org
check "no private text in the new git folder" "$(grep -rl -e private@example.com -e private.git "$new/.git")" ''
check "the new repo does not have the old commit" \
	"$(git -C "$new" cat-file -e "$(git -C "$root/repo" rev-parse HEAD)" 2>/dev/null && echo yes || echo no)" no

check "a folder that is not empty" "$(export_to "$new" Ana ana@example.org)" "public-export: $new is not empty."
check "the old export does not change" "$(git -C "$new" rev-list --all --count)" 1
touch "$root/file"
check "a file in place of the folder" "$(export_to "$root/file" Ana ana@example.org)" "public-export: $root/file is not a folder."
usage='public-export: give three arguments: the new folder, the author name and the author email.'
check "no author" "$(export_to "$root/x")" "$usage"
check "no email" "$(export_to "$root/x" Ana)" "$usage"
check "an empty name" "$(export_to "$root/x" '' ana@example.org)" 'public-export: the author name is empty text.'
check "a wrong email" "$(export_to "$root/x" Ana ana)" 'public-export: the author email is not correct.'

changes='public-export: this repo has changes without a commit. Commit them first.'
touch "$root/repo/new.txt"
check "a new file without a commit" "$(export_to "$root/x" Ana ana@example.org)" "$changes"
rm "$root/repo/new.txt"
printf 'changed\n' > "$root/repo/a.txt"
check "a change without a commit" "$(export_to "$root/x" Ana ana@example.org)" "$changes"
git -C "$root/repo" add a.txt
check "a staged change" "$(export_to "$root/x" Ana ana@example.org)" "$changes"
check "a refused export makes no folder" "$([ -e "$root/x" ] && echo yes || echo no)" no

exit $failed
