#!/bin/sh
# Makes a new git repo with one commit from the tracked files of the current commit, so the history
# and the email addresses of this repo stay private. It adds no remote and it never pushes.
set -eu

fail() {
	printf 'public-export: %s\n' "$1" >&2
	exit 1
}

[ $# -eq 3 ] || fail 'give three arguments: the new folder, the author name and the author email.'
target=$1
name=$2
email=$3
[ -n "$target" ] || fail 'the folder is empty text.'
[ -n "$name" ] || fail 'the author name is empty text.'
case $email in
*' '* | '' | @* | *@) fail 'the author email is not correct.' ;;
*@*) ;;
*) fail 'the author email is not correct.' ;;
esac

# A git hook sets these variables, and then git would write to the private repo.
unset GIT_COMMON_DIR GIT_DIR GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_WORK_TREE
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)

changes=$(git -C "$repo" status --porcelain)
[ -z "$changes" ] || fail 'this repo has changes without a commit. Commit them first.'
if [ -e "$target" ] || [ -L "$target" ]; then
	[ -d "$target" ] || fail "$target is not a folder."
	[ -z "$(ls -A "$target")" ] || fail "$target is not empty."
fi

mkdir -p "$target"
target=$(cd "$target" && pwd -P)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git -C "$repo" archive --output="$tmp/files.tar" HEAD
tar -xf "$tmp/files.tar" -C "$target"

# The git settings of the user can add hooks, a signature or a different email.
git init --quiet --template= --initial-branch=main "$target"
git -C "$target" config core.autocrlf false
git -C "$target" config user.email "$email"
git -C "$target" config user.name "$name"
git -C "$target" add --all --force
# The time zone of the author is private too, so the commit uses UTC.
TZ=UTC0 GIT_AUTHOR_DATE= GIT_COMMITTER_DATE= \
	GIT_AUTHOR_EMAIL=$email GIT_AUTHOR_NAME=$name GIT_COMMITTER_EMAIL=$email GIT_COMMITTER_NAME=$name \
	git -C "$target" -c core.hooksPath=/dev/null commit --quiet --no-gpg-sign --message 'First public version of Zingatia'

[ "$(git -C "$target" rev-parse 'HEAD^{tree}')" = "$(git -C "$repo" rev-parse 'HEAD^{tree}')" ] ||
	fail "the files in $target are not the same as the files of the commit. Do not publish them."
printf 'The new repo is in %s. It has one commit and no remote.\n' "$target"
printf 'Read its files before you publish it.\n'
