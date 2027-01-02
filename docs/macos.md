# Zingatia on macOS

Zingatia needs macOS 13 or newer, because [Go 1.27 needs it](https://go.dev/doc/go1.27#darwin). There is
a program for Apple silicon (arm64) and one for Intel (amd64). A person installed the terminal programs on a Mac with Apple silicon.

Follow [install](install.md). These parts are different from Linux:

| Part | On macOS |
| --- | --- |
| Background programs | `launchd` runs them, from two files in `~/Library/LaunchAgents` |
| Logs | `zingd.log` and `zing-watch.log` in `~/Library/Logs/Zingatia` |
| Notifications | `osascript` shows them. A click does not open the item: use `zing ui` |
| Away time | `ioreg` gives it |

The settings and the data are in the same folders as on Linux.

## The desktop app

The install script puts `Zingatia.app` in the folder `Applications` of your home folder. Start it from there, or run `zing app`.
It has the same pages as [on Linux](desktop.md). This version is new: an automatic test starts it on a Mac, and no person used all of its pages yet.

- The icon is in the menu bar. A click opens a small window with the next item. A right-click gives the menu with Quit.
- When you close the window, the icon stays. A click on Zingatia in the Dock opens the window again.
- "Start Zingatia when I log in" on the Rules page writes `io.github.sepcy.zingatia.plist` in `~/Library/LaunchAgents`.
- To remove the app, turn this switch off, quit the app and delete `Zingatia.app`.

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

The programs and the app have no signature from Apple. `install.sh` downloads with `curl`, which does not mark a
file as "from the internet". On macOS 27, a person then saw no question. A browser does mark the file. Then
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
