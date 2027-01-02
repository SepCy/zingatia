# Install Zingatia

Zingatia runs on Linux, on amd64 and arm64 processors. You need no Docker and no Go. The background
service needs systemd. The desktop notifications need `gdbus`, which comes with GNOME, KDE and COSMIC.

Zingatia also runs on macOS 13 or newer, with less testing than on Linux. Read
[Zingatia on macOS](macos.md) for the differences.

## 1. Install the programs

```sh
curl -fsSLO https://github.com/sepcy/zingatia/releases/latest/download/install.sh
less install.sh   # read it first
sh install.sh
```

The script downloads the archive for your computer and compares its checksum with `SHA256SUMS`. When
the checksum is wrong, it stops and changes nothing. It never uses `sudo`. It writes:

- `zing` and `zingd` in `~/.local/bin`. This folder must be in your `PATH`. If it is not, the script
  shows the line to add to `~/.bashrc`. Then open a new terminal.
- [The desktop app](desktop.md): `zing-app` in `~/.local/bin` on Linux, and `Zingatia.app` in `~/Applications` on macOS.
- The scripts for bash, zsh and Claude Code in `~/.local/share/zingatia/integrations`.

The checksum finds a damaged download. Both files come from the same place. So it does
not protect you from a person who can change the release itself.

| Variable | Use |
| --- | --- |
| `ZINGATIA_BASE_URL` | Download from a different address, for example a mirror |
| `ZINGATIA_VERSION` | Install one version, for example `0.1.0`, and not the newest |

To install by hand, download the archive and `SHA256SUMS` from the release page. Then:

```sh
sha256sum --check --ignore-missing SHA256SUMS   # on macOS: shasum -a 256 -c --ignore-missing SHA256SUMS
tar -xzf zingatia_*.tar.gz
cp zingatia_*/zing zingatia_*/zingd ~/.local/bin/
mkdir -p ~/.local/share/zingatia
cp -R zingatia_*/integrations ~/.local/share/zingatia/
```

## 2. Connect your tools

```sh
zing init
```

It shows a list of your tools and connects the ones that you choose. At the end it starts Zingatia in the
background and shows your list. [Set up Zingatia](setup.md) has the details.

The settings are in `~/.config/zingatia/env`, and the data is in `~/.local/share/zingatia`.

## 3. Keep it in the background

```sh
zing service install
zing service status
zing doctor
```

`zing service install` shows two systemd user units and asks before it writes them:

- `zingd.service` collects the items. It starts when you log in.
- `zing-watch.service` shows the desktop notifications. It starts with your desktop session.

Add `--yes` to skip the question in a script. If zing finds a unit with the same name that
it did not write, zing changes nothing. It tells you the path.

The units do not read `~/.bashrc`. Put your settings in `~/.config/zingatia/env`. Only
`XDG_CONFIG_HOME` and `XDG_DATA_HOME` are an exception: zing copies them into the units.

After you change a setting, restart the programs:

```sh
systemctl --user restart zingd zing-watch
```

To read the log, use `journalctl --user -u zingd -u zing-watch`.

On a server, systemd stops your programs when you log out. To keep `zingd`, run
`loginctl enable-linger`.

Without systemd, start `zingd` and `zing watch` with the tool that your system has.

On macOS, [launchd](macos.md) runs the programs, and these `systemctl` and `journalctl` commands do
not exist.

## 4. Use it

Run `zing` to see the list. [Commands and keys](usage.md) has the rest. [Notifications](notifications.md)
explains the breaks. Press `b` in the list to choose them.

## Update

```sh
zing update
```

It shows the new version and asks you first. Then it runs the install script of that version, and it restarts the background
programs if they run. Your settings and your items stay. It never installs a beta. If the desktop app is open, quit it and start it again.

`zing update` works when `zing` is in `~/.local/bin`, where the install script puts it. Version 0.2.0 and older do not have this command:

```sh
curl -fsSLO https://github.com/sepcy/zingatia/releases/latest/download/install.sh
sh install.sh
zing service install
```

## Try a beta

A beta is a version for tests, such as `0.3.0-beta.1`. The [releases page](https://github.com/sepcy/zingatia/releases)
shows a beta with the label "Pre-release". The install script never selects one by itself. Use the script of the beta,
and name the version:

```sh
curl -fsSLO https://github.com/sepcy/zingatia/releases/download/v0.3.0-beta.1/install.sh
ZINGATIA_VERSION=0.3.0-beta.1 sh install.sh
zing service install
```

The script also installs [the desktop app](desktop.md): on Linux since version 0.2.0, and on macOS since 0.3.0.
`zing update` in a beta waits for a newer version that is not a beta.

## Go back to an older version

To go back to version 0.1.0, close the desktop app. Then run:

```sh
ZINGATIA_VERSION=0.1.0 sh install.sh
zing service install
```

Your items stay. Version 0.1.0 has no desktop app, so also remove `zing-app`. The commands are in [Remove](#remove).

Before a new version changes the tables of the database, it copies the database to `zingatia.db.old` in the data
folder. The next change of the tables replaces this copy. It has your items, so keep it private.

You need the copy only if the older version cannot read the database. You lose what changed after the update:

```sh
systemctl --user stop zingd zing-watch
cd ~/.local/share/zingatia
rm -f zingatia.db-wal zingatia.db-shm
cp zingatia.db.old zingatia.db
systemctl --user start zingd zing-watch
```

## Remove

```sh
zing service uninstall
rm ~/.local/bin/zing ~/.local/bin/zing-app ~/.local/bin/zingd
rm ~/.local/share/applications/io.github.sepcy.zingatia.desktop
rm ~/.local/share/icons/hicolor/scalable/apps/io.github.sepcy.zingatia.svg
rm -r ~/.config/zingatia ~/.local/share/zingatia   # also removes your tokens and your items
```

If you added them, remove these too:

- The line with `Zingatia` or `zing.bash` in `~/.bashrc`
- The line with `zing.zsh` in `~/.zshrc`
- The Zingatia entries in `~/.claude/settings.json`
- The link `~/.config/opencode/plugins/zingatia`

## Make a release

```sh
make release VERSION=0.1.0
```

This builds the archives and `SHA256SUMS` in `dist/`. Without `VERSION`, it uses the git tag. The
same commit and the same Go version give the same archives. Each archive also holds the licences of
its modules, in `THIRD_PARTY_LICENSES`.

When you push the tag `v0.1.0` to GitHub, the `release` workflow does this work. It runs the tests,
builds the files and puts them in a GitHub release. Then it adds the install file of
[the VS Code extension](vscode.md). For this, the version in `integrations/vscode/package.json` must be the version
of the tag. If this step fails, the release of the programs stays.
