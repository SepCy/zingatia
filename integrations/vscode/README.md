# Zingatia in VS Code

See what needs you from GitHub, GitLab, Sentry, Slack, Telegram, mail and more, in one list.

**This extension needs the free program [Zingatia](https://github.com/sepcy/zingatia)** on Linux or macOS. It must run on the
same computer. Install it, then run `zing init` to connect your tools:

```sh
curl -fsSLO https://github.com/sepcy/zingatia/releases/latest/download/install.sh
sh install.sh
zing init
```

## What it does

This extension shows what needs you in VS Code, so you do not open a terminal for it.

- The status bar shows the number of urgent items and items for you. A click opens the list.
- The side panel shows the list in three groups: Urgent, For you and For information. The group For information
  starts closed. A group shows 50 items, and a button shows 50 more.
- Select an item to see its text, a short reason for its priority, and the buttons Open, Done and Later.
  A long text shows its start, and the button Show all shows the rest.
  The keys `o`, `d` and `l` do the same.
- After Done or Later, the button Undo reverses the action.
- When the `zing` program is absent, the panel shows the install commands.

The extension is only a window. It starts the `zing` program and reads its answer. It has no tokens, it uses
no network, and it sends no data.

| Need | Command |
| --- | --- |
| Number | `zing count` |
| List | `zing --json --all --owner` |
| Reason | `zing explain <item>` |
| Open, Done, Later, Undo | `zing open <item>`, `zing done <item>`, `zing snooze <item> 2h`, `zing undo` |

`--owner` gives the full text of your mail and chats, because the panel shows the list to you and not to an
agent. The extension gives this text to no other program. A `zing` of version 0.2.0 does not know `--owner`.
Then the extension uses `zing --json --all`, and the panel says that private text is hidden.

The list updates when the database file of Zingatia changes, and each 60 seconds.

## Setting

`zingatia.path` is the path of the `zing` program. When it is empty, the extension uses `zing` on the `PATH`,
then `~/.local/bin/zing`. Only the settings of the user can change it. A folder that you open cannot.

## Limits

- The owner tried the first version in VS Code 1.100 on Linux. No person tried Cursor or macOS yet. The tests
  cannot start an editor.
- With a `zing` of version 0.2.0, mail, chats and reminders show as "Private message", and the button Open is
  off for them. Done and Later work. An item that `ZINGATIA_AGENT_HIDE` names is then in the number, but not in
  the list.
- The extension opens only links that start with `https://`.
- A reminder shows in the group For you, and not in a group of its own.
- The extension does not read the settings file, because it holds tokens. When `ZINGATIA_DB` is only in that
  file, the list updates each 60 seconds only.
- With a remote folder (SSH, containers, WSL), the extension runs on your computer, where `zingd` runs.
  No person tested this.
- Linux and macOS only.
