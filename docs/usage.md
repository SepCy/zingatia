# Commands and keys

In a terminal, `zing` opens the full-screen view. In a pipe, it prints the list.

| Command | What it does |
| --- | --- |
| `zing` | Open the view, or print the list in a pipe. |
| `zing --json` | Print the urgent items and the items for you as JSON. Add `--all` for all items. An agent sees [the same](privacy.md). Add `--owner` for the full text: this is for a program that shows the items to you. |
| `zing add [tool]` | Connect one more tool, or change one. See [setup](setup.md). |
| `zing app` | Open the [desktop app](desktop.md). If it is not there, `zing` asks to install it. |
| `zing auth <source>` | Log in again to `gmail`, `outlook` or `telegram`. |
| `zing count` | Print the number of items in each lane. |
| `zing digest` | Print the urgent items and the items for you as text. |
| `zing doctor` | Check the settings, the sources and `zingd`. See [setup](setup.md). |
| `zing done <item>` | Remove an item from the list. |
| `zing explain <item>` | Show the rule that gives the priority. |
| `zing help [command]` | Show the commands, or one command. `zing <command> --help` does the same. |
| `zing init` | The first setup: connect your tools, start Zingatia in the background and show the list. |
| `zing mcp` | Give your items to an agent. See [agents](mcp.md). |
| `zing open <item>` | Open an item in your browser. |
| `zing plan` | Print your plan of the next 7 days. The [desktop app](desktop.md) changes it. |
| `zing remind "<text>" <day>` | Save a reminder. `zing remind` alone lists the next ones. See [reminders](#reminders). |
| `zing seen` | Mark all new items as seen. |
| `zing service install` | Keep Zingatia in the background. See [install](install.md). |
| `zing snooze <item> <time>` | Hide an item until a later time. |
| `zing sync` | Poll the sources one time. |
| `zing telegram chats` | List your Telegram chats. |
| `zing ui` | Open the view. |
| `zing undo` | Reverse the last `done`, `snooze` or `remind`. |
| `zing update` | Install the newest version. See [install](install.md#update). |
| `zing version` | Show the version. |
| `zing watch` | Send the [notifications](notifications.md). |

An item is its full key, or a part of the key that only one item has. A time is `30m`, `2h`, `3d`
or `tomorrow` (09:00). When it is over, the item is new again: you get a notification at your next break.

`zing`, `zing ui`, `zing explain`, `zing open`, `zing done` and `zing snooze` mark the items that
they show as seen. `zing --json` does not.

In Docker there is no browser, so `zing open` gives you the link to open yourself.

## Reminders

`zing remind "Check the tax ID" 2026-12-30` saves a reminder for that day. Zingatia repeats the day, so you see a mistake immediately.

| Day | What it means |
| --- | --- |
| `2026-12-30`, `today`, `tomorrow`, `3d` | That day, at the start of your working hours. This is 09:00 if you did not change it. |
| `"2026-12-30 14:00"`, `2h`, `30m` | That minute. |

On its day, the reminder is in your list below Urgent. It stays there until you mark it as done. A day that you missed loses nothing: the
reminder shows its age. The same text on the same day is there only one time.

Press `c` on a reminder to start your agent in its folder. See [agents](mcp.md#start-an-agent-from-the-list).

To remove a reminder before its day, use `zing done` with its key, for example `zing done reminder:3`.

`zingd` must run, because it brings each reminder and each hidden item back.

## The view

`zing ui` shows the list and a preview of the selected item. The list groups the items by what you
do with them: Urgent first, then Reminders, Messages, Reviews, Issues and Errors. The items for information
stay on one line until you press `a`.

New titles are bright, and the titles that you saw are softer.

The preview gives the next action, the details of the item and its text. A Telegram chat shows one
block for each message, and a group with topics shows the name of each topic. For a mail, the list shows
the name of the sender, and the preview shows the address too. The view reloads every 10 seconds.

| Key | What it does |
| --- | --- |
| `enter` | Open the item in your browser. |
| `c` | Work on the item with your agent. |
| `b` | Choose [your breaks](notifications.md#breaks) and the times of the digest. |
| `d` | Mark the item as done. |
| `s` | Snooze the item. |
| `u` | Undo. |
| `/` | Filter the list. |
| `a` | Show or hide the items for information. |
| `q` | Quit. |

The filter finds text in the sender, the chat or project, the key, the title and the messages.

For `c`, your agent starts in the same terminal with the item. When it stops, the list comes back.
`ZINGATIA_AGENT` selects Claude Code, Codex, OpenCode or Pi. See [agents](mcp.md#start-an-agent-from-the-list).
