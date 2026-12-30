# Commands and keys

In a terminal, `zing` opens the full-screen view. In a pipe, it prints the list.

| Command | What it does |
| --- | --- |
| `zing` | Open the view, or print the list in a pipe. |
| `zing --json` | Print the urgent items and the items for you as JSON. Add `--all` for all items. An agent sees [the same](privacy.md). |
| `zing add [tool]` | Connect one more tool, or change one. See [setup](setup.md). |
| `zing auth <source>` | Log in again to `gmail`, `outlook` or `telegram`. |
| `zing count` | Print the number of items in each lane. |
| `zing digest` | Print the urgent items and the items for you as text. |
| `zing doctor` | Check the settings, the sources and `zingd`. See [setup](setup.md). |
| `zing done <item>` | Remove an item from the list. |
| `zing explain <item>` | Show the rule that gives the priority. |
| `zing init` | The first setup: connect your tools, start Zingatia in the background and show the list. |
| `zing mcp` | Give your items to an agent. See [agents](mcp.md). |
| `zing open <item>` | Open an item in your browser. |
| `zing seen` | Mark all new items as seen. |
| `zing service install` | Keep Zingatia in the background. See [install](install.md). |
| `zing snooze <item> <time>` | Hide an item until a later time. |
| `zing sync` | Poll the sources one time. |
| `zing telegram chats` | List your Telegram chats. |
| `zing ui` | Open the view. |
| `zing undo` | Reverse the last `done` or `snooze`. |
| `zing version` | Show the version. |
| `zing watch` | Send the [notifications](notifications.md). |

An item is its full key, or a part of the key that only one item has. A time is `30m`, `2h`, `3d`
or `tomorrow` (09:00).

`zing`, `zing ui`, `zing explain`, `zing open`, `zing done` and `zing snooze` mark the items that
they show as seen. `zing --json` does not.

In Docker there is no browser, so `zing open` gives you the link to open yourself.

## The view

`zing ui` shows the list and a preview of the selected item. The list groups the items by what you
do with them: Urgent first, then Messages, Reviews, Issues and Errors. The items for information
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
