# Notifications, breaks and the digest

`zing watch` sends the desktop notifications. It runs on your computer, not in Docker, and it reads
the database every 10 seconds. It needs a Linux desktop and the `gdbus` command, or
[macOS](macos.md). On macOS, a click on a notification does not open the item.

`zing service install` starts it with your desktop session. See [install](install.md).

- An urgent item gives a notification at once.
- The new items for you wait for a break. Then one notification lists them.
- A [reminder](usage.md#reminders) with an hour gives a notification at that hour, also in a focus. A reminder without an hour waits for a break.
- An item that you hid gives a notification again when its time is over, at your next break.
- The new items for information wait for the digest.

Click a notification about one item to open the item in your browser and mark it as seen.

## Breaks

The notification says why it comes now, for example "You are back: 4 new items for you" or "After your
commit: 2 new items for you".

Press `b` in the list to choose your breaks:

```text
  Tell me about new items

▌ [x] when I come back after  5  minutes
  [x] after a commit
  [x] after a push
  [ ] after a test run
  [x] in a digest at  12:00, 17:00

  Urgent items always come at once.
```

| Key | What it does |
| --- | --- |
| `space` | Turn the line on or off. |
| `←` `→` | Change the minutes, from 1 to 60. |
| `e` | Change the times of the digest. |
| `i` | Add the line for commits, pushes and test runs to your shell, if it is not there. |
| `esc` | Go back to the list. |

A change works at once. You do not restart a program.

Zingatia gets the away time from GNOME, from the KDE screen saver, or from logind. logind knows when the
screen is locked. When `zing watch` cannot read the away time, it uses the other breaks only. The log
says so.

When Claude Code stops, that is a break too, if you add the
[Claude Code integration](../integrations/claude-code/README.md). The
[OpenCode add-on](../integrations/opencode/README.md) does the same for OpenCode.

### A commit, a push or a test run

`zing init` asks if you want these breaks. If you say yes, it adds one line to `~/.bashrc` or `~/.zshrc`.
Then open a new terminal. This needs zsh, or bash 4.4 or newer.

To add the line by hand, use this for bash:

```sh
. ~/.local/share/zingatia/integrations/bash/zing.bash
```

For zsh, use this:

```sh
. ~/.local/share/zingatia/integrations/zsh/zing.zsh
```

- It looks only at the commands that you type at a prompt. A commit by Claude Code or by a script
  does not count.
- It saves no command. It writes only the word `commit`, `push` or `test` in the file `break` in the
  data folder.
- Failed tests count too. A failed commit or a failed push does not.

## The digest

At 12:00 and 17:00, one notification gives the items for information that are new since the last
digest. It waits when you are away. It shows nothing when nothing is new. Press `a` in `zing ui` to
read the items. Press `b` to change the times or to turn the digest off.

With [the desktop app](desktop.md) on Linux, click the notification to read the digest in the app.

## The settings file

The `b` screen writes these settings. You can also change them by hand.

| Setting | Default | Values |
| --- | --- | --- |
| `ZINGATIA_AWAY` | `5m` | Full minutes, for example `15m`. |
| `ZINGATIA_BREAKS` | `away,commit,push,test` | A list of these four words, or `off`. |
| `ZINGATIA_DIGEST` | `12:00,17:00` | A list of times, or `off`. |

## One notification for each item

`zing watch` and the Claude Code hook share the file `announced.tsv` in the data folder. Thus each
item gives one notification, also when both run.
