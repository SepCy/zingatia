# Set up Zingatia

You need the two programs, `zing` and `zingd`, in a folder of your `PATH`. See [install](install.md).
Run this command in a terminal:

```sh
zing init
```

It does these steps:

1. It shows a list of the tools. Type the numbers of the tools that you use, for example `1 4`. One is
   sufficient, and you can add more later.
2. It connects each tool. It saves a tool as soon as Zingatia can read it, so Ctrl+D or Ctrl+C later does not
   remove it.
3. It asks one time if Zingatia can run in the background with desktop notifications. Press Enter for yes.
4. It shows each tool when it answers, for example `Sentry: 75 items.`, and then your list. The first poll can
   take some minutes. To see the list before all tools answer, press Enter. After `zing add`, it waits only for
   the new tool.

To connect one more tool later, run this command:

```sh
zing add
```

To connect one tool by its name, give the name, for example:

```sh
zing add gitlab
```

The names are `gitlab`, `sentry`, `fastmail`, `github`, `slack`, `telegram`, `gmail` and `outlook`.
Use `zing add` again to change a tool: press Enter to keep an old value. When Zingatia already runs in the
background, `zing add` starts it again with the new settings. A `zingd` can also run outside the
service, for example in Docker or in a terminal. Then `zing` does not start a second one. Start that `zingd` again yourself.
A second `zingd` on the same data stops at once with an error.

## How each tool connects

| Tool | How | Access |
| --- | --- | --- |
| GitHub | "Authorize" in the browser. A company server: a classic token, see [docs/github.md](github.md) | `notifications` |
| GitLab | "Authorize" in the browser. A company server: a token on `<your GitLab>/-/user_settings/personal_access_tokens` | `read_api` |
| Sentry | "Authorize" in the browser. If you have more than one organization, press Enter for all of them or type numbers. A company server: a personal token on `<your Sentry>/settings/account/api/auth-tokens/` | `event:read`, and `org:read` to find the organization |
| Fastmail | A token on <https://app.fastmail.com/settings/security/tokens>, type JMAP | "Read-only access" and "Email" |
| Slack | Your own app, from a page with the settings of Zingatia. See [docs/slack.md](slack.md) | The user scopes of the manifest |
| Telegram | Your own app ID, then a login with a code. See [docs/telegram.md](telegram.md) | Telegram has no read-only access |
| Gmail | Your own Google client, then a login in the browser. See [docs/gmail.md](gmail.md) | `gmail.readonly` |
| Outlook | Your own app at Microsoft, then a login with a code. See [docs/outlook.md](outlook.md) | `Mail.Read`, `User.Read`, `offline_access` |

For GitLab and Sentry, `zing` first asks if your company has its own server. Press Enter for no.
For GitHub, `zing` does not ask: few companies have their own GitHub server. To use one, put `GITHUB_URL` with its
address in the settings file, then run `zing add github`. See [docs/github.md](github.md#a-company-server).
The browser login works only on github.com, gitlab.com and sentry.io, so a company server always uses a token.
When a browser login fails, `zing` offers a token in the same run.

`zing` opens each page in your browser and also shows its address. On a computer without a browser, for
example over SSH, open the address on another computer. The browser login shows a code: type it on the
page if the page asks for it. To use a token instead, press Ctrl+C while `zing` waits.

The terminal does not show a token while you type or paste it. If a token can do more than read, `zing`
saves it and shows a warning.

If a page has moved, look for it in the menus:

- GitLab: your avatar, "Edit profile", "Access", "Personal access tokens". An older GitLab has the
  button "Add new token" and no "Legacy token". A GitLab token stops after at most 365 days by default.
- Sentry: "Account Settings", "Developer Settings", "Personal Tokens". You cannot change the access
  of a token later. An organization token does not work, because it has only the scope `org:ci`.
- Fastmail: "Settings", "Privacy & Security", "Connected apps & API tokens", "Manage API tokens". The
  Basic plan has no API tokens. Fastmail has a login in the browser too, but its access can also change
  mail. The token can only read, so Zingatia uses the token.

## Where you see the notifications

They appear on the desktop of the computer that runs `zing watch`, like those of your other programs.
Urgent items come at once. The others wait for your next break or for the digest. See
[notifications](notifications.md).

## The settings file

The settings are in `~/.config/zingatia/env` (or `$XDG_CONFIG_HOME/zingatia/env`). Each line is
`NAME=value`. Only you can read the file (mode 0600). You can change it in an editor, and
`zing init` and `zing add` keep your comments and your other settings. `.env.example` in the repo has all the names.

The browser logins are not in this file. They are in `~/.local/share/zingatia`, for example
`gitlab.token`, with mode 0600. A token in the settings file wins over a browser login.
To use your own app, put `ZINGATIA_GITHUB_CLIENT_ID`, `ZINGATIA_GITLAB_CLIENT_ID` or `ZINGATIA_SENTRY_CLIENT_ID` in the file.
The login file keeps the client ID of its login. So a later change of the setting does not break it.

- `SENTRY_ENVIRONMENT`: `zing` uses `production`. If an organization does not have it, `zing` reads all its environments.
  To read all environments yourself, write `SENTRY_ENVIRONMENT=` with no value. The default rules make an error
  that came back urgent only from the environment `production`.
- `SENTRY_ORG`: one organization, or more with a comma between them, for example `SENTRY_ORG=acme,shop`.
- `TELEGRAM_CHATS` and `TELEGRAM_WATCH`: see [docs/telegram.md](telegram.md).
- `ZINGATIA_AGENT_HIDE` and `ZINGATIA_AGENT_SHARE`: what an agent can see. See [privacy](privacy.md).
- `ZINGATIA_AGENT`: the agent that the key `c` starts. See [agents](mcp.md#start-an-agent-from-the-list).

A variable in the environment wins over the file. In a copy of the repo, `make` and `bin/zing` read
the `.env` file of the repo. Change that file there. Do not use `zing init` or `zing add`.

## zing doctor

`zing doctor` shows one line for each check:

- `OK`: this part works.
- `WARNING`: this part works, but you can improve it. For example, a GitLab token can also write.
  Or you have two agents, and you did not choose one for the key `c`. A tool that asks Zingatia to wait
  is also a warning. You do nothing then: `zingd` tries again at the next poll.
- `PROBLEM`: this part does not work. The line tells you what to do.

It checks the settings file, the rules and the database. It also checks `zingd` and its last poll, each source,
and the agent for the key `c`.
It reads each source one time and does not change your items. It never shows a token. The exit status
is 1 when there is a problem, so a script can use it.
