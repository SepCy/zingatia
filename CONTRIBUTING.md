# Contribute to Zingatia

Thank you for your help. For a large change, open an issue first, so that we can agree on the idea.

Report a security problem in private. See [SECURITY.md](SECURITY.md).

Please follow the [code of conduct](CODE_OF_CONDUCT.md).

## Set up

You need Docker with Compose, git, make, bash and Python 3. Go runs in a container.

```sh
git clone https://github.com/sepcy/zingatia.git
cd zingatia
make test
```

The tests need no token and no account. [Run from the source code](docs/from-source.md) explains how
to use your own data.

| Command | What it does |
| --- | --- |
| `make` | List all targets |
| `make fmt` | Format the Go files |
| `make lint` | Check the format and run `go vet` |
| `make release` | Build the release archives into `dist/` |
| `make test` | Run the Go tests and the shell tests |
| `make shell` | Open a shell in the Go container |
| `make vuln` | Look for known security problems in the dependencies |

## Before you open a pull request

1. Read the coding standards in [AGENTS.md](AGENTS.md). They apply to people and to agents.
2. Add a test for each change in behaviour.
3. Run `make lint test`.
4. Read your diff. It must not contain a token, a real name, a real message or a company name.

Write all text that users read in simple English: active voice, and at most 20 words in a sentence.
A test checks the messages in the Go code.

## Write an adapter

An adapter reads one source and gives a list of items. It is a type with the two methods of
`adapter.Source` in [internal/adapter/adapter.go](internal/adapter/adapter.go):

- `ID` gives the short name of the source, for example `sentry`.
- `Poll` gets the cursor of the last poll. It gives the items and the next cursor.

[internal/adapter/sentry/sentry.go](internal/adapter/sentry/sentry.go) is a good example for a source with an API token.

1. Make `adapter/<name>/<name>.go` with a `Source` type and a `New` function.
2. In `Poll`, ask the API and make one `core.Item` for each thing that can need the user.
   - Start `Key` with the name of the source, for example `sentry:acme/SHOP-2AF`. It must stay the same
     in each poll.
   - Set `Kind`, `Signals` and the other fields from the API only. Do not guess them from the text.
   - Do not set `Priority`. [The rules](docs/rules.md) do this.
   - Set `Changed` to the time of the last change that is news. `Updated` can also move for other changes.
   - Put text from other people in `Body` or in the value of a fact. Both have the type `core.Untrusted`.
3. Set `Complete` to true only when the items are all open items of the source. The store then closes
   its other items. If you read only a part, use false.
4. Put a time or an id in `Next` to continue from there in the next poll. It can be empty.
5. When a request fails, return the error with the name of the source. Use `adapter.StatusError` for a
   wrong HTTP status, so that `zing doctor` can give advice. Never put a token in an error.
6. Add the source to `Sources` in [internal/config/config.go](internal/config/config.go), and its settings to `.env.example`.
   For `zing init` and `zing add`, add one row to `connections` in [cmd/zing/init.go](cmd/zing/init.go).
7. Add the display name to `internal/tui/view.go`, `cmd/zing/watch.go` and `integrations/claude-code/zing-items.awk`.
8. Write the tests with `httptest` and invented data. Do not call the real API in a test.
9. Add the source to the README, and tell the user which token to make and which scopes it needs.

An adapter must only read. Ask for the smallest scopes that work. Obey the rate limits of the API.

## Licence of your work

Zingatia has the [Apache-2.0](LICENSE) licence. When you send a change, you agree that it has the same
licence.
