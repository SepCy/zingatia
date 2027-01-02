<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/logo-dark.svg">
  <img src="assets/logo.svg" alt="" width="320">
</picture>

# Zingatia

**Stop checking your tools all day.** Zingatia watches GitHub, GitLab, Sentry, Slack, Telegram and your mail for you.
Only urgent things interrupt you. The rest waits in one list until your break.

[![ci](https://github.com/sepcy/zingatia/actions/workflows/ci.yml/badge.svg)](https://github.com/sepcy/zingatia/actions/workflows/ci.yml)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/list-dark.png">
  <img src="assets/list-light.png" alt="The list in a terminal. An urgent Sentry error is first, then two messages, a review and an issue. The error is open on the right.">
</picture>

This is `zing ui` with invented data. Zingatia is for developers on **Linux**. Your data stays on your computer: Zingatia
has no server, no account and no telemetry. The command is `zing`. [Try it](#quick-start).

## How it works

Simple rules put each item in one of three lanes:

| Lane | When you hear about it | Examples with the default rules |
| --- | --- | --- |
| **Urgent** | Now | An error that you fixed occurs again in production. |
| **For you** | At your next break | A private message, a mention, a review request, a mail to you. |
| **For information** | In the digest, at 12:00 and 17:00 | A newsletter, a group chat, an old item. |

A break starts when you come back after 5 minutes away from the keyboard. Two optional
add-ons give you more breaks: after a commit, a push or a test run, and when Claude Code or OpenCode stops. Press `b` in the list
to choose your breaks and the times of the digest. You can also change [the rules](docs/rules.md).

## The desktop app

Zingatia also has a desktop app for Linux, and a first version for macOS. It shows your items, your projects, your goals for the week and a calendar
in one window. You can connect your tools in it, without a terminal. Start Zingatia from the menu of your desktop, or run
`zing app`. See [the desktop app](docs/desktop.md).

## In VS Code

An extension shows the number in the status bar of VS Code and the list in a side panel, with the buttons Open, Done
and Later. It is not in a store yet: you install it from a file. See [Zingatia in VS Code](docs/vscode.md).

## Status

Zingatia is early software. Commands and settings can change between versions.

- It runs on Linux, on amd64 and arm64 processors. The desktop notifications need a Linux desktop, for example GNOME or KDE.
- On macOS, a person installed the terminal programs on a real Mac. The desktop app for macOS is new, and only an automatic test used it.
  See [macOS](docs/macos.md).
- Windows has no release.
- The break after a commit, a push or a test run needs zsh, or bash 4.4 or newer.

## Sources

| Source | What Zingatia reads | Setup |
| --- | --- | --- |
| Fastmail (JMAP) | Unread mail in the inbox | [setup](docs/setup.md) |
| GitHub | Unread notifications | [GitHub](docs/github.md) |
| GitLab | Your to-do list | [setup](docs/setup.md) |
| Gmail | Unread mail in the inbox | [Gmail](docs/gmail.md) |
| Outlook | Unread mail in the inbox | [Outlook](docs/outlook.md) |
| Sentry | Unresolved issues | [setup](docs/setup.md) |
| Slack | Unread direct messages, mentions and the channels that you list | [Slack](docs/slack.md) |
| Telegram | Unread private chats, mentions and the chats that you list | [Telegram](docs/telegram.md) |

Do you miss a source? [CONTRIBUTING.md](CONTRIBUTING.md) explains how to write one.

## Quick start

One tool is sufficient to start. For GitHub, GitLab and Sentry, you only click "Authorize" in your browser.

1. Install `zing` and `zingd`. The script uses no `sudo`. See [install](docs/install.md).

   ```sh
   curl -fsSLO https://github.com/sepcy/zingatia/releases/latest/download/install.sh
   less install.sh   # read it first
   sh install.sh
   ```

2. Connect your tools. Zingatia then runs in the background and shows your list. See [setup](docs/setup.md).

   ```sh
   zing init
   ```

3. To connect one more tool later, run this command:

   ```sh
   zing add
   ```

4. If something does not work, run this command. It checks all parts:

   ```sh
   zing doctor
   ```

5. Connect your agent, if you use one: [Claude Code](integrations/claude-code/README.md),
   [OpenCode](docs/mcp.md#opencode), or [Codex, Pi and others](docs/mcp.md).
6. Press `b` in the list to choose [your breaks](docs/notifications.md#breaks). For the break when
   an agent stops, see [Claude Code](integrations/claude-code/README.md) or
   [OpenCode](integrations/opencode/README.md).

`zingd` polls your sources. `zing watch` sends the notifications. `zing` shows the list.
To remove all parts, see [remove](docs/install.md#remove).

## Tell us if the breaks work for you

Zingatia sends us nothing, so we learn only from what you write. After one week, answer
[five short questions](https://github.com/sepcy/zingatia/issues/new?template=breaks.yml). "It did not
work for me" helps as much as "yes".

## Privacy and security

- Zingatia runs on your computer. It has no server, no account and no telemetry.
- It connects only to the sources that you set up.
- It only reads. It sends no message, and it does not mark your mail or chats as read.
- Your items stay in a SQLite database on your computer. Zingatia does not encrypt this file.
- Your tokens stay in files on your computer. Use a token with read access only.
- A Telegram login has no read-only type. The [Telegram page](docs/telegram.md#risk) explains the risk.
- The rules use only fields from the API. The text of a message cannot make an item urgent.
- Zingatia sends nothing to a language model by itself. When you connect an agent, your mail and chats stay private
  until you allow more. Zingatia removes secrets from the other items. The filter has limits:
  read [what an agent can see](docs/privacy.md) first.

[SECURITY.md](SECURITY.md) has the threat model and tells you how to report a problem.

## More

- [Commands and keys](docs/usage.md)
- [Notifications, breaks and the digest](docs/notifications.md)
- [Priority rules](docs/rules.md)
- [Use Codex, OpenCode, Pi or another agent](docs/mcp.md)
- [Zingatia in VS Code](docs/vscode.md)
- [Claude Code integration](integrations/claude-code/README.md)
- [Run Zingatia from the source code](docs/from-source.md)
- [Roadmap](docs/roadmap.md)
- [Changes in each version](CHANGELOG.md)
- [Contribute](CONTRIBUTING.md)
- [Code of conduct](CODE_OF_CONDUCT.md)

## Contact

For a question, a bug or an idea, [open an issue](https://github.com/sepcy/zingatia/issues/new/choose).
For a security problem, [report it in private](https://github.com/sepcy/zingatia/security/advisories/new).

## Licence

Zingatia is open source, with the [Apache-2.0](LICENSE) licence. Each release archive also holds the licences of the
programs that it contains, in `THIRD_PARTY_LICENSES`.
