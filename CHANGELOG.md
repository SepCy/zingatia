# Changes

This file lists what changes for the user in each version. The versions follow
[Semantic Versioning](https://semver.org). Before 1.0.0, a new minor version can change commands and settings.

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
