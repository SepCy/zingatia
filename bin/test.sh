#!/bin/sh
# Tests the bin/zing launcher in a temporary copy of the repo layout.
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$root"' EXIT
failed=0

repo=$root/repo
mkdir -p "$repo/bin" "$repo/.bin" "$repo/.cache/mod" "$repo/cmd/zing" "$root/home/.local/bin" "$root/elsewhere"
cp "$here/zing" "$repo/bin/zing"
printf 'module x\n' > "$repo/go.mod"
printf 'package main\n' > "$repo/cmd/zing/main.go"
touch -t 202601010000 "$repo/go.mod" "$repo/cmd/zing/main.go"
ln -s "$repo/bin/zing" "$root/home/.local/bin/zing"
ln -s ../home/.local/bin/zing "$root/elsewhere/zing"

fake() {
	printf '#!/bin/sh\nprintf "%%s|" "$ZINGATIA_DB" "$ZINGATIA_RULES" "$FROM_ENV" "$@"\n' > "$repo/.bin/zing"
	chmod +x "$repo/.bin/zing"
}

run() {
	(cd "$root/elsewhere" && unset ZINGATIA_DB ZINGATIA_RULES FROM_ENV && env "$@" 2>&1)
}

check() {
	if [ "$2" = "$3" ]; then
		printf 'ok   %s\n' "$1"
	else
		printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$1" "$3" "$2"
		failed=1
	fi
}

missing="zing: the program is missing or old. Run make install in $repo."

check "missing binary says to run make install" "$(run "$root/home/.local/bin/zing")" "$missing"
run "$root/home/.local/bin/zing" > /dev/null
check "missing binary exits with an error" "$?" 1

fake
check "a symlink finds the repo and the default database" "$(run "$root/home/.local/bin/zing" list "a b")" \
	"$repo/.data/zingatia.db|||list|a b|"
check "a relative chain of symlinks finds the repo" "$(run ./zing)" "$repo/.data/zingatia.db|||"
check "ZINGATIA_DB from the caller wins" "$(run ZINGATIA_DB=/x/y.db "$root/home/.local/bin/zing")" "/x/y.db|||"

printf 'FROM_ENV="hello world"\nZINGATIA_DB=/src/.data/zingatia.db\nZINGATIA_RULES=rules.yaml\n' > "$repo/.env"
check ".env sets variables, but not ZINGATIA_DB, and a relative rules path starts at the repo" \
	"$(run "$root/home/.local/bin/zing")" "$repo/.data/zingatia.db|$repo/rules.yaml|hello world|"
printf 'ZINGATIA_RULES=/etc/rules.yaml\n' > "$repo/.env"
check "an absolute rules path stays the same" "$(run "$root/home/.local/bin/zing")" \
	"$repo/.data/zingatia.db|/etc/rules.yaml||"
rm "$repo/.env"

printf 'package x\n' > "$repo/.cache/mod/new.go"
check "Go files in hidden folders do not make the binary old" "$(run "$root/home/.local/bin/zing")" \
	"$repo/.data/zingatia.db|||"

touch "$repo/cmd/zing/main.go"
touch -t 202601010000 "$repo/.bin/zing"
check "a newer Go file says to run make install" "$(run "$root/home/.local/bin/zing")" "$missing"

fake
touch "$repo/go.mod"
touch -t 202601010000 "$repo/.bin/zing" "$repo/cmd/zing/main.go"
check "a newer go.mod says to run make install" "$(run "$root/home/.local/bin/zing")" "$missing"

exit $failed
