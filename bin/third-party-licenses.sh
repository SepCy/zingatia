#!/bin/sh
# Writes the licences of Go and of each module that is linked into zing, zingd and zing-app to one file.
# It needs Go, so run it in the Go container:
#   docker compose run --rm dev sh bin/third-party-licenses.sh THIRD_PARTY_LICENSES linux/amd64
set -eu
export CGO_ENABLED=0 LC_ALL=C

fail() {
	printf 'third-party-licenses: %s\n' "$1" >&2
	exit 1
}

[ $# -ge 2 ] || fail 'give the output file and the platforms, for example linux/amd64.'
out=$1
shift
tab=$(printf '\t')
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

licences() {
	find "$1" -maxdepth 1 -type f \( -iname 'copying*' -o -iname 'licen[cs]e*' -o -iname 'notice*' -o -iname 'patents*' \) | sort
}

show() {
	printf '\n----- %s -----\n\n' "$1"
	cat "$2"
}

for platform; do
	# A pipe would hide an error of go list.
	GOARCH=${platform#*/} GOOS=${platform%/*} go list -deps -f \
		'{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{"\t"}}{{.Dir}}{{"\t"}}{{$.Dir}}{{end}}{{end}}' \
		./cmd/zing ./cmd/zingd >> "$tmp/packages"
	[ "${platform%/*}" != linux ] || GOARCH=${platform#*/} GOOS=linux go list -tags purego,production -deps -f \
		'{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{"\t"}}{{.Dir}}{{"\t"}}{{$.Dir}}{{end}}{{end}}' \
		./cmd/zing-app >> "$tmp/packages"
done
sort -u "$tmp/packages" > "$tmp/sorted"
cut -f 1,2 "$tmp/sorted" | uniq > "$tmp/modules"

{
	printf 'zing, zingd and zing-app contain Go and the modules below. Each part has its own licence.\n'
	goroot=$(go env GOROOT)
	for file in $(licences "$goroot"); do
		show "$(go env GOVERSION), the Go standard library: ${file##*/}" "$file"
	done
	while IFS=$tab read -r module dir; do
		licences "$dir" > "$tmp/files"
		[ -s "$tmp/files" ] || fail "$module has no licence file."
		# A package can have its own licence, for example code from a different project.
		awk -F '\t' -v dir="$dir" '$2 == dir { print $3 }' "$tmp/sorted" | while read -r package; do
			while [ "$package" != "$dir" ]; do
				licences "$package"
				package=$(dirname "$package")
			done
		done | sort -u >> "$tmp/files"
		while read -r file; do
			show "$module: ${file#"$dir"/}" "$file"
		done < "$tmp/files"
	done < "$tmp/modules"
} > "$tmp/out"
cp "$tmp/out" "$out"
