# Telegram

Zingatia reads the unread messages of every private chat, the groups where a message mentions
you, and the chats that you list. It shows one item for each chat with unread messages. It never
sends a message, never marks a chat as read and never joins a chat.

Zingatia logs in as you, not as a bot. A bot cannot read your chats.

## 1. Get the app id and the app hash

1. Go to <https://my.telegram.org> and log in with your phone number. Telegram sends the code to
   your Telegram app.
2. Click "API development tools". Do not click "Delete account": it deletes your account.
3. Fill in the form. App title: `Zingatia`. Short name: `zingatia`. Platform: Desktop. Leave the
   URL empty. Click "Create application".
4. Copy the `api_id` and the `api_hash`. `zing add telegram` asks for them, saves them and starts the login. In a copy of the
   repo, put them in the `.env` file. Keep the hash secret:

```sh
TELEGRAM_APP_HASH=0123456789abcdef0123456789abcdef
TELEGRAM_APP_ID=1234567
```

## 2. Log in

`zing add telegram` starts the login by itself after the values. To log in again later, run this command:

```sh
zing auth telegram
```

In a copy of the repo, use `make zing ARGS="auth telegram"`. Run this command in a terminal. Zingatia asks for three things:

1. Your phone number, with the country code (`+255712345678`).
2. The code that Telegram sends to your Telegram app.
3. Your two-step verification password, if you set one. The terminal does not show it.

Zingatia keeps the login in the file `telegram.session`, next to the database. The folder is
`~/.local/share/zingatia`, or `.data` in a copy of the repo. Only you can read this file (mode 0600). To log out, end the session in Telegram (Settings, Devices) and delete the
file.

## 3. Choose the chats

By default, Zingatia reads these chats without a list:

- Each private chat with a person that has unread messages. Bots, deleted accounts, your Saved
  Messages and the Telegram service account are not included.
- Each group with an unread message that mentions you or replies to you.

Zingatia never adds a channel by itself. To read a channel, or all unread messages of a group,
put the chat in `TELEGRAM_CHATS`.

`TELEGRAM_WATCH` sets which chats Zingatia reads without a list:

```sh
TELEGRAM_WATCH=private,mentions
```

- `private,mentions` is the default. `private` or `mentions` alone reads only that part.
- `listed` reads only the chats in `TELEGRAM_CHATS`.

A chat that is in `TELEGRAM_CHATS` and also a private chat or a group with a mention gives one
item, not two.

### List the chats

Find the chats with these commands. They read your chat list only, not the messages. The first
lists your newest 30 groups and channels; the second searches all chats, people too, by name:

```sh
zing telegram chats
zing telegram chats ana
```

In a copy of the repo, use `make zing ARGS="telegram chats ana"`.

The first column is the value for `TELEGRAM_CHATS`. Put the chats in `TELEGRAM_CHATS`, with commas
between them. Then restart `zingd`: run `systemctl --user restart zingd`, or `make down up` in a copy
of the repo.

```sh
TELEGRAM_CHATS=@ana,team_chat,-1001234567890
```

- A public username, with or without `@`.
- A numeric id for a chat without a username. Telegram Web shows the id in the address bar
  (`#-1001234567890`). Users have positive ids. Groups and channels have negative ids.

To find the access key of a numeric id, Zingatia reads your chat list one time.

The source starts when the session file is there and `TELEGRAM_APP_ID` and `TELEGRAM_APP_HASH`
have values. `TELEGRAM_CHATS` can be empty. With `TELEGRAM_WATCH=listed`, the source also needs
`TELEGRAM_CHATS`.

When a setting has a wrong value, for example `TELEGRAM_WATCH=channels` or a `TELEGRAM_APP_ID`
that is not a number, the source does not start. Each poll then fails: the zingd log gives the
setting and the values that you can use, and `zing count` shows `telegram` as a failing source.
Correct the value and restart `zingd`.

## Privacy

Zingatia reads the unread messages of every private chat, the unread messages of the groups where
a message mentions you, and the unread messages of the chats in `TELEGRAM_CHATS`. It reads nothing
else. To find these chats, it reads your chat list: the name, the unread count and the number of
mentions of each chat. It does not read the messages of the other chats. It reads only, and the
messages stay unread in Telegram.

## What an item shows

The preview of an item holds the last 5 unread messages of the chat, the oldest first. Each
message starts with the sender and the time (`Ana, 09:41: text`). A message from an earlier day
also shows the day: the day name for the last 6 days (`Ana, Thu 13:19: text`), the date before
that (`Ana, 12 Dec 13:19: text`), and the year for a message from an earlier year. "Today" is the
day of your computer when zingd reads the chat. When the chat has more unread messages, a first
line gives their number. A message without text, such as a photo or a sticker, shows the kind of
media (`(photo)`). Zingatia reads these messages in the same request that it uses for the unread
count and the mentions, so the preview adds no request.

In a group, a message that mentions you or replies to you can be older than the last 5 messages.
Then the preview shows it first, under the line `Mentions you:`, and the next line gives the number
of the other messages that it does not show. Zingatia looks for the mention in the messages that
it read for the preview. For a group that is not in `TELEGRAM_CHATS` and has more than 50 unread
messages, it can send one more request (see Flood waits).

### Groups with topics

A group with topics (a forum) keeps a separate read state for each topic. The unread count of the
group stays high after you read the topics, so Zingatia reads the topics instead:

- Only topics with unread messages count. When all topics are read, the group gives no item.
- The title names the topic, `Harbour Team: 2 unread in General`, or the number of topics,
  `Harbour Team: 5 unread in 2 topics`.
- The preview shows at most 5 unread messages in total, the topic with the newest message first.
  Each topic starts with the line `In <topic>:`, and its messages come oldest first.
- A group outside `TELEGRAM_CHATS` gives an item only when a topic has an unread mention. When
  the preview does not show the mention, its first line names the topic
  (`A message in Design mentions you.`).
- With one topic, the link opens the topic: `https://t.me/c/<id>/<topic id>`.

The link of an item opens the chat:

- A chat with a public username: `https://t.me/<username>`.
- A private channel or supergroup: `https://t.me/c/<id>`. This link works only for members.
- A basic group, or a person without a username: `https://web.telegram.org/a/#<id>`. Telegram
  has no `t.me` link for these chats, and Telegram Desktop does not open `t.me/c` for them. This
  link opens the chat in Telegram Web, so you must log in to Telegram Web one time.

## Priority

- A private chat gives "For you".
- A group gives "For you" when an unread message mentions you or replies to you.
- Other groups and all channels give "For information".

## Risk

The session file gives full access to your Telegram account. A person with this file can read
and send messages as you. Zingatia uses it only to read, but the file itself has no limit.

- Do not copy the file to other computers. Do not commit it.
- Do not share the data folder or a backup of it.
- If you think that a person has the file, end the session in Telegram (Settings, Devices).

Telegram watches all accounts that log in with an unofficial program, to prevent abuse. Zingatia is
such a program. Telegram can block an account that breaks its
[rules](https://core.telegram.org/api/obtaining_api_id). Zingatia only reads, and it obeys the limits,
but it cannot promise what Telegram does.

## Flood waits

Telegram can ask a client to wait before the next request. Zingatia obeys. The poll stops with an
error and the next poll waits for the time that Telegram gives.

Each poll keeps the number of requests low:

- One request reads the first 100 chats of your chat list, newest first. The poll reads the next
  100 chats only when the last 100 had a private chat or a mention to read. It reads at most 300
  chats in a poll. The chat list is newest first, so a chat after 100 read chats is old.
- One request reads the chats in `TELEGRAM_CHATS` that are not in that part of the list. The poll
  does not send this request when there is no such chat.
- One request for each chat with unread messages reads the messages, at most the last 50.
- One more request finds the mention in a group that is not in `TELEGRAM_CHATS`, only when the
  group has more than 50 unread messages and none of the last 50 mentions you.
- A group with topics and unread messages uses other requests. One request reads the first 100
  topics, the most recent first. Then one request for each topic with unread messages reads them,
  until the preview has 5 messages. Thus a group with topics uses 1 to 6 requests, and a group
  where you read all topics uses 1.

With `TELEGRAM_WATCH=listed`, the poll does not read the chat list.
