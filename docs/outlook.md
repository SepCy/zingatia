# Outlook

Zingatia reads the unread mail in your Outlook inbox. It shows one item for each unread mail. It
never sends mail, never marks mail as read and never moves mail. It works with personal accounts
(outlook.com, hotmail.com, live.com) and with work or school accounts (Microsoft 365).

Zingatia uses Microsoft Graph with three permissions only:

- `Mail.Read`: read your mail.
- `User.Read`: read your name and address, to find the mail that is to you.
- `offline_access`: keep the login, so that you do not log in again each hour.

## 1. Register the app

You do this one time. An app must be in a directory (also called a tenant). A work or school account
has one. Since June 2024, a personal account also needs one: make a
[free Azure account](https://azure.microsoft.com/free) first. Azure can ask for a payment card. The
registration itself needs no paid service.

1. Go to <https://entra.microsoft.com> and log in.
2. Open "Entra ID", then "App registrations", and click "New registration".
3. Type the name "Zingatia".
4. Select the supported account types. Microsoft uses different names for them on different pages:
   - Personal account only: "Personal accounts only".
   - Work account only: "Single tenant only".
   - Both: "Any Entra ID Tenant + Personal Microsoft accounts".
5. If the page has a "Redirect URI" field, leave it empty. Click "Register".
6. Copy the "Application (client) ID".
7. Open "Authentication". In the "Settings" tab or under "Advanced settings", turn on
   "Allow public client flows". Click "Save".
8. Open "API permissions". Click "Add a permission", then "Microsoft Graph", then "Delegated
   permissions". Select `Mail.Read`, `offline_access` and `User.Read`.

Zingatia needs no client secret and no certificate.

Some work accounts need the consent of an administrator for `Mail.Read`. If the login stops
with a message about consent, ask your administrator.

`zing add outlook` asks for the id, saves it and starts the login. In a copy of the repo, put it in the `.env` file:

```sh
OUTLOOK_CLIENT_ID=00000000-0000-0000-0000-000000000000
OUTLOOK_TENANT=common
```

`OUTLOOK_TENANT` must agree with the account types of step 4:

- `common`: personal accounts and work accounts.
- `consumers`: personal accounts only.
- `organizations`, or the id of your directory: work accounts only.

## 2. Log in

`zing add outlook` starts the login by itself after the values. To log in again later, run this command:

```sh
zing auth outlook
```

In a copy of the repo, use `make zing ARGS="auth outlook"`.

Zingatia shows an address and a code. Open the address in a browser on any computer or phone.
Type the code and log in. Zingatia waits until you finish, then saves the login.

The computer with Zingatia needs no browser. Zingatia uses no redirect.

The source starts when the token file is there and `OUTLOOK_CLIENT_ID` has a value.

## 3. What Zingatia reads

- The 50 newest unread mails in the inbox. If you have more, Zingatia shows the 50 newest and
  keeps the other items open.
- For each mail: the subject, the sender, the recipients, the first lines (preview), the link
  to the mail and the mail headers.

## Priority

- `to_me` is true when your address is in the "To" line. Zingatia reads your address from your
  profile (`mail` or `userPrincipalName`). If Microsoft does not give the profile, `to_me` stays
  false. A login from before `User.Read` was added gets no profile: run `zing auth outlook` again.
- `bulk` is true when Outlook puts the mail in "Other" (Focused Inbox), or when the mail has a
  `List-Unsubscribe` header.

## Risk

Zingatia keeps the login in the file `outlook.token`, next to the database. The folder is
`~/.local/share/zingatia`, or `.data` in a copy of the repo. Only you can read this file (mode 0600). The file holds a refresh token. A person with this file can read all your mail
until the token stops. The token cannot send mail or change mail.

- Do not copy the file to other computers. Do not commit it.
- Do not share the data folder or a backup of it.
- Microsoft changes the refresh token after each use. Zingatia saves the new token each time.

To log out, delete the file. To stop all access, remove Zingatia in your account:

- Personal account: <https://account.live.com/consent/Manage>.
- Work account: <https://myapps.microsoft.com>, then "Manage your apps".

If Microsoft does not accept the saved login, Zingatia asks you to run `zing auth outlook` again.

## Throttling

Microsoft Graph can ask a client to wait (status 429 or 503). Zingatia obeys. The poll stops with
an error and the next poll waits for the time that Microsoft gives.
