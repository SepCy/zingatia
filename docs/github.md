# GitHub

Zingatia reads your unread GitHub notifications. It shows one item for each thread, such as an issue
or a pull request. It only reads: it never marks a thread as read.

## 1. Log in

Run this command:

```sh
zing add github
```

`zing` shows a code and opens a page of GitHub. Type the code, then click "Authorize". Zingatia asks for the
scope `notifications` only. The login is in `~/.local/share/zingatia/github.token`. To remove the access, open
<https://github.com/settings/applications>.

If the login does not work, `zing` offers a token in the same run. For GitHub Enterprise Server, see
[A company server](#a-company-server).

## 2. Or make a token

GitHub gives the notifications [only to a classic token][notifications]. A fine-grained token does not
work, also with all permissions.

1. Open <https://github.com/settings/tokens>. Click "Generate new token", then "Generate new token (classic)".
2. Give it a name, for example `Zingatia`, and an expiration date.
3. Select the scope `notifications` only. Do not select `repo`: it can write to your repositories.
4. Click "Generate token" and copy the token.
5. If your organization uses SAML single sign-on, [authorize the token][token] for the organization. An
   organization can also block classic tokens.

The scope `notifications` is the smallest one, but [it is not read-only][scopes]. It can also mark a
thread as read and change what you watch. Zingatia does not do this. The scope cannot read your code.

## 3. Connect the token

Run `zing add github` and paste the token. In a copy of the repo, use the `.env` file:

```sh
GITHUB_NOTIFICATIONS_TOKEN=
GITHUB_URL=https://github.com
```

Zingatia does not read `GITHUB_TOKEN`. Other programs use that name, often with a token that can write.

## A company server

`zing add github` does not ask for a server: it uses github.com. For GitHub Enterprise Server:

1. Open the settings file (`~/.config/zingatia/env`, or `.env` in a copy of the repo).
2. Add the address of your server, for example `GITHUB_URL=https://github.example.com`.
3. Run `zing add github`. It uses this address and asks for a classic token of that server.

Zingatia then reads `<address>/api/v3`. The browser login works only on github.com.

## Priority

GitHub gives a reason for each thread. With the default rules:

| Reason | Signal | Lane |
| --- | --- | --- |
| `assign` | `assigned_to_me` | For you |
| `mention` | `mentions_me` | For you |
| `review_requested`, `approval_requested` | `review_requested` | For you |
| `team_mention` and all others | none | For information |

GitHub gives one reason for a thread, not all of them. `container` is the repository, for example
`acme/shop`, so [a rule](rules.md) can change the lane of one repository.

## What an item does not show

The notification has the title, the repository, the reason and the type. It does not have the author or
the text. To read them in a private repository, the token needs the scope `repo`, which can also write.
Thus Zingatia does not read them. Press Enter to open the page.

## How often Zingatia asks

- GitHub tells Zingatia how long to wait (`X-Poll-Interval`, usually 60 seconds). Zingatia obeys, also when
  `ZINGATIA_INTERVAL` is shorter.
- Zingatia asks only for changes (`If-Modified-Since`). When nothing is new, GitHub answers 304.
- Every 15 minutes, Zingatia reads the full list. Thus a thread that you read on GitHub can stay in `zing`
  for 15 minutes.
- It reads the newest 500 threads.

`zing doctor` and `zing add` make one request at once. They do not wait.

[notifications]: https://docs.github.com/en/rest/activity/notifications
[scopes]: https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps
[token]: https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens
