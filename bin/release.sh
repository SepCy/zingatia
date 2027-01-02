#!/bin/sh
# Builds one archive for each platform, and SHA256SUMS, into dist/. make release runs it in Docker.
set -eu
umask 022
[ $# -ge 2 ] || { echo 'release: give a version and the platforms, for example 0.1.0 linux/amd64.' >&2; exit 1; }
version=$1
shift
case $version in
'' | *[!0-9A-Za-z.+-]*) printf 'release: the version "%s" is not correct.\n' "$version" >&2; exit 1 ;;
esac

rm -rf dist
mkdir dist
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for platform; do
	os=${platform%/*}
	arch=${platform#*/}
	name=zingatia_${version}_${os}_${arch}
	dir=$work/$name
	mkdir -p "$dir/docs" "$dir/integrations/bash" "$dir/integrations/claude-code" "$dir/integrations/opencode" "$dir/integrations/zsh"
	# The version comes from the linker flag, and a worktree in Docker has no git data to stamp.
	CGO_ENABLED=0 GOARCH=$arch GOOS=$os go build -trimpath -buildvcs=false \
		-ldflags "-s -w -X main.version=$version" -o "$dir/" ./cmd/zing ./cmd/zingd
	CGO_ENABLED=0 GOARCH=$arch GOOS=$os go build -trimpath -buildvcs=false -tags purego,production \
		-ldflags "-s -w -X main.version=$version" -o "$dir/" ./cmd/zing-app
	if [ "$os" = darwin ]; then
		sh bin/mac-app.sh "$dir/zing-app" "$version" "$dir"
		rm "$dir/zing-app"
	fi
	cp -R CHANGELOG.md README.md install.sh assets "$dir/"
	rm "$dir/assets/assets.go"
	cp .env.example "$dir/env.example"
	cp docs/*.md "$dir/docs/"
	for file in LICENSE* NOTICE*; do
		[ ! -e "$file" ] || cp "$file" "$dir/"
	done
	sh bin/third-party-licenses.sh "$dir/THIRD_PARTY_LICENSES" "$platform"
	cp integrations/break-patterns.sh integrations/zing-data.sh "$dir/integrations/"
	cp integrations/bash/zing.bash "$dir/integrations/bash/"
	cp integrations/zsh/zing.zsh "$dir/integrations/zsh/"
	cp -R integrations/claude-code/README.md integrations/claude-code/skills integrations/claude-code/zing-* "$dir/integrations/claude-code/"
	cp integrations/opencode/README.md integrations/opencode/tui.tsx "$dir/integrations/opencode/"
	tar -C "$work" --sort=name --mtime="@${SOURCE_DATE_EPOCH:-0}" --owner=0 --group=0 --numeric-owner \
		--mode='u+rwX,go+rX,go-w' -cf "$work/$name.tar" "$name"
	gzip -n -9 < "$work/$name.tar" > "dist/$name.tar.gz"
done
# The install guide downloads the script from the release.
cp install.sh dist/
cd dist
sha256sum -- *.tar.gz > SHA256SUMS
cat SHA256SUMS
