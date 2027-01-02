# What an agent can see

An agent such as Claude Code, Codex, OpenCode or Pi can send what it reads to the company that runs its
language model. So Zingatia filters the items before an agent gets them. Your own view in the terminal
always shows everything.

Zingatia itself sends nothing to a model. It has no server: a browser login goes directly from your computer to the tool.

## The defaults

| Items | What an agent gets |
| --- | --- |
| Mail and chats (Fastmail, Gmail, Outlook, Slack, Telegram) | The source, the priority, the age and the key. The title is "Private message". No sender, chat name, subject, text or link. |
| Reminders | The title "Private reminder", the day, the age and the key. No text, context, folder, link or name of the agent. |
| Meetings from a calendar file | The title "Private meeting", the day and the time. |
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

### Reminders

Press `c` on a [reminder](usage.md#reminders) in `zing ui` to let agents read it. Then each session can read this one reminder. It is private again when
you hide it, mark it as done, or undo an action on it. The other reminders stay private.

## Change what an agent can see

Put these lines in your [settings](setup.md#the-settings-file), then restart `zingd` and your agent:

```sh
ZINGATIA_AGENT_HIDE=acme/secret,@ana
ZINGATIA_AGENT_SHARE=slack,telegram
```

- `ZINGATIA_AGENT_SHARE` gives the text of these mail and chat sources, of the meetings from a calendar file, or of all reminders, to agents, with the labels. The
  names are `calendar`, `gmail`, `jmap` (Fastmail), `outlook`, `reminder`, `slack`, `telegram`, or `all`.
- `ZINGATIA_AGENT_HIDE` removes items completely: the agent does not know that they exist. Use the name of a source, a
  project, a group of projects, a chat or the key of an item. It wins over `ZINGATIA_AGENT_SHARE`.

A wrong value stops the command with an error. It never shares more.

## Look at it yourself

`get_plan` of `zing mcp` and `zing plan` in a pipe follow the same choices for your items. Your own tasks and goals, and the meetings that you type yourself, show their name, but Zingatia replaces
secrets and addresses in them with labels.
The answers of the tools that change your plan, such as `plan_item`, `finish_task` and `undo_plan`, use the same filter. A task for a hidden item
is not there for an agent: it cannot see it or change it. The calendar in the app shows you the full title of what an agent changed.

`list_projects` gives an agent the names of your projects, with labels in place of secrets and addresses. It works only when you turn on
"The agent can change items". The name of a project can be the name of a client: use a different name if this is a problem. `list_items` gives the
number of the project of an item, but not for a private item. A project is not in the list when it has something that you hide and no item that
the agent can read. The answers of `set_project` do not tell the old project of a private item.
`set_focus` gives no item, only the end of your focus.

`zing --json` prints exactly what an agent can get. Add `--all` for the items for information too.

`zing --json --owner` prints the full text of all items, also of the items that you hide. It is for a program that
shows the items to you, such as [the VS Code extension](../integrations/vscode/README.md). Do not give its output to
a model. The skills and the agent texts of Zingatia never use this flag.

## Where the filter works

- `zing --json` without `--owner`, `zing mcp`, `zing digest` and the file `digest.md`.
- `zing` and `zing explain`, when the output does not go to a terminal.
- `zing remind`, when the output does not go to a terminal.
- The key `c` in `zing ui`: it does not start an agent for an item that the agent cannot read. On a reminder, `c` itself gives the permission.

The notifications, the status line and the Claude Code break message show the full titles. They go to your
screen and not to a model.

## What the filter cannot do

- **It does not understand text.** It finds forms such as a token or an email address. It does not find a name, or
  a confidential sentence in an issue. Hide that project if this is a problem.
- **It is not a lock.** An agent that can run commands can read the database of Zingatia, or use `gh` and `glab` to
  read the issue itself. Use the permissions of your agent to prevent this.
- It does not change what the agent already received.
