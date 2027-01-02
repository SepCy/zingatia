# The desktop app

`zing-app` shows your items in a window, and it puts an icon in the tray. It is for Linux, and for [macOS](macos.md#the-desktop-app). It uses the same data as `zing`,
so an item that you finish in the app also goes away in the terminal.

## Start it

1. Install Zingatia and connect your tools with `zing init`. See [install](install.md).
2. Start Zingatia from the menu of your desktop, or run `zing app`. If the app is not there, `zing` asks to install it.

On Linux, the app needs GTK 4 and WebKitGTK 6.0. If one is missing, `zing-app` tells you the name of the package.
On Debian 12, Ubuntu 24.04 and Pop!_OS 24.04, install `libwebkitgtk-6.0-4`.

### Ubuntu blocks the app

The app shows its pages in a sandbox. Ubuntu 23.10 and newer allow this only for known programs, so the app can stop with the message
"Ubuntu blocks the sandbox". Allow it for this app only:

```sh
sudo tee /etc/apparmor.d/zing-app <<'EOF'
abi <abi/4.0>,
include <tunables/global>
profile zing-app /home/*/.local/bin/zing-app flags=(unconfined) {
  userns,
}
EOF
sudo apparmor_parser -r /etc/apparmor.d/zing-app
```

Then start the app again. To remove this, run `sudo apparmor_parser -R /etc/apparmor.d/zing-app`, and delete the file.

## Use it

- **Dashboard:** "Do this now" shows one item. Urgent items come first. Then the item that waits the longest comes first.
- **Inbox:** all items, with people first. The arrow keys move in the list, and `/` goes to the search.
- **Digest:** a line on the dashboard shows how many items are new for information. Click it, or click the notification of the digest. The Inbox then
  shows these items first, by chat or project. The line goes away when you open the digest.
- **Calendar:** your plan for the week. See [below](#plan-your-week).
- **Reports:** what came in and what waits. See [below](#look-back-at-your-week).
- **Rules:** select who can interrupt you. See [below](#select-who-can-interrupt-you).
- **All projects:** the button at the top shows the items of one project. "Set up projects" puts repositories, chats and people in a project. The label with the colour shows the project of each item and task.
- **Done** removes the item from the list. **Undo** brings it back.
- **Later** hides the item for 2 hours, until tomorrow, until next week, or until a day and a time that you choose. "Tomorrow" and
  "Next week" use the start of your working hours on the Rules page. An item that becomes more important comes back earlier.
- **Focus for 1 h:** only urgent items and reminders with an hour give a notification. The break and the digest come after the focus. `zing watch` must run.
- **Tray:** a click on the icon opens a small window with the next item. A right-click gives the menu.

When you close the window, the icon stays. To stop the app, right-click the icon and select Quit.

## The first start

When Zingatia has no tool, the window shows the setup in place of the dashboard.

1. **Tools:** connect one tool or more. GitHub, GitLab and Sentry need one click and a login in your browser. The other tools
   need a token or an app of your own, and the window shows the steps. Each tool is saved when it works, as in `zing init`.
2. **Start Zingatia:** the button starts `zingd` and `zing watch` in the background, the same as `zing service install`.
   Nothing starts before you select it. The first poll can take some minutes, and the list on the right fills when a tool answers.
3. **Projects:** Zingatia proposes groups from the names of your repositories. An owner with a repository of its own name, such as `acme/acme`, is one project, with its errors in Sentry. For other owners, the first word of the names counts. It saves them when you select "Yes, continue".
4. **People:** choose who can interrupt you.

At the end, you can add Zingatia to your coding agent. The window shows the full command before it runs it.
"Do this later" closes the setup. To connect a tool later or to log in again, open Rules and look at "Your tools".

## Plan your week

The calendar is for your own plan. Zingatia only suggests: nothing goes into your plan before you accept it.

- **New task:** write what you need to do and select how long it takes. The task goes to the first free time. You can also pull over an empty part of the calendar to select the time.
- **The project of a task:** a new task is in the project that you selected at the top, or in the project of its goal. You can select a different one in the form, or later in the card of the task. An item gets the project of its repository, chat or sender.
- **The project of an item:** open the item and select its label, or "Add to a project". Your choice counts for all of the repository or sender, or only for this item. Your rules for a project look at the repository or sender, so the priority of a single item does not change.
- **Suggestions** have a dashed line. They are items that wait for you, at most 5, the urgent items first. "Accept" puts one in your plan. "Not now" removes the suggestion until tomorrow, and the item stays in your Inbox.
- **Move a task:** pull it to a different time, or pull its lower edge to make it longer. The arrow keys move a task by 15 minutes or by one day. You cannot put a task at a time that is over: the calendar shows the past with stripes.
- **No time yet:** the tasks and items without a time. A task of an earlier day that is not done is here too.
- **Done** in the calendar also finishes the item, and `zing done` also finishes the task.
- **Meetings:** select "This is a meeting" in a new task. A meeting takes time, but it is not a task. To add all your meetings at once, see [below](#add-the-meetings-of-another-calendar).

The calendar shows all 24 hours, and you can put a task at each time. Zingatia looks for free time only in your **working hours**. At
first, these are Monday to Friday, 9:00 to 17:00. Change the start, the end and the days on the Rules page. The time outside of them is
darker. Work that has a time already does not move. Saturday and Sunday are in the week when you work then, or when they have a block.
In the "Day" view, the arrows go to each day.

Zingatia leaves 90 minutes of each day empty for work that nobody planned, or a quarter of a day that is shorter than 6 hours. Only
urgent work can use these minutes.

**Goals** say what you want to finish this week. Each project has its own part in the window, and you can add several goals to each. Zingatia can keep 1.5 or 3 hours in the calendar for each goal. If you put other
work on this time, the goal moves to the next free time, and the page tells you. In a new week, the dashboard asks for your goals.
The goals of the last week that still have work are in the list already.

`zing plan` prints your plan of the next 7 days in the terminal.

## Add the meetings of another calendar

1. Export your calendar as a file with the end `.ics`. Google Calendar gives a `.zip` file: open it and take the `.ics` file.
2. In the calendar, select "Add meetings" and choose the file.

Zingatia adds the meetings of the next 3 months, also the ones that repeat. It reads the file one time and stores the title and the time.
It leaves out events without a clock time, such as a birthday, and it tells you how many.
A meeting of more than one day gets a block on its first day and on each work day after it.

An agent sees such a meeting as "Private meeting", with its time. See [privacy](privacy.md#the-defaults).

To get changes, export the file again and add it again. A meeting that moved or that was cancelled then changes in your plan too. If you
deleted a meeting in the other calendar, the new file does not name it, so remove it from your plan yourself. "Undo" reverses the last file.

## Look back at your week

- **Hot points:** what came in for you in the last 7 days, for each repository, tool and day. A dot shows that something was urgent. Select a square to see its items. An item that comes back on the same day counts one time.
- **Getting old:** the items that wait for you the longest.
- **Who waits for you:** the people who wrote to you in a message or a mail. GitHub, GitLab and Sentry are not in this list.
- **Your focus this week:** the hours in tasks of 1 hour or more, and the urgent items of the week. Select a day to open it.

The project at the top also selects what the reports show.

## What your agent found out

A coding agent can add a note to an item, for example the cause of an error. The note is next to the item in the Inbox and in the calendar,
with the name of the agent.

When you ask it to, an agent can also change your plan. The calendar then shows its last change with "Undo", such as "Claude Code moved
“Call the bank” to Thursday 14 January 2027, 09:00 to 10:00." The line goes away when you change the plan yourself.

An agent can also start a focus of at most 4 hours. You see it at the top of the app, and you can stop it there.

An agent can also add a project and move an item to a different one. "Undo" in the app reverses only your own last choice, so select the label of the
item to change it back.

All of this is off until you turn on "The agent can change items" on the Rules page. See [agents](mcp.md#let-the-agent-change-items).

## Select who can interrupt you

The Rules page has three choices for each line: at once, at my break, and in the digest. Zingatia uses the first of these that fits:

1. Your own rules, the newest first. "Make a rule" shows which items a rule fits before you save it.
2. The choice for the person who writes. It is for direct messages and mail, not for groups.
3. Your `rules.yaml`, or the default rules if you have no such file. See [rules](rules.md).

The app never changes `rules.yaml`. If you have this file, the page shows its rules, and you change them in the file.
A change applies to your saved items immediately. It does not open a finished item again, and `zingd` needs no restart.

- **One person, more names:** a person can have a different name in each tool. Select the logos next to the person to connect the names.
- **Tools:** a tool that is off gives no items, and `zingd` does not read it. Its old items stay saved.
- **Mail that needs no action:** mail from an address such as `no-reply@` or `notifications@` is for information only. "Not important"
  on a mail does the same for its sender. "Always show this sender" brings a sender back, for example your bank. A failed payment also
  comes from such an address, so select this for the senders that matter.
- **Breaks:** these are the same settings as in `zing ui`.

## Start it when you log in

The last page of the first setup asks you. To change it later, open Rules and use "Start Zingatia when I log in". Only the icon opens.

`zingd` and `zing watch` start at login by themselves, so the notifications come also without the icon. The switch writes the file
`~/.config/autostart/io.github.sepcy.zingatia.desktop`, or removes it.

## Known limits

- The app does not follow the calendar of another program. You add its file again to get the changes.
- On Wayland, the desktop decides where the small window opens. It can be away from the icon.
- GNOME shows no tray icons without an extension.
- The pages of `zing-app` load nothing from the internet. The app opens a port only for the login of Gmail, on `127.0.0.1`, until the login ends.
