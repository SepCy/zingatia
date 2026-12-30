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

These commands come from the documents and the source code of each agent in December 2026. We did not test
Zingatia with a real session of each agent yet. If one does not work, please open an issue.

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
| `done` | Remove an item from the list. Off by default. |
| `snooze` | Hide an item until a later time. Off by default. |

`list_items` and `get_item` do not mark the items as seen.

Mail and chats are private by default: an agent sees that a message waits, but not who wrote it or what it says.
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

## Let the agent change items

`done` and `snooze` are not in the list of tools until you turn them on. Put this line in your
settings, then start the agent again:

```sh
ZINGATIA_MCP_ACTIONS=on
```

These two tools need the full key of an item. `zing undo` reverses them.

## Security

Other people write `title`, `body_untrusted`, `author`, `container` and the value of each fact. This
text can try to give instructions to the agent. Zingatia labels it, removes its control characters, and
tells the agent to use it as data only. This lowers the risk, but it does not remove the risk. Be
careful with an agent that can also run commands or send messages.
