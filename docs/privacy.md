# What an agent can see

An agent such as Claude Code, Codex, OpenCode or Pi can send what it reads to the company that runs its
language model. So Zingatia filters the items before an agent gets them. Your own view in the terminal
always shows everything.

Zingatia itself sends nothing to a model. It has no server: a browser login goes directly from your computer to the tool.

## The defaults

| Items | What an agent gets |
| --- | --- |
| Mail and chats (Fastmail, Gmail, Outlook, Slack, Telegram) | The source, the priority, the age and the key. The title is "Private message". No sender, chat name, subject, text or link. |
| GitHub, GitLab, Sentry | Everything, but with labels in place of secrets and contact details. |

The key holds the ID of the mail or the chat in its source, for example `telegram:42`. An agent needs it to
mark the item as done.

These labels replace the text that Zingatia finds:

| Label | Replaces |
| --- | --- |
| `[secret]` | Tokens of known services, passwords, private keys, values such as `api_key=...` |
| `[email]` | Email addresses |
| `[phone]` | Phone numbers |
| `[card]`, `[account]` | Card numbers and bank accounts (IBAN) |

## Change what an agent can see

Put these lines in your [settings](setup.md#the-settings-file), then restart `zingd` and your agent:

```sh
ZINGATIA_AGENT_HIDE=acme/secret,@ana
ZINGATIA_AGENT_SHARE=slack,telegram
```

- `ZINGATIA_AGENT_SHARE` gives the text of these mail and chat sources to agents, with the labels. The names are
  `gmail`, `jmap` (Fastmail), `outlook`, `slack`, `telegram`, or `all`.
- `ZINGATIA_AGENT_HIDE` removes items completely: the agent does not know that they exist. Use the name of a source, a
  project, a group of projects, a chat or the key of an item. It wins over `ZINGATIA_AGENT_SHARE`.

A wrong value stops the command with an error. It never shares more.

## Look at it yourself

`zing --json` prints exactly what an agent can get. Add `--all` for the items for information too.

## Where the filter works

- `zing --json`, `zing mcp`, `zing digest` and the file `digest.md`.
- `zing` and `zing explain`, when the output does not go to a terminal.
- The key `c` in `zing ui`: it does not start an agent for an item that the agent cannot read.

The notifications, the status line and the Claude Code break message show the full titles. They go to your
screen and not to a model.

## What the filter cannot do

- **It does not understand text.** It finds forms such as a token or an email address. It does not find a name, or
  a confidential sentence in an issue. Hide that project if this is a problem.
- **It is not a lock.** An agent that can run commands can read the database of Zingatia, or use `gh` and `glab` to
  read the issue itself. Use the permissions of your agent to prevent this.
- It does not change what the agent already received.
