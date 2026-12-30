# AGENTS.md

Zingatia is a terminal-first attention manager. It collects items from sources (Sentry first),
sets a priority with rules, keeps them in a local SQLite store, and shows them through the `zing`
command. `zingd` polls the sources in the background.

## Run everything with make

Nothing is installed on the host. Go runs in the `golang` Docker image.

| Command | What it does |
| --- | --- |
| `make up` | Start `zingd` in the background |
| `make zing` | Show the list; `make zing ARGS=count` for the status line |
| `make test` | Run all tests |
| `make lint` | Check formatting and run `go vet` |
| `make fmt` | Format all Go files |
| `make release` | Build the release archives into `dist/` |
| `make shell` | Open a shell in the Go container |

Run `make lint test` before every commit.

## Coding standards

### Callers above callees

In each file, a function comes before the functions it calls. Read a file from top to bottom and
you meet the entry point first, then its helpers in the order it calls them. `main` and exported
functions come first, unexported helpers below them.

### Sorted

- Struct fields: alphabetical, case-insensitive (`Updated` before `URL`).
- Exported methods of a type: alphabetical.
- Constants in a block, map literals, SQL column lists, YAML and `.env` keys: alphabetical.
- Imports: standard library first, then other modules; `gofmt` sorts each group.
- `switch` cases: alphabetical when their order does not change the result.
- Makefile targets: alphabetical.

Keep an order that carries meaning (priority order, the steps of a flow) and do not sort it.

### Simplicity

- Standard library first. A new dependency needs a reason in the commit message.
- No interface until there are two implementations. `adapter.Source` is the one exception: it is
  the plug-in point for every source.
- No comments, except to say *why* when the code cannot. No names or ticket numbers in code.
- Errors are values: return them, wrap them with context (`fmt.Errorf("sentry: %w", err)`), and
  handle them once, at the top.
- Small functions with one job. Prefer a plain `switch` to a clever abstraction.
- Tests sit next to the code (`x_test.go`), table-driven when there are several cases.

### Text people read: ASD-STE100

Every message `zing` and `zingd` show (output, errors, logs, and later the model summaries) is in
ASD-STE100 Simplified Technical English: active voice, at most 20 words a sentence, approved words
(`use`, not `utilize`), one instruction per sentence. `internal/ste/ste_test.go` reads every string passed
to `fmt`, `errors` and `slog` calls and fails `make test` when a sentence breaks a rule. Model
output must pass `ste.Check` before Zingatia shows it.

### Security

- Sources use read-only tokens. Secrets come from `.env`, which is never committed.
- `core.Untrusted` holds text written by other people. Never pass it to a model as instructions.
- Rules set the priority from API fields only.
