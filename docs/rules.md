# Rules

Rules set the priority of each item. Zingatia has default rules. You can replace them with your
own file. You do not need Go for this.

## Where Zingatia reads the rules

1. When `ZINGATIA_RULES` has a path, Zingatia reads that file. If the file is missing, Zingatia
   stops with an error.
2. Otherwise Zingatia reads `rules.yaml` next to the database. This is
   `~/.local/share/zingatia/rules.yaml`, or `.data/rules.yaml` in a copy of the repo.
3. If that file is missing, Zingatia uses the default rules.

Your file replaces all of the default rules. It does not add to them. To start, copy
[the default rules](#the-default-rules) to this file and change them.

`zingd` reads the rules when it starts. After you change the file, run `systemctl --user restart zingd`,
or `make down up` in a copy of the repo.
If the file has an error, `zingd` stops and shows the file, the line, the rule and the field.

A [reminder](usage.md#reminders) is always for you. No rule changes this.

Your choices on the Rules page of [the desktop app](desktop.md) come before all of these rules.

## The format

The file is a list of rules. Each rule has three fields:

| Field | What it does |
| --- | --- |
| `name` | A short name. Each rule must have a different name. `zing explain` shows it. |
| `when` | The fields that an item must have. All of them must match. |
| `priority` | `urgent`, `for_you` or `fyi`. |

Zingatia reads the rules from the top. The first rule that matches gives the priority. If no
rule matches, the priority is `fyi`. A rule without `when` matches all items, so put it last.

```yaml
- name: regressed on production
  when: {env: production, regressed: true}
  priority: urgent
```

## Fields in `when`

Rules read only fields that the source API gives. Rules cannot read the title or the body,
because other people write that text.

| Field | Value | Example |
| --- | --- | --- |
| `assigned_to_me` | `true` or `false` | A GitLab to-do assigns the issue to you. |
| `author` | text | A GitLab user name (`ana`), or a mail sender (`Ana <ana@example.com>`). |
| `automatic` | `true` or `false` | The address of the sender is one of a program, such as `no-reply@` or `notifications@`. |
| `bulk` | `true` or `false` | The mail has a List-Unsubscribe header. |
| `container` | text | The Sentry project, the GitLab project, the GitHub repository, `inbox`, the chat name. |
| `env` | text | `production`, `staging` |
| `first_seen` | `true` or `false` | The error is new. |
| `kind` | text | `error`, `issue`, `message` |
| `mentions_me` | `true` or `false` | Somebody mentions you. |
| `regressed` | `true` or `false` | A resolved error occurs again. |
| `review_requested` | `true` or `false` | Somebody asks you for a review. |
| `source` | text | `github`, `gitlab`, `gmail`, `jmap`, `outlook`, `sentry`, `slack`, `telegram` |
| `to_me` | `true` or `false` | The To field of the mail has your address. |

A text value must be equal to the field. Upper case and lower case are different.

## The age of an item

`updated_within` matches an item that changed in the given time, for example `12h` or `3d`. An
older item does not match the rule. Zingatia applies the rules again after each poll, so an item
moves to `fyi` when it gets old, also when its source does not send it again.

```yaml
- name: mentions me
  when: {mentions_me: true, updated_within: 3d}
  priority: for_you
```

## "And", "not" and "or"

- **And**: put the fields in one `when`. `{to_me: true, bulk: false}` means "to me and not bulk".
- **Not**: use `false` for a flag. A text field has no "not". Put a rule for that value above
  the general rule.
- **Or**: write one rule for each choice. The first rule that matches gives the priority.

## The default rules

```yaml
- name: regressed on production
  when: {env: production, regressed: true, updated_within: 3d}
  priority: urgent

- name: new on production
  when: {env: production, first_seen: true, updated_within: 3d}
  priority: for_you

- name: assigned to me
  when: {assigned_to_me: true, updated_within: 3d}
  priority: for_you

- name: mentions me
  when: {mentions_me: true, updated_within: 3d}
  priority: for_you

- name: review requested
  when: {review_requested: true, updated_within: 3d}
  priority: for_you

- name: mail to me
  when: {automatic: false, bulk: false, to_me: true, updated_within: 3d}
  priority: for_you

- name: everything else
  priority: fyi
```

## Examples

Make each error in the `payments` project urgent:

```yaml
- name: payments errors
  when: {container: payments, kind: error}
  priority: urgent
```

Keep GitLab to-dos from a bot at `fyi`. Put this rule above "assigned to me":

```yaml
- name: build bot
  when: {author: ci-bot, source: gitlab}
  priority: fyi
```

## See why an item has its priority

```sh
zing explain SHOP-2AF
```

`zing explain` shows the fields that the rules read, and the rule that gives the priority. You can
give the full key or a part of the key, for example `SHOP-2AF` or `!123`. If the part is in more
than one key, `zing explain` lists the keys.
