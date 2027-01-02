# Changes

This file lists what changes for the user in each version. The versions follow
[Semantic Versioning](https://semver.org). Before 1.0.0, a new minor version can change commands and settings.

## 0.3.0 (2027-01-02)

The first desktop app for macOS, and commands to open and update Zingatia.

- The desktop app for macOS, as a first version. Tell us what does not work in [an issue](https://github.com/sepcy/zingatia/issues). The install script puts it in `~/Applications`. See [macOS](docs/macos.md#the-desktop-app).
- An extension for VS Code: the number of items that need you in the status bar, and the list in a side panel with Open, Done, Later and Undo. It is not in a store yet. See [Zingatia in VS Code](docs/vscode.md).
- `zing app` opens the desktop app. If the app is not on your computer, `zing` asks to install it.
- `zing update` installs the newest version and restarts the background programs. It asks first.
- `zing --help`, `zing help` and `zing <command> --help` show how to use the commands. Before, they gave an error.
- `zing --json --owner` prints the full text of all items. It is for a program that shows the items to you, such as the VS Code extension. Without `--owner`, the output is the same as before. See [what an agent can see](docs/privacy.md#look-at-it-yourself).
- The pages that connect a tool have a way back, and a link to the dashboard or to Rules. The link also stops a login that waits.
- On macOS, the small window of the menu bar icon is now a panel, so that it opens below the icon when another app is full screen. In the beta, it opened on a black screen. We did not see the correction on a Mac yet.

## 0.2.0 (2027-01-02)

The desktop app for Linux, reminders and a plan. On macOS, this version has the terminal programs only.

- The desktop app for Linux: a window with a dashboard and an inbox, and an icon in the tray. See [the desktop app](docs/desktop.md).
- The Rules page in the app: choose for each person, tool and kind of work if Zingatia tells you at once, at your break or in the digest.
- Projects in the app: put repositories, chats and people in a project, and show one project at a time.
- Each window of the app has a button to close it that stays in view, also when the list in it is long.
- Each project has a colour and a label in the Inbox, the calendar, the dashboard and the reports. Your own tasks can be in a project too, and finished work keeps its project.
- Change the project of an item from its label in the app: for all of its repository or sender, or only for this item.
- The calendar in the app: plan your tasks, items and meetings, and accept the suggestions of Zingatia. `zing plan` prints the plan.
- You cannot plan a task at a time that is over. The calendar shows the past with stripes.
- The calendar shows all 24 hours. Set your working hours and work days on the Rules page: Zingatia suggests work only in this time.
- "Later" in the app: hide an item for 2 hours, until tomorrow, until next week, or until a day and a time that you choose.
- Goals for the week in the app. Zingatia keeps time for them in the calendar.
- The first setup in the app: connect your tools, make your projects and choose who can interrupt you, without a terminal.
- Connect a tool or log in again on the Rules page, and add Zingatia to your coding agent from the app.
- Reports in the app: what came in for you in the last 7 days, what waits the longest, who waits for you, and your focus.
- Add the meetings of a calendar file (`.ics`) to the calendar in the app.
- An agent can read your plan with `get_plan`. It can add a note to an item with `add_note` when you turn this on, also on the Rules page.
- An agent can also change your plan and your goals when you turn this on. It can undo the last change of an agent, but never a change of yours. The calendar shows this change with "Undo". See [agents](docs/mcp.md#let-the-agent-change-your-plan).
- An agent can also add a project, and put an item, its full repository or a task in a project. It never changes a priority with this. It can start a focus of at most 4 hours. See [agents](docs/mcp.md#let-the-agent-change-your-projects).
- Chats in the app show the topic, the name and the time above each message, and the lists in it. A mail shows its subject and the name of the sender.
- Automatic mail, such as receipts and login codes, is for information only. In the app, "Not important" and "Always show this sender" change this for one sender.
- The first setup asks if the app starts when you log in. A switch on the Rules page changes it.
- Reminders: `zing remind "Check the tax ID" tomorrow`. Zingatia tells you on that day. Your agent can save one too, and `c` starts an agent in its folder. Agents cannot read a reminder before that. See [reminders](docs/usage.md#reminders).
- An item gives a notification again when "Later" or `zing snooze` ends, at your next break. Its age in the app starts again then.
- "Focus for 1 h" in the app: only urgent items and reminders with an hour give a notification. The break and the digest wait until the end.
- The digest opens in the app: click its notification, or the line on the dashboard. The new items come first in "For information", by chat or project.
- In a narrow window of the app, "Back to the list" shows the list of the Inbox again.
- A finished item comes back only when it becomes more important. Before, an unread mail also came back when it was 3 days old.
- The app tells you which package to install when GTK or WebKitGTK is missing, and shows the reason when it cannot start.
- The dashboard says when Zingatia does not run in the background, with a button to start it.
- Before a new version changes the tables of the database, Zingatia copies the database to `zingatia.db.old`. See [install](docs/install.md#go-back-to-an-older-version).
- An old version of Zingatia tells you when a newer version wrote the database, and changes nothing. Version 0.1.0 does not do this yet.
- "Undo" in the calendar keeps a task done when you finished its item in the terminal. `zing undo` also opens a task that changed after you finished it.
- A goal that your agent adds while the window with the goals is open stays when you save the window.
- In GNOME, a click on a notification opens the item. Before, the click only closed the notification.
- A calendar file with too many repetitions gives an error. Before, such a file could keep the app busy for a long time.

## 0.1.0 (2026-12-30)

The first public version, for developers on Linux (amd64 and arm64). There are programs for macOS too, but no
person tested them on a real Mac yet.

### Sources

- GitHub: unread notifications.
- GitLab: your to-do list.
- Sentry: unresolved issues.
- Fastmail, Gmail and Outlook: unread mail in the inbox.
- Slack: unread direct messages, mentions, and the channels that you list.
- Telegram: unread private chats, mentions, and the groups and channels that you list.

### The right moment

- Rules put each item in one of three lanes: urgent, for you, or for information. You can write your own rules.
- An urgent item gives a desktop notification at once.
- An item for you waits for a break. A break starts when you come back after 5 minutes away. With the
  add-ons for bash, zsh, Claude Code and OpenCode, it also starts after a commit, a push or a test run, and when
  the agent stops.
- The notification says why it comes now, for example "After your commit: 2 new items for you".
- The key `b` in the list opens the breaks. There you choose which breaks count, the minutes away and the times of
  the digest. A change works at once.
- The items for information wait for a digest at 12:00 and 17:00.

### The terminal

- `zing` shows the list and a preview. You can open, finish, snooze and filter items.
- New items are bright in the list, and the items that you saw are softer. The preview of a Telegram group with topics
  shows each topic under its name.
- `zing init` connects your tools, starts Zingatia in the background and shows the list. `zing add` connects one more tool.
- GitHub, GitLab and Sentry connect with "Authorize" in the browser. A token still works, and a company server uses one.
- `zing doctor` checks all parts.
- `zing service install` keeps Zingatia in the background with systemd, or with launchd on macOS.
- `zing --json` gives the items to other programs, and `zing mcp` gives them to an agent.
- The key `c` gives an item to Claude Code, Codex, OpenCode or Pi.
- Add-ons for Claude Code and OpenCode show your counts, and tell you about new items when the agent stops.

### Privacy

- Zingatia has no server, no account and no telemetry. It only reads your sources.
- An agent does not see the text of your mail and chats until you allow it. Zingatia removes secrets, email addresses
  and phone numbers from the other items that an agent reads.
- The items and the tokens stay in files on your computer. Zingatia does not encrypt them.

### Known limits

- The first poll of a GitLab account with hundreds of merge requests can take more than a minute. The later polls
  ask only for what changed.
- The break after a commit, a push or a test run needs zsh, or bash 4.4 or newer. fish does not have it yet.
- Telegram has no read-only login.
