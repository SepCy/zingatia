#!/bin/sh
# Installs zing, zingd and the desktop app for one user on Linux or macOS. It never uses sudo.
#
# ZINGATIA_BASE_URL  the address of the releases, for a mirror or a test
# ZINGATIA_VERSION   the version to install, for example 0.1.0; empty means the newest
set -eu

# The functions run from the last line, so a download that stops halfway does nothing.
main() {
	base=${ZINGATIA_BASE_URL:-https://github.com/sepcy/zingatia/releases}
	version=${ZINGATIA_VERSION:-}
	bin=$HOME/.local/bin
	case ${XDG_DATA_HOME:-} in
	/*) data=$XDG_DATA_HOME/zingatia ;;
	*) data=$HOME/.local/share/zingatia ;;
	esac

	platform=$(find_platform)
	check_links
	if [ -n "$version" ]; then
		from=$base/download/v${version#v}
	else
		from=$base/latest/download
	fi
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	trap 'exit 1' HUP INT TERM

	download "$from/SHA256SUMS" "$tmp/SHA256SUMS"
	archive=$(find_archive)
	printf 'Downloading %s.\n' "$archive"
	download "$from/$archive" "$tmp/$archive"
	verify
	tar -xzf "$tmp/$archive" -C "$tmp"
	install_files "$tmp/${archive%.tar.gz}"
	install_menu "$tmp/${archive%.tar.gz}"
	install_mac_app "$tmp/${archive%.tar.gz}"
	next_steps
}

find_platform() {
	case $(uname -s) in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) fail 'this version of Zingatia is for Linux and macOS only.' ;;
	esac
	case $(uname -m) in
	aarch64 | arm64) echo "${os}_arm64" ;;
	amd64 | x86_64) echo "${os}_amd64" ;;
	*) fail "there is no Zingatia program for the processor $(uname -m)." ;;
	esac
}

fail() {
	printf 'install: %s\n' "$1" >&2
	exit 1
}

# A link is the work of a person, for example the link to bin/zing in a checkout.
check_links() {
	for name in zing zing-app zingd; do
		[ ! -L "$bin/$name" ] || fail "$bin/$name is a link. Remove it, then try again."
	done
}

download() {
	if command -v curl >/dev/null; then
		# A redirect must not change https into http.
		case $1 in
		https://*) curl -fsSL --proto '=https' --proto-redir '=https' -o "$2" "$1" ;;
		*) curl -fsSL -o "$2" "$1" ;;
		esac || fail "cannot download $1."
	elif command -v wget >/dev/null; then
		wget -q -O "$2" "$1" || fail "cannot download $1."
	else
		fail 'install curl or wget, then try again.'
	fi
}

# SHA256SUMS names the archives, so the newest version needs no other request.
find_archive() {
	name=$(sed -n "s/^[0-9a-f]\{64\}  \(zingatia_[0-9A-Za-z.+-]*_$platform\.tar\.gz\)\$/\1/p" "$tmp/SHA256SUMS")
	case $name in
	'') fail "this release has no archive for $platform." ;;
	*'
'*) fail 'SHA256SUMS names more than one archive for this computer.' ;;
	esac
	printf '%s\n' "$name"
}

verify() {
	want=$(grep "  $archive\$" "$tmp/SHA256SUMS" | cut -d ' ' -f 1)
	if command -v sha256sum >/dev/null; then
		got=$(sha256sum "$tmp/$archive" | cut -d ' ' -f 1)
	elif command -v shasum >/dev/null; then
		got=$(shasum -a 256 "$tmp/$archive" | cut -d ' ' -f 1)
	else
		fail 'install sha256sum, then try again.'
	fi
	[ "$want" = "$got" ] || fail "the checksum of $archive is wrong. Nothing changed on your computer."
}

install_files() {
	mkdir -p "$bin"
	[ -d "$data" ] || (umask 077 && mkdir -p "$data")
	mkdir -p "$data/integrations"
	cp -R "$1/integrations/." "$data/integrations/"
	# mv replaces a program that runs. cp cannot write to it.
	for name in zing zing-app zingd; do
		# An old version has no desktop app, and macOS has it in Zingatia.app.
		[ -e "$1/$name" ] || continue
		cp "$1/$name" "$bin/.$name.new"
		chmod 755 "$bin/.$name.new"
		mv -f "$bin/.$name.new" "$bin/$name"
	done
}

# The menu of the desktop finds the app through this file. The name must be the id of the app in cmd/zing-app.
install_menu() {
	[ -e "$1/zing-app" ] || return 0
	share=${data%/zingatia}
	id=io.github.sepcy.zingatia
	mkdir -p "$share/applications" "$share/icons/hicolor/scalable/apps"
	cp "$1/assets/icon.svg" "$share/icons/hicolor/scalable/apps/$id.svg"
	cat > "$share/applications/$id.desktop" <<-EOF
		[Desktop Entry]
		Categories=Office;
		Comment=See what needs you
		Exec="$bin/zing-app"
		Icon=$id
		Name=Zingatia
		Type=Application
	EOF
}

# A Mac finds the apps of one user in this folder, and it needs no administrator.
install_mac_app() {
	[ -d "$1/Zingatia.app" ] || return 0
	mkdir -p "$HOME/Applications"
	rm -rf "$HOME/Applications/.Zingatia.new"
	cp -R "$1/Zingatia.app" "$HOME/Applications/.Zingatia.new"
	# mv puts a folder into a folder that exists, so the old app goes first. An app that runs keeps its files.
	rm -rf "$HOME/Applications/Zingatia.app"
	mv "$HOME/Applications/.Zingatia.new" "$HOME/Applications/Zingatia.app"
	printf 'Installed the desktop app in %s.\n' "$HOME/Applications"
}

next_steps() {
	case $platform in
	darwin_*) profile='~/.zshrc' ;;
	*) profile='~/.bashrc' ;;
	esac
	printf 'Installed zing and zingd in %s.\n' "$bin"
	case :$PATH: in
	*":$bin:"*) ;;
	*) printf 'Your PATH does not have this folder. Add this line to %s, then open a new terminal:\n  export PATH="%s:$PATH"\n' "$profile" "$bin" ;;
	esac
	printf 'Next: Run zing init. It connects your tools, starts Zingatia in the background and shows your list:\n  zing init\n'
}

main "$@"
