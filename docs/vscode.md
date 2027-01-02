# Zingatia in VS Code

The extension shows what needs you in VS Code, so you do not open a terminal for it. It uses the same data as `zing`,
so an item that you finish in VS Code also goes away in the terminal and in the desktop app.

We tried it with VS Code 1.100 on Linux. It needs VS Code 1.90 or newer.

## Install it

The extension is not in a store yet. Install it from its install file. Each release from 0.3.0 has this file.

1. Install Zingatia and connect your tools with `zing init`. See [install](install.md).
2. Download the file `zingatia-0.3.0.vsix` from [the release page](https://github.com/sepcy/zingatia/releases).
   A newer release has a newer number in the name.
3. Install the file:

   ```sh
   code --install-extension zingatia-0.3.0.vsix
   ```

   You can also run the command "Extensions: Install from VSIX..." in VS Code.
4. Start VS Code again.

The extension finds `zing` on your `PATH`, then in `~/.local/bin`. If `zing` is in a different place, see
[the setting](#the-setting).

To update, install the file of a newer release in the same way.

## Use it

- **Status bar:** the number of urgent items and items for you, for example "3 need you". The item has a colour when
  one item is urgent. A click opens the list.
- **List:** the Zingatia icon in the activity bar opens the list. It has three groups: Urgent, For you and For
  information. Click the name of a group to open or close it. The group For information starts closed.
- **Long groups:** a group shows 50 items. The button "Show 50 more" shows the next 50.
- **One item:** click an item to see its text, a short reason for its priority, and three buttons. The logo shows the
  tool that the item comes from. A dot shows a new item. A long text shows its start, and "Show all" shows the rest.
- **Open** opens the item in your browser. It is off when the item has no link that starts with `https://`.
- **Done** removes the item from the list.
- **Later** hides the item for 2 hours. An item that becomes more important comes back earlier.
- **Undo:** after Done or Later, a note shows the button Undo. The arrow at the top of the list also reverses the
  last action.
- **Refresh:** the list updates when the database of Zingatia changes, and each 60 seconds. The button at the top
  of the list updates it immediately.
- **Terminal:** the terminal button at the top of the list opens `zing` in a terminal of VS Code.

### Keys

Select an item first. Then these keys work in the list:

| Key | What it does |
| --- | --- |
| `o` | Open the item in your browser |
| `d` | Done |
| `l` | Later: hide the item for 2 hours |

### Commands

The Command Palette has four commands: "Zingatia: Show the list", "Zingatia: Refresh", "Zingatia: Undo the last
action" and "Zingatia: Open the full list in the terminal".

## The setting

`zingatia.path` is the path of the `zing` program. Leave it empty to use `zing` on your `PATH`, then
`~/.local/bin/zing`. A path can start with `~/`.

Only your user settings can change it. A folder that you open cannot change it, so a repository from another person
cannot make the extension start a different program.

## Your private text

The extension shows the full text of your mail and chats, because it shows the list to you and not to an agent. For
this, it runs `zing --json --all --owner`. See [what an agent can see](privacy.md#look-at-it-yourself).

This needs `zing` 0.3.0 or newer. With an older `zing`, the extension still works, but with these differences:

- Each mail, chat and reminder shows as "Private message" or "Private reminder", without its text.
- The button Open is off for these items. Done and Later work.
- An item that `ZINGATIA_AGENT_HIDE` names is in the number, but not in the list.
- A line below the list says that private text is hidden.

The extension has no tokens. It uses no network, and it sends no data. It shows the text of other people as plain
text only.

## Remote work

With a folder on a different computer (SSH, a container or WSL), the extension runs on your own computer, where
`zingd` runs. So the list is the same in each window. No person tested this yet.

## When `zing` is absent

The list shows "Zingatia is not on this computer", with the install commands and two buttons. "Copy the commands"
puts the commands on your clipboard. "Set the path of zing" opens the setting.

## Remove it

```sh
code --uninstall-extension zingatia.zingatia
```

You can also select Uninstall on the page of the extension in VS Code. This removes only the extension. Your items
and Zingatia stay. To remove Zingatia too, see [remove](install.md#remove).

## Limits

- Only VS Code 1.100 on Linux was tried. Other editors and other systems can be different.
- The extension has no notifications. `zing watch` sends them. See [notifications](notifications.md).
- The extension cannot connect a tool, change a rule, or show the calendar, the projects and the focus. Use
  `zing init`, `zing ui` or [the desktop app](desktop.md).
- "Later" is always 2 hours. For a different time, use `zing snooze` or the desktop app.
- A reminder shows in the group For you, and not in a group of its own.
- The list shows at most 4000 characters of a text.
- The extension does not read the settings file of Zingatia, because it holds tokens. If `ZINGATIA_DB` is only in
  that file, the list updates each 60 seconds, and not at each change.
