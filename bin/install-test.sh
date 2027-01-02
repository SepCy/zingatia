#!/bin/sh
# Tests install.sh with fake releases in a temporary folder and a temporary home.
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$root"' EXIT
failed=0

check() {
	if [ "$2" = "$3" ]; then
		printf 'ok   %s\n' "$1"
	else
		printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$1" "$3" "$2"
		failed=1
	fi
}

has() {
	case $2 in
	*"$3"*) printf 'ok   %s\n' "$1" ;;
	*) printf 'FAIL %s\n  want: ...%s...\n  got:  %s\n' "$1" "$3" "$2"; failed=1 ;;
	esac
}

# release <folder> <version>: makes archives whose programs print the version.
release() {
	mkdir -p "$root/site/$1"
	for platform in darwin_amd64 darwin_arm64 linux_amd64 linux_arm64; do
		name=zingatia_$2_$platform
		mkdir -p "$root/$name/integrations/bash"
		for program in zing zingd; do
			printf '#!/bin/sh\necho %s %s %s\n' "$program" "$2" "${platform#linux_}" > "$root/$name/$program"
		done
		case $platform$2 in
		linux*0.2.0)
			mkdir -p "$root/$name/assets"
			cp "$root/$name/zing" "$root/$name/zing-app"
			echo icon > "$root/$name/assets/icon.svg"
			;;
		darwin*0.2.0)
			mkdir -p "$root/$name/Zingatia.app/Contents"
			echo "$platform" > "$root/$name/Zingatia.app/Contents/Info.plist"
			;;
		esac
		echo "$2" > "$root/$name/integrations/bash/zing.bash"
		tar -C "$root" -czf "$root/site/$1/$name.tar.gz" "$name"
	done
	(cd "$root/site/$1" && sha256sum -- *.tar.gz > SHA256SUMS)
}

# fake_uname <system> <processor>
fake_uname() {
	mkdir -p "$root/fake"
	printf '#!/bin/sh\n[ "$1" = -s ] && echo %s || echo %s\n' "$1" "$2" > "$root/fake/uname"
	chmod +x "$root/fake/uname"
}

install() {
	env -u XDG_DATA_HOME -u ZINGATIA_VERSION HOME="$home" PATH="$root/fake:$PATH" \
		ZINGATIA_BASE_URL="file://$root/site" "$@" sh "$here/../install.sh" 2>&1
}

new_home() {
	home="$root/home $1"
	mkdir "$home"
}

release latest/download 0.2.0
release download/v0.1.0 0.1.0
fake_uname Linux x86_64

new_home 1
out=$(install A=)
check "the newest version runs" "$("$home/.local/bin/zing") $("$home/.local/bin/zingd")" "zing 0.2.0 amd64 zingd 0.2.0 amd64"
check "the integrations are in the data folder" "$(cat "$home/.local/share/zingatia/integrations/bash/zing.bash")" 0.2.0
check "only the user can read the data folder" "$(stat -c %a "$home/.local/share/zingatia")" 700
menu="$home/.local/share/applications/io.github.sepcy.zingatia.desktop"
has "the menu starts the app" "$(cat "$menu")" "Exec=\"$home/.local/bin/zing-app\""
check "the menu file has no indent" "$(head -1 "$menu")" "[Desktop Entry]"
check "the menu has an icon" "$(cat "$home/.local/share/icons/hicolor/scalable/apps/io.github.sepcy.zingatia.svg")" icon
has "the output gives the next step" "$out" "Run zing init"
has "the output tells about PATH" "$out" "export PATH=\"$home/.local/bin:"
has "Linux uses bash" "$out" "~/.bashrc"
echo mine > "$home/.local/share/zingatia/zingatia.db"
install ZINGATIA_VERSION=v0.1.0 > /dev/null
check "ZINGATIA_VERSION gives another version" "$("$home/.local/bin/zing")" "zing 0.1.0 amd64"
check "a second install keeps the data" "$(cat "$home/.local/share/zingatia/zingatia.db")" mine
check "no temporary file stays" "$(ls -A "$home/.local/bin" | tr '\n' ' ')" "zing zing-app zingd "

fake_uname Linux aarch64
new_home 2
install XDG_DATA_HOME="$home/data" > /dev/null
check "arm64 gets its own program" "$("$home/.local/bin/zing")" "zing 0.2.0 arm64"
check "the installer obeys XDG_DATA_HOME" "$(cat "$home/data/zingatia/integrations/bash/zing.bash")" 0.2.0

# A Mac can have shasum and no sha256sum, so this PATH has only the tools that the installer needs.
mkdir "$root/mac"
for tool in cat chmod cp curl cut grep gzip mkdir mktemp mv rm sed sh tar; do
	ln -s "$(command -v "$tool")" "$root/mac/$tool"
done
printf '#!/bin/sh\n[ "$1 $2" = "-a 256" ] && exec %s "$3"\n' "$(command -v sha256sum)" > "$root/mac/shasum"
chmod +x "$root/mac/shasum"
for pair in arm64:arm64 x86_64:amd64; do
	fake_uname Darwin "${pair%:*}"
	new_home "mac ${pair#*:}"
	out=$(install PATH="$root/fake:$root/mac")
	check "macOS ${pair%:*} gets its own program" "$("$home/.local/bin/zing")" "zing 0.2.0 darwin_${pair#*:}"
	has "macOS ${pair%:*} uses zsh" "$out" "~/.zshrc"
	check "macOS ${pair%:*} gets the app" "$(cat "$home/Applications/Zingatia.app/Contents/Info.plist")" "darwin_${pair#*:}"
	echo old > "$home/Applications/Zingatia.app/Contents/old"
	install PATH="$root/fake:$root/mac" > /dev/null
	check "macOS ${pair%:*} replaces the old app" "$(ls -A "$home/Applications" "$home/Applications/Zingatia.app/Contents" | grep -c 'old\|new')" 0
done

# refuses <name> <text in the error>: the install fails and leaves the home as it was.
refuses() {
	before=$(find "$home")
	out=$(install ${version:+ZINGATIA_VERSION=$version} A=)
	check "$1: an error" "$?" 1
	has "$1: the reason" "$out" "$2"
	check "$1: no change" "$(find "$home")" "$before"
}

new_home 3
fake_uname FreeBSD amd64
refuses "another system" "Linux and macOS only"
fake_uname Darwin ppc64
refuses "an old Mac" "ppc64"
fake_uname Linux riscv64
refuses "an unknown processor" "riscv64"
fake_uname Linux x86_64
version=9.9.9
refuses "a version that does not exist" "cannot download"
release download/v0.3.0 0.3.0
echo more >> "$root/site/download/v0.3.0/zingatia_0.3.0_linux_amd64.tar.gz"
version=0.3.0
refuses "a wrong checksum" "checksum"
grep arm64 "$root/site/download/v0.1.0/SHA256SUMS" > "$root/sums"
mkdir "$root/site/download/v0.4.0"
mv "$root/sums" "$root/site/download/v0.4.0/SHA256SUMS"
version=0.4.0
refuses "a release without this processor" "no archive for linux_amd64"
version=
mkdir -p "$home/.local/bin"
ln -s /repo/bin/zing "$home/.local/bin/zing"
refuses "a link to a checkout" "is a link"

head -c 1500 "$here/../install.sh" > "$root/part.sh"
check "half of the script does nothing" "$(HOME=$home ZINGATIA_BASE_URL=file:///nowhere sh "$root/part.sh" 2>&1 | grep -c Downloading)" 0
exit $failed
