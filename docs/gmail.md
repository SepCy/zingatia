# Gmail

Zingatia reads the unread mail in your Gmail inbox. It shows one item for each unread mail, up to
50, newest first. It never sends mail, never marks mail as read and never moves mail.

Zingatia uses the Gmail API with the `gmail.readonly` scope. This scope can read all your mail,
but it cannot change or send mail. Zingatia does not use IMAP: an app password for IMAP gives
full access to the account.

## 1. Make the OAuth client

You make your own OAuth client in Google Cloud. Zingatia has no shared client.

Google has a "Personal mode" for an app that only you use. It needs no review, and its login does
not stop after 7 days.

1. Log in to Google with the account whose mail you want to read. No other account can use this client.
2. Open the [Personal mode page](https://console.cloud.google.com/auth/overview/personal). Use a new
   project.
3. Set the application type to "Desktop app". The name is only a label, for example "Zingatia".
   Leave "Use this client for an AI-powered agent" off. Accept the policy and click "Continue".
4. Copy the client ID and the client secret. Google shows the full secret only one time.
5. Open the [Gmail API page](https://console.cloud.google.com/apis/library/gmail.googleapis.com).
   Select the same project at the top of the page, then click "Enable".
6. Run `zing add gmail`. It asks for the two values, saves them and starts the login. In a copy of the repo, use the `.env` file:

```sh
GMAIL_CLIENT_ID=123456789012-abc.apps.googleusercontent.com
GMAIL_CLIENT_SECRET=GOCSPX-abcdefghijklmnop
```

### Without Personal mode

If Google does not offer Personal mode to you, make the client by hand:

1. Go to <https://console.cloud.google.com> and make a project, for example "Zingatia".
2. Open "APIs & Services", then "Library". Find "Gmail API" and click "Enable".
3. Open "Google Auth platform". If it is not configured, click "Get started".
   - Give the app a name and your email address. Set the audience to "External".
   - In "Audience", add your Gmail address as a test user.
   - In "Data Access", click "Add or remove scopes". Add
     `https://www.googleapis.com/auth/gmail.readonly`.
4. Open "Clients" and click "Create client". Set the application type to "Desktop app".
5. Read [the 7-day limit](#the-7-day-limit).

## 2. Log in

`zing add gmail` starts the login by itself after the values. To log in again later, run this command:

```sh
zing auth gmail
```

In a copy of the repo, use `make zing ARGS="auth gmail"`.

1. Zingatia shows an address. Open it in a browser on the same computer.
2. Log in to Google and accept the access. Without Personal mode, Google shows a warning that the
   app is not verified. This is your own app, so you can continue.
3. Google sends the browser back to `http://127.0.0.1:8085/`. The page tells you to go back to
   the terminal.

`zing` listens on `127.0.0.1` only, so no other computer can send a login. Another program on port
8085 stops the login. Stop that program first.

With `make`, `zing` runs in Docker. For this command only, `make` publishes port 8085 on `127.0.0.1`
of your computer. `compose.yaml` sets `ZINGATIA_LOGIN_HOST` to `0.0.0.0` for the `dev` service,
because the published port reaches the container on its own network address.

Zingatia keeps the refresh token in the file `gmail.token`, next to the database. The folder is
`~/.local/share/zingatia`, or `.data` in a copy of the repo. Only you can read this file (mode 0600).
Zingatia never shows the token and never writes it to a log.

The source starts when the token file is there and the two `GMAIL_` keys have values.

## The 7-day limit

This limit is only for a client without Personal mode. While the app has the status "Testing", Google
stops the refresh token after 7 days. Then each poll fails with this message: "Google refused the saved
login. Run zing auth gmail again."

You can do one of these two things:

- Run `zing auth gmail` again each week. zingd reads the new token on the next poll.
- In "Audience", click "Publish app". The status changes to "In production", which does not have this
  limit. Google continues to show the warning at each login.

## Priority

- Bulk mail is mail from a mailing list, or mail in the Promotions, Social or Updates tab.
- Automatic mail comes from an address such as `no-reply@` or `notifications@`.
- A mail that is not bulk or automatic and has your address in To gives "For you".
- All other mail gives "For information".

Your address comes from your Google profile. You do not write it in the settings.

## Risk

The token file can read all the mail in your account. A person with this file and your client
secret can read your mail until you remove the access.

- Do not copy the file to other computers. Do not commit it.
- Do not share the data folder, a backup of it, or the settings file.
- To log out, delete the file. Then remove "Zingatia" from your Google account: go to
  <https://myaccount.google.com/connections> and remove the access.
- If you think that a person has the file, remove the access at once.
