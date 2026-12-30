# Security

## Report a problem

Do not open a public issue for a security problem. Use a private report on GitHub:

1. Open the [Security tab](https://github.com/sepcy/zingatia/security) of this repo.
2. Click "Report a vulnerability".
3. Tell us the version, the steps and the effect. Do not include a real token or a real message.

We answer as soon as we can. This is a small project, so we promise no fixed time. We publish an
advisory after the correction is ready.

Only the newest release gets security corrections.

## What Zingatia protects

Zingatia holds two valuable things: the tokens of your tools, and the text of your messages and mail.

### Zingatia stays on your computer

- It has no server and no telemetry. It connects only to the sources that you set up.
- The login of Gmail opens a port on `127.0.0.1` until the login ends, in `zing auth gmail` and in the desktop app. Nothing else
  opens a port.
- The browser login of GitHub, GitLab and Sentry uses a code (the device flow). Your computer talks directly to
  the tool. The program holds only the public client ID of Zingatia, and no secret.

### Sources only read

- Make each token with read access only. [The setup page](docs/setup.md) gives the scopes.
- Zingatia sends no message and does not mark an item as read in your tools.
- GitHub has no read-only scope for notifications. The scope can also mark a thread as read.
- The Slack token can read everything that you can read in the workspace, but it cannot write.
- Telegram has no read-only login. Its session file gives full access to your account.

### Where the tokens are

| File | Content |
| --- | --- |
| `~/.config/zingatia/env` | The tokens and the settings |
| `~/.local/share/zingatia/github.token` | The GitHub login |
| `~/.local/share/zingatia/gitlab.token` | The GitLab login. It renews itself every 2 hours |
| `~/.local/share/zingatia/sentry.token` | The Sentry login. It renews itself every 30 days |
| `~/.local/share/zingatia/gmail.token` | The Gmail login |
| `~/.local/share/zingatia/outlook.token` | The Outlook login |
| `~/.local/share/zingatia/telegram.session` | The Telegram login |
| `~/.local/share/zingatia/zingatia.db` | Your items, with the text of messages and mail |

In a checkout, the settings are in `.env` and the other files are in `.data/`. Zingatia does not
encrypt these files. It writes the settings file and the login files with mode 0600,
so other users cannot read them. In a checkout, you make `.env` yourself: run `chmod 600 .env`.

### Text from other people is not an instruction

Other people write the titles, the messages and the mail that Zingatia shows.

- The code marks this text with its own type, `core.Untrusted`.
- Zingatia removes control characters before it shows the text in `zing ui` or in a notification.
- Rules set the priority from API fields only. A message cannot say that it is urgent.
- `zing --json` gives the text in the field `body_untrusted`. An agent must use it as data only.

The [Claude Code integration](integrations/claude-code/README.md#security) puts titles and the text of issues
in front of a model, and also mail and chats if you allow it. Its instructions lower the risk of prompt injection, but they do not remove it.

### Agents see less than you

Mail and chats are private by default, and known forms of secrets are removed from the other items.
[What an agent can see](docs/privacy.md) gives the details and the limits.

## What Zingatia does not protect

- An agent that can run commands can go around the filter, because it can read your files.
- A program or a person with access to your user account can read all of these files.
- A backup of these folders contains your tokens and your messages.
- Zingatia trusts the servers of the sources that you set up.
