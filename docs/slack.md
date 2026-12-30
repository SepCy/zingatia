# Slack

Zingatia reads these parts of one Slack workspace:

- Your unread direct messages, with one person or with a group.
- The messages of the last 3 days that mention you, in channels and in threads.
- All unread messages of the channels that you list.

It shows one item for each chat. It only reads: it never sends a message and never marks one as read.

## 1. Make your own Slack app

Zingatia has no shared app. Slack gives an app that a company makes for itself 50 history requests a minute.
Other apps outside the Slack Marketplace [get one a minute][limits].

1. Open <https://api.slack.com/apps?new_app=1> and select the choice with a [manifest][manifest].
2. Select your workspace and click "Next".
3. Select YAML. Replace the text with the content of
   [internal/adapter/slack/manifest.yaml](../internal/adapter/slack/manifest.yaml). Click "Next", then "Create".
4. Install the app to the workspace. Your workspace can ask an administrator to approve it first.
5. Open "OAuth & Permissions" and copy the "User OAuth Token". It starts with `xoxp-`.

A bot token (`xoxb-`) does not work: a bot cannot read your direct messages. The page of Slack can change,
so a name of a button can be different.

### The scopes

All scopes are user scopes that only read. The token can read everything that you can read, so keep it secret.

| Scope | Why |
| --- | --- |
| `channels:read`, `groups:read`, `im:read`, `mpim:read` | [List your chats][list] and [see what is unread][info] |
| `channels:history`, `groups:history`, `im:history`, `mpim:history` | [Read the messages][history] |
| `search:read` | [Find the mentions][search], also in threads |
| `users:read` | [Show names][users] and not IDs |

If you list no channel, you can remove `channels:history` and `groups:history` from the manifest.

## 2. Connect it

Run `zing add slack` and paste the token. In a copy of the repo, use the `.env` file:

```sh
SLACK_CHANNELS=ops,news
SLACK_TOKEN=
```

`SLACK_CHANNELS` has the names of channels that you are in, with commas between them. An ID such as
`C0123456789` also works. Start `zingd` again after a change, also when a channel gets a new name.

## Priority

With the default rules:

| Message | Signal | Lane |
| --- | --- | --- |
| A direct message from a person or a group | `to_me` | For you |
| A message with `@you` | `mentions_me` | For you |
| A direct message from an app | none | For information |
| A listed channel, `@here`, `@channel` or the name of a user group | none | For information |

`container` is the chat, for example `Ana` or `#ops`, so [a rule](rules.md) can change the lane of one channel.

## Limits

- **Many direct messages.** Each chat needs its own request, so one poll checks at most 40. One half goes to
  your most active chats, and the other half goes in turns. With 100 chats, a message in a quiet chat can
  arrive 4 polls later.
- **Channels without a read state.** Slack promises the [read state][info] for direct messages only. When
  Slack does not give it for a channel, Zingatia shows the messages of the last 24 hours after your own last one.
  The title then says `new`, not `unread`.
- **Mentions in threads.** Slack does not say if you read a thread. The item stays for 3 days, or until you
  use `zing done`.
- **The search.** Slack calls [`search.messages`][search] a legacy method and recommends a newer one. The
  filters of your Slack search also change its results.
- **Threads.** Zingatia shows a reply in a thread only when it mentions you.
- **One workspace.** For a second one, Zingatia has no setting yet.

When Slack asks Zingatia to wait, [Zingatia waits][rates].

[history]: https://docs.slack.dev/reference/methods/conversations.history
[info]: https://docs.slack.dev/reference/methods/conversations.info
[limits]: https://docs.slack.dev/changelog/2025/05/29/rate-limit-changes-for-non-marketplace-apps
[list]: https://docs.slack.dev/reference/methods/users.conversations
[manifest]: https://docs.slack.dev/app-manifests/configuring-apps-with-app-manifests
[rates]: https://docs.slack.dev/apis/web-api/rate-limits
[search]: https://docs.slack.dev/reference/methods/search.messages
[users]: https://docs.slack.dev/reference/methods/users.info
