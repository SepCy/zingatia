# The tests that every shell add-on must pass. bash/test.sh and zsh/test.sh source this file.
# They set root and failed, and typed, which runs its arguments as lines in an interactive shell.

check() {
	local name=$1 want=$2 got
	shift 2
	typed "$@" > /dev/null
	got=$(tr '\n' ' ' 2>/dev/null < "$root/data/break")
	got=${got% }
	got=${got:-no}
	if [ "$got" = "$want" ]; then
		printf 'ok   %s\n' "$name"
	else
		printf 'FAIL %s\n  want a break: %s, got: %s\n' "$name" "$want" "$got"
		failed=1
	fi
}

check "a commit" commit 'git commit -m "Fix it"'
check "a commit after other commands" commit 'cd / && git add . && git commit'
check "a commit in another folder" commit 'git -C /tmp commit -m x'
check "a push" push 'git push'
check "a push with a variable" push 'GIT_TRACE=0 git push origin main'
check "go test" test 'go test ./...'
check "make test" test 'make lint test'
check "npm run test:unit" test 'npm run test:unit'
check "pytest" test 'pytest -q'
check "uv run pytest" test 'uv run pytest'
check "failed tests" test 'code=1' 'go test ./...'
check "the same command two times" "test test" 'go test' 'rm "$ZING_DATA/break"' 'go test' 'go test'
check "tests, a commit and a push in one line" "test commit push" 'go test && git commit -m x && git push'
check "a shell that protects files" push 'set -o noclobber' 'git push'
check "a failed push" no 'code=1' 'git push'
check "stopped tests" no 'code=130' 'go test ./...'
check "another git command" no 'git status'
check "a log about commits" no 'git log --grep commit'
check "a word that contains test" no 'make latest'
check "a text about tests" no 'echo go test'
check "an empty line after a push" no 'git push' 'rm "$ZING_DATA/break"' '' ''

out=$(typed 'code=7' 'git push' 'echo "status $? prompt $seen"')
if [ "$out" = "status 7 prompt 7" ]; then
	printf 'ok   the exit status and the old prompt hook stay\n'
else
	printf 'FAIL the exit status and the old prompt hook stay\n  got: %s\n' "$out"
	failed=1
fi
