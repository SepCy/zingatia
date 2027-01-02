# Roadmap after the first release

The order puts the work with the most use first. Each step is one branch with its own tests.

## 1. Faster GitLab polls

**Problem:** each poll asks for the details of every merge request, 10 at a time. With 280 merge
requests, this is 28 requests, and a poll takes more than a minute. A slow source also delays the others.

- Keep the details in memory, like the Sentry source does. Ask again only when `updated_at` of the
  merge request changes.
- First check whether a pipeline that ends changes `updated_at`. If it does not, ask again for the merge
  requests that are urgent or for you.
- Poll the sources at the same time, so a slow source does not delay an urgent item of another one.

**Done when:** a poll without changes makes only the to-do requests, and takes less than 15 seconds.

**Status:** built. GitLab does not move `updated_at` when a pipeline ends. So each poll also asks for
the merge requests that are urgent or for you, 10 in one request. The time needs a check with a real account.

## 2. GitHub

- Read `GET /notifications`. Obey the `X-Poll-Interval` header, and send `If-Modified-Since`: GitHub
  then answers 304 when nothing is new.
- Map `reason` to the signals: `assign`, `mention`, `review_requested`. The rules then work without changes.
- Token: a classic token with the scope `notifications`. The GitHub docs say that no other type works.
  See [github.md](github.md).

**Done when:** an assigned issue, a mention and a review request each arrive in the correct lane.

## 3. Slack

- Each user makes an internal Slack app from a manifest in this repo, with read-only scopes. Slack
  limits other apps that are not in its Marketplace to one history request a minute.
- Read direct messages, mentions and the channels that the user lists, like the Telegram source.
- Token: a user token. The docs promise the unread count for direct messages only, so mentions come
  from the search. See [slack.md](slack.md). Check this with a real workspace.

**Done when:** a direct message and a mention arrive, and a channel that is not listed does not.

## 4. zsh

- `integrations/zsh/zing.zsh` uses `preexec` and `precmd`, which zsh has for this purpose.
- It uses the same patterns and the same tests as the bash add-on.

**Done when:** the tests of the bash add-on pass in zsh.

**Status:** built. `make test` runs the same tests in bash and in zsh 5.9.

## 5. MCP server

- `zing mcp` offers `list_items`, `get_item`, `get_plan`, `add_note`, `done` and `snooze` through stdin and stdout, with the
  official Go SDK. `done` and `snooze` are off until the user turns them on.
- Tools for the plan and its goals, such as `add_task` and `undo_plan`, are off in the same way. So are the tools for projects and focus, such as `set_project` and `set_focus`.
- Text from other people goes in a labelled field, as in `zing --json`.

**Done when:** Claude Code and one other agent can list and read items.

**Status:** built, see [agents](mcp.md). The check with Claude Code and one other agent is open.

## 6. macOS

- Add a second sender to `notify`. Then an interface makes sense, because there are two implementations.
- Start with `osascript`, which shows a notification without a click action. A click action needs a
  signed app or a helper program, so decide that later.
- Read the idle time with `ioreg`, and start the programs with `launchd`.
- A person with a Mac must test this. Docker cannot.

**State:** the code is ready and passes the tests on Linux and on a Mac of GitHub. A person installed it on a Mac. The test of the notifications is open.

**Done when:** an urgent item, a break and the digest each show a notification on a real Mac.

## Later

Away pings, resume cues, quiet hours, Jira, Linear, meeting transcripts and the team edition.
