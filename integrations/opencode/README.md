# Zingatia in OpenCode

This add-on shows two things in the terminal of OpenCode 2:

- Your counts below the prompt, for example `zing 1 urgent · 7 for you`. `zing off` means that `zingd` does not run.
- A short message when the agent stops, for example "2 new for you (GitLab, Telegram)". It comes one time for
  each item. A desktop notification comes with it.

The add-on shows only counts and the names of your tools. The model does not get this text.

## Add it

1. Run these commands:

   ```sh
   mkdir -p ~/.config/opencode/plugins
   ln -s ~/.local/share/zingatia/integrations/opencode ~/.config/opencode/plugins/zingatia
   ```

2. Start OpenCode again.

To ask OpenCode "What needs me?", also add [the MCP server](../../docs/mcp.md#opencode).

## Remove it

```sh
rm ~/.config/opencode/plugins/zingatia
```

## Limits

- We tested it with OpenCode 2.6.6 on Linux. The plugin system of OpenCode is new, and a later version can change it.
- The message comes only in the window that shows the session. It does not come when a helper agent stops, or when
  you stop the agent.
- An item that Zingatia already told you about does not come again. `zing watch` and the Claude Code add-on use the
  same list.
