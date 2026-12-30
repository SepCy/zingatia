# Zingatia on macOS

Zingatia needs macOS 13 or newer, because [Go 1.27 needs it](https://go.dev/doc/go1.27#darwin). There is
a program for Apple silicon (arm64) and one for Intel (amd64). No person tested Zingatia on a real Mac yet.

Follow [install](install.md). These parts are different from Linux:

| Part | On macOS |
| --- | --- |
| Background programs | `launchd` runs them, from two files in `~/Library/LaunchAgents` |
| Logs | `zingd.log` and `zing-watch.log` in `~/Library/Logs/Zingatia` |
| Notifications | `osascript` shows them. A click does not open the item: use `zing ui` |
| Away time | `ioreg` gives it |

The settings and the data are in the same folders as on Linux.

## Notifications

macOS shows the notifications under the name of Script Editor, because `osascript` sends them. macOS
does not tell Zingatia when it hides a notification. To see whether they work, run:

```sh
osascript -e 'display notification "It works" with title "Zingatia"'
```

When you see nothing:

1. Open Script Editor and run the line `display notification "It works"`. Allow the notifications.
2. Open System Settings, Notifications, Script Editor. Allow notifications.
3. Look at the Focus mode. It can hide notifications.

An urgent notification goes away like each other one. To keep notifications on the screen, select
[the Persistent style](https://support.apple.com/guide/mac-help/mh40583/mac) for Script Editor. This
changes all notifications of Zingatia.

## Background programs

macOS can tell you that it added a background item. You can stop it in System Settings, General,
Login Items & Extensions. `zing service install` needs a desktop session, so it fails in an SSH login.

After you change a setting, restart the programs with `zing service install`.

The log files do not get smaller by themselves. You can remove them, then run `zing service install`.

## When macOS refuses the program

The programs have no signature from Apple. `install.sh` downloads with `curl`, which does not mark a
file as "from the internet", so we expect no question from macOS. A browser does mark the file. Then
macOS says that it cannot check the program for malware, and it does not start it.

Use `install.sh` to prevent this. If you downloaded the archive with a browser, compare its checksum
first. Then do one of these steps:

- Try to start `zing`. Then open System Settings, Privacy & Security, and click Open Anyway. Apple
  explains this in [Open a Mac app from an unknown developer](https://support.apple.com/guide/mac-help/mh40616/mac).
  Do the same for `zingd`.
- Remove the mark: `xattr -d com.apple.quarantine ~/.local/bin/zing ~/.local/bin/zingd`.

A Mac that a company manages can refuse both steps. Apple explains the check in
[Safely open apps on your Mac](https://support.apple.com/en-us/102445).

## Breaks in the terminal

The break after a commit, a push or a test run needs bash 4.4 or newer. macOS has zsh and an older
bash, so there only the away time and Claude Code start a break.
