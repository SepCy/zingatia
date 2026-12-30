# Use Zingatia from an agent (MCP)

`zing mcp` is a local MCP server. An agent starts it and talks to it through stdin and stdout. It
opens no port. It reads the same database as `zing`, so `zingd` must run.

Add it to your agent one time:

| Agent | Command |
| --- | --- |
| Claude Code | `claude mcp add --scope user zing -- zing mcp` |
| Codex | `codex mcp add zing -- zing mcp` |
| OpenCode 2 | `opencode mcp add zing --global -- zing mcp` |
| Pi | `pi mcp add zing -- zing mcp` |

The desktop app can run this command for you: see [the first start](desktop.md#the-first-start).

We ran the commands with Claude Code 2.1.358, Codex 0.180.0, OpenCode 2.6.6 and Pi 1.12.0 in December 2026.
OpenCode and Pi also connected to Zingatia.
We did not test a real session of each agent yet. If a command does not work, please open an issue.

### OpenCode

1. Add Zingatia:

   ```sh
   opencode mcp add zing --global -- zing mcp
   ```

2. Check the connection:

   ```sh
   opencode mcp list
   ```

   It must show `zing  connected`. If it shows "No MCP servers configured", run it again after some
   seconds: the background service of OpenCode was not ready.
3. If it shows `failed`, read the text after it:
   - `does not know the command`: the command in step 1 has a typing error. Do step 1 again. It replaces the old entry.
   - `NotFound`: the service cannot find `zing`. Open a new terminal, make sure that `zing version` works, then
     restart the service. This can stop the work of open sessions.

     ```sh
     opencode service restart
     ```

4. Start `opencode` and ask "What needs me?"

OpenCode does not show notifications itself. The desktop notifications come from `zing watch`, which
`zing init` starts in the background. A break starts when you come back to the computer, or after a commit,
a push or a test run. Only Claude Code also gives a break when it stops.

We tested steps 1 to 3 with OpenCode 2.6.6.

To see your counts below the prompt, and the new items when the agent stops, add the
[OpenCode add-on](../integrations/opencode/README.md).

### Other agents

Many other agents use a configuration such as this one. Give the full path of `zing` if the agent does
not find it.

```json
{"mcpServers": {"zing": {"args": ["mcp"], "command": "zing"}}}
```

| Tool | What it does |
| --- | --- |
| `list_items` | List the urgent items and the items for you. `all` adds the items for information. |
| `get_item` | Get one item with its facts and its text. |
| `get_plan` | Get your plan for the next 7 days: tasks, meetings, suggestions and goals, with the number of each task and goal. |
| `add_goal` | Add a goal for this week, with 0, 1.5 or 3 hours in the calendar. Off by default. |
| `add_note` | Add what the agent found out to an item. You see it in the desktop app. Off by default. |
| `add_project` | Add a project. Off by default. |
| `add_reminder` | Save a [reminder](usage.md#reminders) with its context, folder and link. Off by default. |
| `add_task` | Add a task to your plan: at a time, at the first free time, or without a time. Off by default. |
| `change_goal` | Change the title or the hours of a goal. Off by default. |
| `change_task` | Change the time, the length or the goal of a task. Off by default. |
| `done` | Remove an item from the list. Off by default. |
| `finish_task` | Mark a task as done, and also its item. Off by default. |
| `list_projects` | List the number and the name of your projects. Off by default. |
| `plan_item` | Put an item or a suggestion in your plan. Off by default. |
| `set_focus` | Start a focus of at most 4 hours, or stop it. Off by default. |
| `set_project` | Put an item or a task in a project, or all items of its repository, chat or sender. Off by default. |
| `skip_item` | Do not suggest an item again today. Off by default. |
| `snooze` | Hide an item until a later time. Off by default. |
| `undo_plan` | Reverse the last change of your plan, but only a change of an agent. Off by default. |
| `unplan_task` | Take a task out of the calendar. Off by default. |

`list_items`, `get_item` and `get_plan` do not mark the items as seen.

Mail, chats and reminders are private by default: an agent sees that a message waits, but not who wrote it or what it says.
See [what an agent can see](privacy.md).

An agent without MCP can run `zing --json`, which gives the same items.

## Start an agent from the list

In `zing ui`, the key `c` gives the selected item to an agent in the same terminal. When you
have only one of these agents, the key uses it. When you have more than one, put one of these lines in your
[settings](setup.md#the-settings-file):

```sh
ZINGATIA_AGENT=claude
ZINGATIA_AGENT=codex
ZINGATIA_AGENT=opencode
ZINGATIA_AGENT=pi
```

Then start `zing ui` again. `zing doctor` shows the agent that the key starts.

Claude Code gets `/zing work on <item>`, so it needs the
[zing skill](../integrations/claude-code/README.md#ask-claude). The other agents get the instructions as text and need
no skill. They run `zing --json --all` to read the item, so this works without `zing mcp` too. The text tells
the agent to only read, and to wait for you before it changes something. The permissions of your agent decide what it can do.

For a [reminder](usage.md#reminders), the agent starts in the folder of the reminder. Look at the folder, the context and the name of the agent
that added it before you press `c`. If the folder is gone, `zing` says so and starts nothing. The key `c` also lets
agents read this one reminder: see [what an agent can see](privacy.md).

## Let the agent change items

The tools that are off by default are not in the list of tools until you turn them on. In the desktop app, open Rules and turn on
"The agent can change items". Or put this line in your settings. Then start a new session of the agent.

```sh
ZINGATIA_MCP_ACTIONS=on
```

`add_note`, `done` and `snooze` need the full key of an item. `zing undo` reverses `add_reminder`, `done` and `snooze`.

Say "Remind me on 30 December to check the tax ID", and the agent saves it and repeats the day. All your agents together can have at
most 50 open reminders. When the tools are off, the agent shows you the command `zing remind` to run yourself.

A note shows the name that the agent gives itself, for example "Claude Code added". You can remove it in the app. An item has at
most 5 notes of 500 characters. An agent can copy text of other people into a note, so read a note as a hint and not as a fact.

### Let the agent change your plan

You can say "Plan two hours for the invoice on Wednesday at 10" or "Move it to Thursday". The agent repeats the day and the time of the
answer, and which goal time moved. So you see a wrong day immediately. The calendar in the app shows the last change of an agent, with its name
and "Undo".

- An agent changes your plan only when you ask. It offers work that it finds in the chat first.
- To change a task or a goal, an agent must give its number and its title from `get_plan`. If they do not agree, nothing changes: a new task can get the
  number of a task that you removed.
- `undo_plan` works only when an agent made the last change. If you changed the plan after that, or finished the task in the terminal, it changes
  nothing. You can undo each last change yourself.
- An agent adds or changes one goal at a time, and the other goals stay as they are. It cannot remove a goal.
- The title of a task or a goal from an agent is one line of at most 200 characters.
- A task for a private message has the name of the sender in your calendar. The agent gets only "Private message".

### Let the agent change your projects

You can say "Make a project Bakery", "This issue belongs to Bakery" or "All of this repository belongs to Bakery".

- An agent never changes a priority through a project. A rule of yours can name a project, and it counts for all repositories, chats and senders in it.
  So when the old or the new project has a rule, the agent moves only the one item. Then it tells you to move the rest in the app.
- An agent must give the number and the name of a project from `list_projects`. If they do not agree, nothing changes.
- For a private item, the agent can choose the new project, but no answer tells it the old one. It always moves only this one item.
- An agent cannot remove a project, because this also removes its rules.

To reverse a change:

- The answer names the old project of an item, so you can say "Put it back". For a private item, select its label in the app.
- `undo_plan` reverses the project of a task, as each other change of your plan.
- You can remove a new project in the app.
- "Undo" in the app reverses only your own last choice. It keeps what an agent changed.

### Let the agent start a focus

You can say "Focus until 16:00", "Focus for 2 hours" or "Stop the focus". Without a time, the focus is 1 hour, as in the app. The agent repeats the end.

In a focus, only urgent items and reminders with an hour give a notification. An agent can start a focus of at most 4 hours, so a wrong focus delays only the
other items. You see each focus in the app, and you can stop it there. If a focus is on, the answer also tells which one it replaces.

## Security

Other people write `title`, `body_untrusted`, `author`, `container` and the value of each fact. This
text can try to give instructions to the agent. Zingatia labels it, removes its control characters, and
tells the agent to use it as data only. This lowers the risk, but it does not remove the risk. Be
careful with an agent that can also run commands or send messages.
