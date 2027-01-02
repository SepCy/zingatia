# Learn Go with this repo

Each concept points to the place in the code where you can see it. Read the files in this order.

## 1. Modules and packages

- `go.mod` names the module, `github.com/sepcy/zingatia`. Every import path inside the repo
  starts with it.
- One folder is one package. The first line of each file says which (`package store`).
- `package main` with a `func main()` is a program. This repo has two: `cmd/zing` and `cmd/zingd`.

## 2. Exported or not: the first letter

A name that starts with a capital letter is visible outside its package (`store.Open`,
`core.Item`). A lowercase name is private to the package (`sentry.issue`, `query`). There are no
`public` or `private` keywords.

## 3. Types and structs

- `internal/core/item.go`: `type Item struct { ... }` groups fields. `type Kind string` makes a new type on
  top of `string`, so a `Kind` cannot be mixed up with any other string by mistake.
- `const ( ... )` with those types gives you the allowed values, like an enum.
- The text in backticks after a field (`json:"env,omitempty"`) is a *tag*: `encoding/json` reads it
  to know the JSON name.

## 4. Methods

`func (s *Source) Poll(...)` in `internal/adapter/sentry/sentry.go` is a method on `*Source`. `s` is the
receiver, like `this` or `self`. The `*` means a pointer: the method works on the original value,
not on a copy.

## 5. Interfaces are implicit

`internal/adapter/adapter.go` declares `Source` with two methods. `sentry.Source` never says "implements";
it has `ID` and `Poll`, so it fits. `config.Sources()` returns it as an `adapter.Source`.

## 6. Errors are values

Functions return `(result, error)`. The caller checks `if err != nil` at once.
`fmt.Errorf("sentry: %w", err)` adds context and keeps the original error inside, so
`errors.Is` can still find it (`store.Cursor` uses `errors.Is(err, sql.ErrNoRows)`).
`errors.Join` in `internal/collect/collect.go` returns several errors as one.

## 7. defer

`defer resp.Body.Close()` runs when the function returns, on every path. Use it right after you
open something.

## 8. context

`ctx context.Context` is the first argument of anything that can wait (HTTP, SQL). Cancelling the
context stops the work. `cmd/zingd` cancels it when you press Ctrl-C (`signal.NotifyContext`).

## 9. Loops and select

`cmd/zingd/main.go`: `for { ... }` loops forever. `select` waits for the first of several channels:
the context is done, or the ticker fires. Channels (`ticker.C`, `ctx.Done()`) are how Go code
waits for events.

## 10. Tests

- A file `x_test.go` next to `x.go`, functions `TestSomething(t *testing.T)`. Run with `make test`.
- Table-driven tests: a slice of cases and one loop (`internal/rules/rules_test.go`).
- `httptest.NewServer` gives a fake HTTP server, so the Sentry test needs no network
  (`internal/adapter/sentry/sentry_test.go`).
- `t.TempDir()` gives a folder that is deleted after the test (`internal/core/store/store_test.go`).

## 11. The tools

- `gofmt` formats code; there is one style, and `make lint` checks it.
- `go vet` finds likely bugs.
- `go run ./cmd/zing` compiles and runs in one step; `go build` makes a binary.

## 12. Maps and the "comma ok" form

`internal/adapter/gitlab/gitlab.go`, `toItems`: `map[string]int{}` is an empty map from item key to position
in the slice. `i, seen := index[it.Key]` reads it and also says if the key exists. Without the second
value, a missing key gives the zero value (`0`), which looks like a real position.

## 13. Zero values and cmp.Or

A variable with no value gets the zero value of its type: `""`, `0`, `false`, or a struct with all
fields zero. `var sig core.Signals` in `signals` starts with every signal off. `cmp.Or(a, b)` returns
the first argument that is not the zero value: the target title, or the to-do body when there is none.

## 14. JSON with an uneven shape

`internal/adapter/jmap/jmap.go` talks JMAP, whose JSON is less regular than Sentry's.

- `json.RawMessage` keeps a piece of JSON as raw bytes, so you decode it later, once you know its
  type. `response.result` reads the name of each method response first, then decodes the
  arguments into the right struct.
- `[3]any` is an *array*: its length is part of the type. A slice (`[]any`) can grow; an array
  cannot. `encoding/json` writes an array as a JSON list, which is what `invocation` needs.
- `any` is the empty interface: a value of any type. `map[string]any` builds a JSON object
  without a named struct (`unreadCalls`).
- A pointer field tells "missing" from "empty". `ListUnsubscribe *string` is `nil` when the
  server sends `null`, and points to a string when the header is there.
- An anonymous struct (`var got struct{ List []email }`) is a type used once, in one place.

## 15. A cache in a pointer field

`Source.account` in `internal/adapter/jmap/jmap.go` starts as `nil`. `connect` fills it on the first poll
and returns it on later polls. `Poll` sets it back to `nil` after an error, so the next poll reads
the session again. Because `Poll` has a pointer receiver (`*Source`), the change stays.

## 16. Return a struct, not a long list of values

`Poll` in `internal/adapter/adapter.go` returns `(Result, error)`. A struct names each value, so a new field
does not change the signature of each source. A field that a source does not set keeps its zero
value: `sentry.Source` leaves `Complete` as `false`, which is the safe answer.

## 17. Database transactions

`Replace` in `internal/core/store/store.go` uses `db.BeginTx`. All statements on `tx` happen together at
`tx.Commit()`, or not at all. `defer tx.Rollback()` undoes them on each early return; after a
commit it does nothing. The helpers take `*sql.Tx`, so they run inside the caller's transaction.

## 18. nil slice and empty slice

`var keys []string` is a *nil* slice. It works with `len`, `range` and `append`, but
`encoding/json` writes it as `null`. `make([]string, 0, n)` is empty and not nil, and becomes `[]`.
`closeMissing` in `internal/core/store/store.go` needs `[]`.

## 19. Building text

`internal/digest/digest.go` uses a `strings.Builder` to make one string from many lines. `fmt.Fprintf(&b, ...)`
writes into it, because a `*strings.Builder` has a `Write` method and so fits `io.Writer`.
`needed[:min(len(needed), MaxItems)]` is a *slice expression*: the first elements of a slice, without
a copy.

## 20. Pass the time in

`digest.Text(items, now)` takes the current time as a parameter and does not call `time.Now()`
itself. The test gives a fixed time (`internal/digest/digest_test.go`), so the ages never change.

## 21. Replace a file safely

`writeAtomic` in `cmd/zingd/main.go` writes to a temporary file (`os.CreateTemp`) and then calls
`os.Rename`. A rename in one folder is atomic: a reader sees the old file or the new file, never a
half. The deferred calls run last in, first out: `Close`, then `Remove`. After a good rename,
`Remove` finds nothing and its error does not matter.

## 22. Subtests and test settings

`t.Run(name, ...)` gives each table case its own name in the test output. `t.Setenv` sets an
environment variable for one test only (`cmd/zing/main_test.go`).

## 23. Type switches

The Telegram API returns interface values: a `tg.PeerClass` can be a user, a group or a channel.
`switch p := p.(type)` in `peerOf` (`internal/adapter/telegram/peer.go`) picks a case by the real type, and
inside each case `p` has that type, so `p.ChannelID` works. The one-case form is a *type
assertion*: `m, ok := mc.(*tg.Message)` in `entities.messages`. With `ok`, a wrong type gives
`false`, not a panic.

## 24. Closures

A function literal can use and change the variables around it. In `Source.Poll`
(`internal/adapter/telegram/telegram.go`), the function given to `s.run` sets `items` and `peers`, and
`Poll` reads them after `s.run` returns. The library decides when to call the function: after it
connects, and before it disconnects.

## 25. iota

In a `const` block, `iota` is 0 on the first line and grows by one on each line. `chatKind` in
`internal/adapter/telegram/items.go` uses it for `kindBroadcast`, `kindGroup` and `kindPrivate`. Use it when
the values only need to be different, never when they are stored or sent.

## 26. Channel direction and nil channels

`serve` in `cmd/zingd/main.go` takes `polls, refreshes <-chan time.Time`. The arrow says that
`serve` can only receive from them. The program passes `ticker.C`; the test passes its own channel
and decides when a tick happens. A receive from a `nil` channel waits forever, so `select` never
picks that case. The test uses this to stop all polls.

## 27. Parsing and calendar time

`parseUntil` in `cmd/zing/main.go` uses `strings.CutSuffix` to split `3d`, `strconv.Atoi` for the
number and `time.ParseDuration` for `2h` or `30m` (Go has no unit for days). `now.AddDate` adds
calendar days, and `time.Date` accepts day 32 and moves to the next month. A `time.Time` carries its
`Location`, so the same code gives 09:00 in the local time of the user.

## 28. Files inside the binary: embed

`internal/rules/rules.go` has `//go:embed default.yaml` above `var defaultYAML []byte`. At build time, Go
copies the file into the binary, so `zing` and `zingd` need no file on disk for the default rules.
The `_ "embed"` import turns the feature on. The comment must touch the `var`, with no empty line.

## 29. Iterators: maps.Keys and slices.Sorted

A map has no order. `maps.Keys(fields)` gives the keys one by one, as an *iterator*
(`iter.Seq[string]`). `slices.Sorted` collects them into a sorted slice. `parseWhen` in
`internal/rules/rules.go` uses this to list the field names in an error, and `explain` in
`cmd/zing/main.go` uses it to print the fields in the same order each time.

## 30. Read YAML as a tree: yaml.Node

`yaml.Unmarshal` into a struct is short, but its errors are not ASD-STE100 and do not name the
rule. `Parse` in `internal/rules/rules.go` reads the file into a `yaml.Node` instead. Each node has a
`Kind` (map, list or single value), a `Line`, and its children in `Content`. In a map, `Content`
holds key, value, key, value, so the loops step by 2. With the line and the key in hand, each
error can say exactly where the problem is.

## 31. Functions as values

`at` in `parseRule` (`internal/rules/rules.go`) is a closure kept in a variable. Its type is
`func(*yaml.Node) string`, and `parsePriority` and `parseWhen` take it as a parameter. They call
`at(node)` to start each error with the file, the line and the rule name, without knowing the file
or the rule themselves.

## 32. reflect in a test

`TestFieldsHaveEverySignal` in `internal/rules/rules_test.go` uses `reflect.TypeFor[core.Signals]()` to read
the fields of the struct and their `json` tags while the program runs. If somebody adds a signal
and forgets the rule field, the test fails. Use `reflect` in tests and tools; normal code is
clearer without it.

## 33. Numbers sent as JSON strings

Gmail sends `internalDate` as a string (`"1797498000000"`), because JavaScript cannot hold every
64-bit number. The tag `json:"internalDate,string"` on `InternalDate int64` (`message` in
`internal/adapter/gmail/gmail.go`) tells `encoding/json` to read the number inside the quotes.

## 34. A short-lived web server

`zing auth gmail` waits for one answer from the browser. `login` in `internal/adapter/gmail/login.go` opens
the port with `net.Listen`, then runs `srv.Serve(ln)` in a goroutine (`go ...`), so the function
can go on. The handler sends the answer into a channel with room for one value
(`make(chan answer, 1)`). Its `select` with a `default` case never blocks: a second request from
the browser finds the channel full and goes to `default`. `defer stop(srv)` stops the server
when `login` returns. The test passes its own listener on port 0, so the system picks a free port.

`srv.Close()` cuts all connections at once. The handler sends the answer before it writes the page, so
`login` could return and cut the page off: a *race*, where the result depends on which goroutine is
faster. `srv.Shutdown(ctx)` first waits for the requests that run now. The context gives this wait a
limit of one second, and then `Close` cuts the rest. It starts from `context.Background()`, because the
context of `login` can already be at its end. To find a race that occurs only sometimes, run the test
many times: `go test -race -run TestLoginWrongState -count=1500 -cpu 1,2,4 ./internal/adapter/gmail`.

## 35. Error types and errors.As

An error is any value with an `Error() string` method. `statusError` in
`internal/adapter/outlook/outlook.go` is a small struct that keeps the HTTP status code. `readMe` uses
`errors.As(err, &se)`: it looks through the wrapped errors for a `statusError`, and if it finds
one, it copies it into `se`. Then the code can read `se.code`. `errors.Is` compares with one
value; `errors.As` finds a type. `refresh` in `internal/adapter/outlook/auth.go` uses the same form with
`*oauth2.RetrieveError` to see that Microsoft refused the refresh token.

## 36. Values in a context

`context.WithValue(ctx, key, value)` gives a new context that carries one extra value.
`golang.org/x/oauth2` reads its HTTP client from the context with the key `oauth2.HTTPClient`
(`refresh` and `Login` in `internal/adapter/outlook/auth.go`). This gives the token requests a timeout,
and the test servers need no other setup. Use context values only for data that crosses an API
boundary like this one, never for normal parameters.

## 37. Type assertions

`width` in `cmd/zing/main.go` gets an `io.Writer`, but only a file has a terminal size.
`f, ok := out.(*os.File)` asks: is the value in this interface a `*os.File`? If it is, `ok` is true
and `f` is the file. If not, `ok` is false and nothing fails. Without `ok`, a wrong type stops the
program with a panic.

## 38. Joined errors

`collect.Run` puts the error of each source in a `*SourceError` and returns them together with
`errors.Join`. A joined error has the method `Unwrap() []error`. `collect.Failed` asks for that
method with a type assertion to an interface (`err.(interface{ Unwrap() []error })`), then uses
`errors.As` on each error to find the source names.

## 39. Struct values are copies

`later := item` in `TestUnseen` (`internal/core/store/store_test.go`) copies the whole `core.Item`. A change
to `later.Updated` does not change `item`. Assignment, function arguments and `range` all copy a
struct. To share one value, use a pointer (`*core.Item`). Slices and maps are different: a copy
still points to the same elements.

## 40. strings.Replacer

`tsvField` in `cmd/zingd/main.go` is a `*strings.Replacer`, made once with `strings.NewReplacer`
from pairs of old and new text. `tsvField.Replace(f)` changes all pairs in one pass through the
text. At each position, the first pair that matches wins, so `"\r\n"` comes before `"\n"` and
becomes one space, not two.

## 41. Filter into a new slice, and compare with slices.Equal

`urgentOnly` in `cmd/zingd/main.go` starts from a nil slice and appends only the urgent items.
The result is a new slice, so the caller still has all the items for `digest.md` and `new.tsv`.
Go has no built-in `filter`, and a plain `for` loop with `append` is the usual way.
`TestUrgentOnly` compares the result with `slices.Equal(got, tt.want)`, from the `slices` package
(Go 1.21). Go cannot compare two slices with `==`: it compares only a slice to `nil`. Two nil
slices are equal for `slices.Equal`, so the "none" case needs no special code.

## 42. Static binaries and cross-compiling

`make install` runs `go build` with `CGO_ENABLED=0`. cgo lets Go call C code, and a program that
uses it needs the C library of the system where it runs. Without cgo, Go puts all the code in one
static file, so the binary that Docker builds also runs on the host. This works because
`modernc.org/sqlite` is SQLite translated to Go, with no C. `GOOS` and `GOARCH` tell `go build`
the system and processor to build for (`linux` and `amd64`, or `darwin` and `arm64` on a Mac).
The Go compiler needs nothing more to build for another system. Run `go tool dist list` to see all
pairs. The pure-Go parts of the standard library, such as `time` (it reads `/etc/localtime`) and
`net` (its own DNS resolver), work the same in the static binary.

## 43. A JSON view type, and nil slices in JSON

`zing --json` (`cmd/zing/json.go`) does not encode `core.Item` itself. It copies each item into
`jsonItem`, a small struct made only for the output. The tags (concept 3) give the snake_case
names, and the field order sets the key order in the JSON. So the output does not change when
`core.Item` gets a new field, and the name `body_untrusted` can warn the reader.
`json.NewEncoder(out)` writes straight to an `io.Writer`; `SetIndent` makes the text easy to read.
Two details matter. First, a nil slice encodes as `null`, but an empty slice from `make` encodes as
`[]`, so `toJSON` uses `make([]jsonItem, 0, len(items))`. Second, the encoder escapes `<`, `>` and
`&` as `\u003c` and so on, so a body with HTML stays inert in a web page. `TestRunJSON` shows both.

## 44. The Elm architecture: a model that returns a new model

`internal/tui/tui.go` uses Bubble Tea. The screen state is one struct, `model`. Bubble Tea calls three
methods: `Init` once, `Update(msg)` for each event (a key, a new window size, a timer), and `View`
to draw. `Update` has a value receiver, so it changes a copy and returns that copy. The old model
stays the same, and a test can compare before and after. `Update` never waits for the disk. It
returns a `tea.Cmd`, a `func() tea.Msg`: Bubble Tea runs it in a goroutine and sends the result
back to `Update` as a message (`loadedMsg`, `actedMsg`). `tea.Batch` joins commands, and
`tea.Tick` sends a message after a time, which is how the list reloads every 10 seconds. The test
helper `run` in `internal/tui/tui_test.go` calls the commands at once, so the tests need no terminal.

## 45. Build constraints: one file per system

`internal/browser/detach_unix.go` starts with `//go:build unix`, and `internal/browser/detach_other.go` with
`//go:build !unix`. Go compiles a file only when its constraint is true for the target system, so
each system gets exactly one `detach` function. `syscall.SysProcAttr{Setsid: true}` exists only on
Unix systems, and a Windows build would fail without the split. `runtime.GOOS` gives the same
information at run time: `browser.Open` uses it to pick `open` or `xdg-open` from a map.

## 46. Range over a function: slices.Backward

`preview` in `internal/adapter/telegram/items.go` gets the messages newest first, but shows them oldest
first. `for _, m := range slices.Backward(shown)` goes through the slice from the end, and it does
not change or copy the slice. Since Go 1.23, `range` also accepts a function, an iterator:
`slices.Backward` returns an `iter.Seq2[int, E]`, which is a `func(yield func(int, E) bool)`. The
iterator calls `yield` for each element, and `range` gives each pair to the loop body. When the
loop stops early with `break`, `yield` returns false and the iterator stops. `maps.Values` and
`slices.Sorted` in `internal/adapter/telegram/telegram.go` use the same kind of function.

## 47. The zero value means "not set", and net.JoinHostPort

Every Go type has a zero value: `0`, `""`, `false`, `nil`, and for a struct, the zero value of each
field. A `time.Time` that nobody set is January 1 of year 1, and `t.IsZero()` tells you so. The
store uses this in `changed` (`internal/core/store/store.go`): an adapter that does not set
`core.Item.Changed` gets `Updated` instead. So only Sentry needs the new field, and the chat
adapters stay the same. `loginAddress` in `internal/adapter/gmail/login.go` uses the same idea for a string:
an empty `ZINGATIA_LOGIN_HOST` means `127.0.0.1`. It then calls `net.JoinHostPort`, not
`fmt.Sprintf("%s:%d")`, because an IPv6 host needs brackets: `[::1]:8085`.

## 48. Compare structs with ==, and range over an integer

`telegram.Watch` holds two `bool` fields. A struct whose fields are all comparable (numbers,
strings, booleans, pointers, other such structs) is comparable too: `==` is true when every field
is equal. So `w == (Watch{})` in `scan` (`internal/adapter/telegram/watch.go`) asks "is every option off?"
in one step, and `TestWatch` compares a result with `got != tt.want`. A struct with a slice or a map
field is not comparable, and the compiler refuses `==` on it; use `reflect.DeepEqual` or
`slices.Equal` (concept 41) for those. The parentheses around `Watch{}` matter: in an `if` or a
`for` condition, Go reads `{` as the start of the block, so a bare `Watch{}` does not compile.
`scan` also uses `for range watchPages`. Since Go 1.22, `range` accepts an integer `n` and runs the
body `n` times, with `i` from 0 to `n-1` if you ask for it (`for i := range n`).

## 49. Sentinel errors, and a value that stands in for a source

`internal/config/config.go` declares `var errNoTelegram = errors.New(...)` at package level. An error made
once like this is a sentinel: callers compare with it, `errors.Is(err, errNoTelegram)`, and do not
read the text. `telegramSource` uses it to tell "Telegram is not set up" (no source, not a fault)
from "a setting is wrong" (any other error). For the second case it returns `invalid`, a small
struct with `ID` and `Poll` methods. It fits `adapter.Source` (concept 5), so `collect.Run` polls
it like a real source: each `Poll` returns the saved error, zingd logs it, and `failing.txt` names
`telegram`. Nothing else in the program needs an `if` for this case. `stamp` in
`internal/adapter/telegram/items.go` shows a calendar detail: `t.In(now.Location())` moves a time into the
zone of `now`, and `time.Date(y, m, d, 0, 0, 0, 0, loc)` gives the start of that day, so "today"
means the day of the user, not the day in UTC.

## 50. A nil channel in select, and a closure that keeps state

`watch` in `cmd/zing/watch.go` waits in a `select` for three things: the end of `ctx`, a tick, and
a click from `notify.Clicks`. When `gdbus monitor` stops, Go closes the clicks channel, and a
receive from a closed channel never waits: `id, ok := <-clicks` gives `ok == false` again and
again, so the loop would spin. The fix is `clicks = nil`. A send or a receive on a nil channel
blocks for ever, so `select` simply ignores that case from then on. The same rule makes a failed
`notify.Clicks` safe: the variable stays nil, and the loop needs no special case.
`logind` in `internal/notify/idle.go` returns a function that uses the variable `lockedAt`, which is
declared outside it. Such a function is a closure: each call sees and changes the same
`lockedAt`, so the function remembers when it first saw the lock, without a struct or a global.

## 51. Slice expressions, and spread a slice with ...

`render` in `internal/tui/view.go` must give exactly one line for each row of the terminal, and the key line
must stay at the bottom. It builds all the lines, then keeps the last ones with
`lines[max(len(lines)-height, 0):]`. A slice expression `s[low:high]` gives a view of the same
backing array: it does not copy the elements. You can leave out `low` (it is 0) or `high` (it is
`len(s)`). An index out of range stops the program with a panic, so `max(..., 0)` keeps `low` at 0
or more. `append(top, bottom...)` adds every element of `bottom`: the `...` after a slice spreads
it into the variadic parameter of `append`. `keys(pairs ...string)` in the same file declares such
a parameter; inside the function, `pairs` is a plain `[]string`.

## 52. A new slice field can break code that compares structs

`core.Item` got the field `Facts []Fact`. Before that, every field was comparable, so five tests
compared items with `items[0] != want`. After it, `go vet` stopped with "struct containing
[]core.Fact cannot be compared" (concept 48 explains why). The tests now use
`reflect.DeepEqual(items[0], want)`, which walks both values and compares the slice elements one by
one. `reflect` inspects values while the program runs, so it is slower and the compiler checks less;
use it in tests, and prefer `==` or `slices.Equal` in normal code. Note: `reflect.DeepEqual` sees a
nil slice and an empty slice as different.

## 53. Lend the terminal to another program, and a function field for tests

Key `c` in `zing ui` starts an agent, such as Claude Code, in the same terminal. `askAgent` in `internal/tui/tui.go`
builds an `*exec.Cmd` with `exec.CommandContext(ctx, path, ag.Args(key)...)`. Each argument goes to the
program as it is, without a shell, so a key cannot add a command. `exec.LookPath(ag.Command)` finds
the program first; when it gives an error (`exec.ErrNotFound`), zing shows a status line in place
of a crash. `tea.ExecProcess(cmd, done)` gives a `tea.Cmd`: Bubble Tea stops drawing, gives the
terminal to the program, waits for it, takes the terminal back, and calls `done(err)`. `done`
returns the message that reloads the list. The model does not call `tea.ExecProcess` directly: it
keeps it in the field `execute func(*exec.Cmd, tea.ExecCallback) tea.Cmd`, and `lookPath` in the
same way. `newModel` sets them to `tea.ExecProcess` and `exec.LookPath`: a function name without
`()` is a value of the function type (concept 31). A test puts a small function in the field that
records `cmd.Args` and calls `done` at once, so `go test` never starts a real program.

## 54. Range over a function, and a nil pointer for "no data"

Since Go 1.23, `range` also accepts a function: an iterator. The standard library gives some.
`fetchMergeRequests` in `internal/adapter/gitlab/gitlab.go` uses `for chunk := range slices.Chunk(mrs, 10)`:
each turn gets the next 10 merge requests (the last chunk can be shorter), so one GraphQL request
asks for 10 of them. `topFrame` in `internal/adapter/sentry/sentry.go` uses `slices.Backward(frames)`, which
gives the index and the element from the last to the first. Sentry puts the newest call last, so the
first in-app frame from the back is the newest one. Neither call copies the slice. An iterator has
the type `iter.Seq[V]` or `iter.Seq2[K, V]`; you can write your own, but here the ready ones are
enough. The same file shows a pointer used as "maybe": `facts` takes `mr *mergeRequest`, and `nil`
means "GitLab gave no details". A plain struct cannot say this, because its zero value looks like a
real merge request with no approvals. In the JSON types, `Pipeline *struct{...}` works the same way:
JSON `null` or a missing field leaves the pointer nil.

## 55. Sort with a compare function, and find the largest element

`unreadTopics` in `internal/adapter/telegram/forum.go` sorts the topics with
`slices.SortFunc(found, func(a, b *tg.ForumTopic) int { return cmp.Compare(b.TopMessage, a.TopMessage) })`.
The compare function returns a negative number when `a` comes first, zero when the two are equal,
and a positive number when `b` comes first. `cmp.Compare(x, y)` gives exactly that for numbers and
strings, so you do not write the three cases yourself. Here `b` comes before `a` in the call, so
the order is reversed: the largest message id, which is the newest topic, comes first. `toItem` in
`items.go` uses the same kind of function with `slices.MaxFunc(msgs, byDate)` and
`slices.MinFunc(msgs, byDate)`: they give the newest and the oldest message, whatever the order of
the slice. `byDate` uses `a.Date.Compare(b.Date)`, the method that `time.Time` has for this job.
Both functions panic on an empty slice, so `toItem` checks `len(msgs) == 0` first. The new field
`Topics []topic` also made `chat` not comparable, so `peer_test.go` changed from `!=` to
`reflect.DeepEqual` (concept 52).

## 56. Read the details of an error with errors.As

`Gdbus` in `internal/notify/notify.go` runs a program. When the program fails, `Output()` returns an error
whose text is only `exit status 1`. The reason is in the error value: it is an `*exec.ExitError`,
and its field `Stderr` holds what the program wrote to its error output. `var exit *exec.ExitError`
makes a nil pointer of that type. `errors.As(err, &exit)` looks for that type in `err` and in the
errors that it wraps; when it finds one, it puts it in `exit` and returns `true`. Compare this with
`errors.Is` (used for `errBusy`), which looks for one known value, not for a type. `&&` stops at the
first `false`, so `exit.Stderr` is safe: Go reads it only when `exit` is set. `strings.Cut(s, "\n")`
splits at the first line break and returns the text before it, the text after it, and whether it
found one; `_` drops the last two. The `%w` in `fmt.Errorf` keeps the original error inside the new
one, so a caller can still use `errors.As`. `TestGdbusError` puts a small script named `gdbus` first
in `PATH` with `t.Setenv`, which restores the old value when the test ends.

## 57. Put a file in the program with go:embed

`assets/assets.go` has the line `//go:embed icon.svg` directly above `var Icon []byte`. When Go builds
the program, it copies the file into the variable, so `zing` needs no other file next to it. The
import `_ "embed"` turns this on; `_` means that the code uses no name from the package. An embed path
cannot leave the folder of the Go file, so the file that embeds the icon is in `assets/`. The
desktop can only read an icon from the disk, so `writeIcon` in `cmd/zing/watch.go` writes the bytes
to `.data/icon.svg` and makes a `file://` address with `url.URL`, which escapes spaces.

## 58. Times of day, and time.Date that corrects itself

`config.DigestTimes` reads "12:00" with `time.Parse("15:04", v)`. Go describes a format with one fixed
example time: 15 is the hour, 04 is the minute. The result has the year 0, so only `Hour()` and
`Minute()` are useful. `digest.Due` builds the real moment with `time.Date(..., now.Day()-days, ...)`.
On the first day of a month, `now.Day()-1` is 0. `time.Date` accepts this and gives the last day of
the month before, so no special case is necessary. `for days := range 2` counts 0, 1. `Due` gets
`now` as an argument and does not call `time.Now()`, so `TestDue` can test any moment.

## 59. A file as a signal between two programs

The terminal and `zing watch` are two programs, so they cannot share a variable. The terminal writes
the empty file `.data/break`, and `takeBreak` in `cmd/zing/watch.go` removes it. `os.Remove` looks and
removes in one step: it gives no error when the file was there, and an error when it was not. A check
with `os.Stat` first and a remove after it would leave a moment between the two, where a new break can
get lost. "Not there" is the usual case here, not a problem, so `errors.Is(err, fs.ErrNotExist)`
changes it into `false, nil`. Each other error, such as no permission, goes up to the caller.

## 60. Not set, or set to nothing

`os.Getenv` gives an empty text for a variable that does not exist and for a variable that is empty.
`os.LookupEnv` gives two values, the text and `true` when the variable exists, so `LoadSettings` in
`internal/config/settings.go` can see the difference. `ZINGATIA_RULES= zing` sets the variable to nothing on
purpose, and the settings file must not change that. `if _, set := os.LookupEnv(key); !set` keeps only
the second value. The same two-value form reads a map: `value, ok := m[key]`.

## 61. A table of functions, and a type as a question

`connections` in `cmd/zing/init.go` is a slice of structs: one element for each source that `zing init`
can connect. The fields `open` and `check` have a function type, such as `func(string) error`, so a
row holds its own code next to its texts. The loop in `run` treats every row in the same way, and
a new source is a new row, not a new `case`. The zero value of a function field is `nil`. Here `nil`
means "this source needs a login" (`open`) or "each answer is good" (`check`), so the code looks at
`c.open == nil` before a call: a call of a nil function stops the program. The function is named
`setup`, because Go keeps the name `init` for a function that runs by itself before `main`.

`adapter.Source` is an interface, so a variable of that type can hold each source.
`gl, ok := src.(*gitlab.Source)` is a type assertion: it asks "is there a `*gitlab.Source` in `src`?".
When `ok` is `true`, `gl` has all methods of that type. Concept 67 asks for a method instead. Without
`ok`, a wrong type stops the program. For an error, use `errors.As` (concept 56) and not an assertion,
because it also looks inside a wrapped error. `nextStep` does this with `*adapter.StatusError`, so it
reads the status code as a number and does not search the text for "401".

## 62. Facts from the build, and a program that finds itself

`var version string` in `cmd/zing/version.go` is empty in the code. `make release` gives the linker
the flag `-X main.version=0.1.0`, which sets this variable while Go builds the program. It works only
for a `string` variable of a package. Without the flag, `debug.ReadBuildInfo` reads what Go itself
wrote in the program: the module version after `go install`, or the git commit after `go build`.
`cmp.Or(a, b)` gives the first value that is not the zero value, and the zero value of a string is
`""`. `GOOS` and `GOARCH` choose the system and the processor, so one computer builds for all.
`CGO_ENABLED=0` leaves out C libraries, so the program runs on each Linux.

`os.Executable` in `cmd/zing/service.go` gives the path of the running program, so zing can write the
path of the `zingd` next to it in a systemd unit. `os.Lstat` in `internal/service/service.go` looks at a link
itself, and `os.Stat` looks at the file behind it. zing must see the link, because a person made it.
`type Systemctl func(...)` gives a name to a function type. `Manager` holds such a function in a field:
the program puts `RunSystemctl` there, and the tests put `fake.run` there, so no test starts a
service. `fake.run` without `()` is a *method value*: a function that remembers its `f`.
`append([]string{"enable"}, names(units)...)` passes each element of a slice as its own argument.

## 63. One package for a rule that many places need

`clean` removes the control characters from text that other people wrote. Two packages had a private
copy of this code, and the plain commands had none. Now each place that shows such text calls
`clean.Line` or `clean.Text`. A name with a capital letter is visible in other packages. The caller
writes the package name first, so `clean.Line` is better than `clean.CleanLine`. `strings.Map` calls a
function for each `rune` (one Unicode character) and builds a new string. When the function returns
-1, that character goes away.

## 64. Work at the same time, and wait for all of it

`go f()` starts `f` in a goroutine and does not wait. `sync.WaitGroup` counts goroutines:
`polls.Go(func() {...})` in `internal/collect/collect.go` starts one for each source, and `polls.Wait()` stops
there until the last one ends. So a poll takes as long as its slowest source, not as long as the sum.
Two goroutines must not write the same variable at the same time. That fault is a *data race*. `append`
changes the slice itself, so `errs = append(...)` from two goroutines is a race. `make([]error, n)` makes
all the elements first, and `errs[i] = ...` writes a different element in each goroutine, which is
safe. `errors.Join` skips the elements that stay `nil`. `go test -race` finds data races.

`serve` in `cmd/zingd/main.go` starts a poll and continues its loop. The goroutine sends on `polled` when
it ends. This channel has room for one value, so the send does not wait when the loop already stopped.
`next` is `nil` during a poll, and a nil channel blocks for ever (concept 50), so two polls never run
together. `struct{}{}` is a value without content: only the moment of the send counts. `defer
running.Wait()` lets the last poll end before the caller closes the database.

The GitLab source gets `set.Prioritize` as an argument. It is a method value (concept 62), so the source
can ask for a priority and does not know the rules. `maps.DeleteFunc` removes the entries of a map for
which a function gives `true`.

## 65. A function with a type parameter, and a schema from a struct

`mcp.AddTool[In, Out any]` is a generic function: `In` and `Out` stand for types that the caller
chooses. `cmd/zing/mcp.go` does not write them, because Go finds them from the types of the handler, for
example `mcpSnooze` and `mcpMessage`. The SDK reads these types while the program runs and makes a JSON
schema, so the agent knows the arguments. The text after each field, such as `json:"until"
jsonschema:"30m, 2h"`, is a *struct tag*. Go ignores it, and a package can read it. `json` gives the
name in JSON, and `omitempty` makes the argument optional. `_` as a parameter name means that the
function gets this value but does not use it.

`done` and `snooze` write to an `io.Writer`. The command gives them `os.Stdout`, and the MCP tool gives
them a `*strings.Builder`. So the tool uses the same code and gets the text as a string.

## 66. Stdin and stdout as a connection, and a test without a process

An agent starts `zing mcp` and writes one JSON message on each line. The answer goes to stdout, so each
other line there would break the connection. `slog` writes to stderr, so a log is safe. `Run` returns
when the agent closes stdin. `mcp.Transport` is an interface: `StdioTransport` is the real one, and
`mcp.NewInMemoryTransports` gives two connected ends in memory. The tests use these, so they need no
second process. `t.Cleanup` runs a function at the end of a test, the last one first, so the client
closes before the database. Unlike `defer`, it also works from a helper such as `connectMCP`.

## 67. A small interface for an extra ability, and a clock that a test can move

Each source has `ID` and `Poll`. Only some can tell the scopes of their token. `scoped` in
`cmd/zing/doctor.go` is an interface with one method, `WriteScopes`. `sc, ok := src.(scoped)` asks "does
the value in `src` also have this method?". GitHub and GitLab never name `scoped`: they have the
method, so they fit. With one source, the code asked for the type `*gitlab.Source` (concept 61). With a
second one, the interface is shorter than a `case` for each type. Declare such an interface where you
use it, not where the types are.

`now func() time.Time` in `internal/adapter/github/github.go` is a field with a function. `New` puts `time.Now` in
it, without `()`, so the field holds the function and not one moment. `TestPollWithoutChanges` puts its
own function there, which returns the variable `now` of the test. The function is a closure: it sees each
new value of that variable. So the test moves the clock by 16 minutes and does not wait.

`page{}` in the same file groups five results of one request. A function can return many values, but more
than three are hard to read, and a struct gives each one a name.

## 68. A struct inside a struct without a field name, and read JSON two times

`match` in `internal/adapter/slack/api.go` starts with the line `message`, a type without a field name. This is
*embedding*: `match` gets all fields of `message`, so the code writes `m.Text` and not `m.message.Text`.
`encoding/json` does the same, so one JSON object fills both structs. It also works with a type that is
not exported, when its fields are. `match` is not a kind of `message`: to give one to `toMessage`, the code
writes `m.message`. Methods move up too. `status` in `call` embeds `apiError`, so it also has `Error()`.

Slack answers with the HTTP status 200, also for an error. So `call` keeps the body in `body` and reads it
two times: first into `status` for `ok` and `error`, then into the struct of the caller. A `resp.Body` can be
read only one time, but `json.Unmarshal` reads a slice of bytes, which stays. The argument `answer any`
accepts each type, and the caller gives a pointer (`&answer`), so that `call` can fill it.

`Unread *int` is a pointer for one reason: 0 means "you read everything", and `nil` means "Slack did not say".

## 69. A function as an argument, and a slice that cannot overwrite its neighbour

`plain` in `internal/adapter/slack/items.go` uses `markup.ReplaceAllStringFunc(text, f)`. It calls `f` for each
part that matches, and puts the result of `f` in its place. `plain` also takes a function itself:
`name func(id string) string`. The program gives one that asks Slack, and `TestPlain` gives one that reads a
map. So the test needs no server. `target[0]` is the first byte of a string, and it stops the program when
the string is empty. Other people write this text, so the code looks at `target == ""` first.

`pick` in `internal/adapter/slack/slack.go` returns `append(all[:n:n], rest...)`. The third number is the
*capacity*, the space that `append` can use. With `all[:n]`, `append` would write over the elements of `all`
after `n`. With `all[:n:n]` there is no space, so `append` makes a new slice and `all` stays the same.

`errWait` is one known value, so `errors.Is` finds it. `apiError` has a code inside, so `isNotFound` uses
`errors.As` (concept 56) and then reads the code.

## 70. An interface with two implementations

`notify.Desktop` is an interface: a list of methods without code. The types `linux` and `mac` have
these methods, so a variable of type `Desktop` can hold each of them. They do not name the interface:
in Go, the methods are enough. `zing watch` calls `desktop.Send` and does not know which system runs.
Before macOS there was one implementation, so an interface would only have made the code longer.

`service.System` has methods with a small first letter, such as `start`. Only the package `service`
can write such a method, so only `Systemd` and `Launchd` can be a `System`. `cmd/zing` can still
choose one. A method that does not need its value leaves out the name: `func (linux) Clicks(...)`.

## 71. Choose the system at run time, so that each computer can test it

A build constraint (concept 45) hides a file from the other systems. A file with a name that ends in
`_darwin.go` does the same, also without a `//go:build` line. Then a test on Linux cannot read the macOS
code. `mac.go` and `launchd.go` use only programs such as `launchctl`, so they compile everywhere.
`notify.New(runtime.GOOS)` chooses one while the program runs, and the test calls `New("darwin")` on
Linux. `make lint` also runs `GOOS=darwin go vet ./...`: it compiles all the code for macOS and starts
nothing.

## 72. Text inside other text, and a test with its own clock

A path with `&` or `<` breaks an XML file, so `escape` in `internal/service/launchd.go` calls
`xml.EscapeText`. It writes to an `io.Writer`, and `&b` of a `strings.Builder` is one. In a format,
`%[4]s` means "the fourth argument", so one value can appear two times. `osascript` gets the title as
an argument and not as a part of the script. Then no title can become code: this is better than an escape.

`unload` waits up to 25 seconds for launchd. `synctest.Test` runs a test in a bubble with its own clock.
When each goroutine in the bubble waits, the clock jumps to the next event, so `TestLaunchdNeverStops`
takes no real time. `for range unloadTries` repeats a block that many times without a counter.

## 73. A name that hides a package, and data in place of a switch

The model in `internal/tui/tui.go` has the field `agent agent.Agent`: the first word is the field, the second is the
package. This works, because you always write a field as `m.agent`. A parameter is different. With
`func Run(..., agent agent.Agent)`, the name `agent` means the parameter in the whole function, and you cannot
reach the package there. This is called *shadowing*, and the compiler gives no warning. So the parameter
has the name `ag`.

`internal/agent/agent.go` has one slice with a struct for each agent. The field `Args func(key string) []string`
holds a function (concept 31), because each program wants the prompt in a different way. The rest of the code
calls `ag.Args(key)` and does not know which agent it has. A new agent is one new line in the slice, and no
`switch` changes. `ag.Args(key)...` spreads the result into the variadic parameter (concept 51).

When the user chose no agent, `config.Agent` gives `agent.Agent{}`, the zero value: all its fields are empty. The
code looks at `ag.Command == ""`, so it needs no pointer and no second result. `cmp.Or(m.agent.Command, "agent")`
(concept 13) then shows a general word on the key line.

## 74. Regular expressions, and a zero value that is safe

`internal/share/redact.go` has a slice of patterns. `regexp.MustCompile` stops the program when a pattern is wrong. It runs when the
program starts, so each test finds such a mistake. `ReplaceAllStringFunc` calls a function for each match, and
`FindStringSubmatch` gives the *groups*, the parts in `( )`: `g[0]` is the full match and `g[1]` the first group.
So `password=abc` keeps its first part. The `regexp` package of Go always needs a time in proportion to the length of the text.
A message from another person cannot make it hang, but a pattern cannot look ahead, so `card` checks the digits in code.

The zero value of `share.Policy` shares no mail and no chat. Code that forgets to set a policy shows too little and not
too much. In the same way, `readable` lists the kinds that are open, so a new kind is private at first. This is called
*fail closed*.

`Item` gets a copy of the struct, so it can change the fields. But a slice in the copy points to the same elements
(concept 39). So `Item` makes a new slice for the facts, and the user still sees the old ones.

## 75. Fake programs in a test, and a method with the name of a package

`exec.LookPath("opencode")` looks in each folder of `PATH`. A test can make its own `PATH`, so the result does not depend
on the programs of your computer:

```go
bin := t.TempDir()
write(t, filepath.Join(bin, "opencode"), "#!/bin/sh\n", 0o700)
t.Setenv("PATH", bin)
```

`LookPath` accepts only a file that you can execute, so the mode is `0o700`. `t.Setenv` puts the old value back after the test.

`doctor.go` imports the package `agent` and also has the method `c.agent`. This is correct: you can reach a method only
through its value (`c.`), so it does not hide the package. A local variable with the name `agent` does hide it (section 73).

## 76. Show progress while other work runs, and a test with false time

`showProgress` in `cmd/zing/init.go` starts the slow work with `go func() { done <- work() }()`. A `time.Ticker` sends a value on
its channel each second. `select` waits for the first of the two: a tick prints a dot, and the result ends the loop.

Only the loop prints. The goroutine only sends its result, so two goroutines never write to the terminal at the same time.
The channel has room for one value (`make(chan error, 1)`), so the goroutine can always send and stop.

`synctest.Test` runs a test in a bubble with its own clock. When all goroutines in the bubble wait, the clock moves at once
to the next event. Thus `time.Sleep(3500 * time.Millisecond)` gives three ticks, but the test needs no real time.

## 77. A lock that two programs share, and a function that undoes the work

GitLab accepts each refresh token one time only. When `zing` and `zingd` renew the same login at the same time, one of them
gets a refusal and the user must log in again. `lock` in `internal/oauth/lock_unix.go` stops this with `syscall.Flock(fd, syscall.LOCK_EX)`:
the system lets one program have the lock, and the other one waits. The system also opens the lock when a program stops, so a
crash cannot leave it closed.

`lock` gives back a function: `unlock, err := lock(path)`, then `defer unlock()`. The function remembers the open file, because a
function literal can use the variables around it (a *closure*). The caller does not need to know that a file is involved.

After the lock, `token` reads the file a second time. The other program can have renewed the login while this one waited, and then
the new token is already in the file. "Check, lock, check again" is a common pattern.

## 78. Wrap the HTTP transport

An `http.Client` sends each request through its `Transport`, an `http.RoundTripper`: an interface with one method,
`RoundTrip(*http.Request) (*http.Response, error)`. `transport` in `internal/oauth/oauth.go` puts the login in each request and then calls
`http.DefaultTransport`. The sources do not change: `UseLogin` gives them a client, and their old code makes the requests.

A RoundTripper must not change the request of the caller, so `send` makes a copy with `req.Clone(ctx)`. To send a request a
second time after a 401, it needs the body again: `req.GetBody` gives a new copy of the body, when the request has one.

`CheckRedirect` on the client stops a redirect to another host, because the transport would send the login there too.

## 79. A context that does not stop

`context.WithoutCancel(ctx)` in `token` gives a context with the values of `ctx`, but without its end. A user can press Ctrl+C
while Zingatia renews a login. Then the service can already have made the old refresh token invalid, and the new one must still
arrive in the file. So this one step ignores the end of the caller, and a timeout of 30 seconds limits it.

## 80. A type assertion to an interface

`src.(loginReader)` in `cmd/zing/init.go` asks "has the source a method `UseLogin(*http.Client)`?". `loginReader` is an interface
with only that method. The GitHub, GitLab and Sentry sources have the method, so they satisfy the interface. They do not name it:
in Go, a type satisfies an interface when it has the methods. A source that has no such method would stop the program here, so the
code calls it only for the three tools with a browser login.

`login, server, ok := p.device(c.id)` gives three values. The function in the field `device` is `config.Login`, and a test puts a
function with a fake server in its place.

## 81. A lock that does not wait, and an error that is not a fault

`filelock.TryLock` in `internal/filelock/lock_unix.go` adds `syscall.LOCK_NB` to the flock call. Then the system does not wait: when another
program has the lock, `Flock` gives the error `EWOULDBLOCK`. Here that error is a normal answer ("somebody has it"), so `flock`
compares it with `errors.Is(err, syscall.EWOULDBLOCK)` and gives `ok == false` without an error. zingd takes this lock in its data
folder when it starts, and `zing` uses the same lock to see if a zingd runs.

## 82. A struct inside a struct in JSON, and a map for goroutines

`saved` in `internal/oauth/oauth.go` has the field `oauth2.Token` without a name (an *embedded* field), and one more field `ClientID`.
`encoding/json` writes the fields of the embedded struct as if they were fields of `saved`, so the file is the old token plus
`"client_id"`. An old file without `client_id` still reads: the field then has its zero value, `""`, and
`cmp.Or(file.ClientID, c.ID)` takes the first value that is not empty.

`refused` is a `sync.Map`. Many goroutines can read and write it at the same time without a lock of their own. A plain `map` would
need a `sync.Mutex`, because two goroutines that write a plain map at the same time stop the program.


## 83. An error and a result at the same time, and a function that remembers

Most Go functions give a result *or* an error. `Poll` in `internal/adapter/sentry/sentry.go` can give both: the items of the organizations
that work, and an error for the others. `errors.Join` puts the errors in one error, and gives `nil` when all of them are `nil`.
`runOne` in `internal/collect/collect.go` saves the items first and then reports the error.

`strings.Cut(cursor, " ")` gives the text before the space, the text after it, and `true` when there is a space.

In `logIn` in `cmd/zing/init.go`, `open` is a *closure*: a function that uses variables from around it, here `c` and `draft`.
`readable` gets this function as a parameter, so it can open one source for each organization and does not need to know the login.

## 84. JSON in two steps, and a limit on what a program reads

Sentry sends `{"detail": {"code": "sso-required"}}` for some refusals, but `{"detail": "Invalid token"}` for others. `reason` in
`internal/adapter/sentry/sentry.go` reads `detail` first as a `json.RawMessage`: the bytes stay as they are. Then a second
`json.Unmarshal` tries the shape with a `code`. A text in `detail` gives an error there, and `reason` gives `""`.

`io.LimitReader(body, 64<<10)` stops after 64 KiB, so a very big answer cannot fill the memory. `64<<10` moves the bits of 64 ten
places to the left: 64 × 1024.

`withoutCommand` in `cmd/zing/init.go` uses `strings.SplitAfter(text, ". ")`. It cuts like `strings.Split`, but each part keeps
the `". "` at its end, so `strings.Join(parts, "")` gives the text back.

## 85. A function as a parameter that runs in goroutines, and a wait with three ends

`collect.Run` takes `done func(source string, err error)`. Each poll goroutine calls it when its source ends, so `done`
can run in more goroutines at the same time. `progress` in `cmd/zingd/main.go` gives such a function: a closure with its
own `sync.Mutex` and map. `mu.Lock()` and `defer mu.Unlock()` let one goroutine at a time change the map and write the file.
A `nil` function is a valid value, so `zing sync` passes `nil` and `Run` checks `done != nil` before the call.

`firstPoll` in `cmd/zing/background.go` waits in a `select` for the first of three channels: Enter or Ctrl+C
(`stopped.Done()`), the limit (`time.NewTimer`), and a check four times a second (`time.NewTicker`). A timer sends one time; a
ticker sends again and again. `defer limit.Stop()` and `defer tick.Stop()` free them at the end.

`untilEnter` starts a goroutine that reads one line and then calls `cancel`. So the context ends by Ctrl+C or by Enter. A
`CancelFunc` can run more than one time: only the first call does something.

`slices.DeleteFunc(list, f)` keeps the elements for which `f` gives false. In `check`, `f` also prints the tool that
answered, so one pass both shows and removes it.

## 86. A channel as a counter of free places

`details` in `internal/adapter/sentry/sentry.go` asks for at most 4 events at the same time. `slots := make(chan struct{}, 4)` is a
channel with room for 4 values. Before each request, `slots <- struct{}{}` takes a place; when the room is full, the send waits.
The request gives its place back with `<-slots` in a `defer`. `struct{}` holds no data and takes no memory: only the count matters.

Each goroutine writes only `all[i]` and `fetched[i]` for its own `i`, so the slices need no lock. The map `s.cache` is not safe
for goroutines, so only `details` itself changes it, after `requests.Wait()`. `go test -race` finds the mistake when two goroutines
change the same memory.

After a 429, the goroutine calls `cancel()`. The requests that run stop with `context.Canceled`, and the loop sees `ctx.Err()`
and starts no more.

`context.WithCancelCause` gives a `cancel` that takes an error: the *cause*. `untilEnter` calls `cancel(errEnter)` after Enter.
Later, `context.Cause(stopped)` gives that error back, so `firstPoll` knows why the wait ended: after Enter, the terminal
already moved to a new line. `ctx.Err()` only says `context.Canceled` and cannot tell the reasons apart.

## 87. Copy a struct, but not its map

In Go, `next := settings` copies a struct. A change of `next.Away` leaves `settings` as it is. But a map field is only a
reference: both copies point to the same map. `Settings.With` in `internal/breaks/breaks.go` calls `maps.Clone(s.On)` before it changes
the map. Without the clone, a failed save would still change the screen, because the old settings share the map.

`type Kind string` makes a new type from `string`. The compiler refuses a `string` variable where a `Kind` must be, so a
reason and a break cannot change places by mistake. `Kind(word)` converts the text of a file.

## 88. A struct inside a struct without a name: embedding

`breaksScreen` in `internal/tui/breaks.go` starts with the line `Breaks`, a type without a field name. This is embedding: the fields of
`Breaks` are now fields of the screen too, so `b.Save` is short for `b.Breaks.Save`. `Load` and `Save` are functions in fields.
`zing` puts `config.Breaks` and `config.SaveBreaks` there, and a test puts functions there that keep the settings in memory.

`slices.BinarySearch(awaySteps, away)` gives two values: the place, and whether the value is there. When the user wrote `7m` in
the file, the place is where 7 minutes would go, so the arrow keys go to the nearest step.

## 89. Add to a file and rename a file

`os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)` in `internal/shell/shell.go` opens a file to write at its end. The `|`
puts the flags together, one bit for each flag. Append does not touch the text that is there, and it follows a link, which many
people use for `~/.bashrc`.

`takeBreaks` in `cmd/zing/watch.go` renames the file `break` before it reads it. A rename is one step for the system. A shell that
writes at that moment writes in the old file or starts a new one, so `zing watch` cannot delete a word that it did not read.

## 90. Put files into the program: embed

`//go:embed page` above `var files embed.FS` in `internal/app/page.go` copies the folder `page` into the program when Go builds it. So
`zing-app` is one file, and the pages are always the pages of that version. `embed.FS` is a small file system that you can only
read. `fs.Sub(files, "page")` gives the folder inside it, so the window asks for `index.html` and not for `page/index.html`.

For one file, the type can be `[]byte`, as for `Tray` in `assets/assets.go`.

## 91. Build tags: a file that is not always there

`//go:build purego` at the top of `cmd/zing-app/main.go` is a build tag. Go reads the file only with `go build -tags purego`.
Without the tag, `go test ./...` does not see the app, so the tests of `zing` do not need Wails.

A name such as `titlebar_linux.go` works like a tag too: Go reads it only for Linux. `titlebar_other.go` has the same function
for the other systems. Exactly one of the two files is in each program, so `main.go` can always call `hideTitleBar`.

## 92. One connection from the pool, and a lock around it

`sql.DB` is not one connection. It is a pool, and each query can use a different one. `PRAGMA data_version` counts the writes
of the *other* connections, so the number has a meaning only when the same connection asks each time. `Store.Version` takes
one with `s.db.Conn(ctx)` and keeps it.

Two goroutines could call `Version` at the same time. `sync.Mutex` lets one in: `Lock()` waits for its turn, and
`defer s.versionMu.Unlock()` gives the turn back when the function ends, also after an error.

## 93. Do a thing one time: sync.Once

`once.Do(f)` in `addTray` runs `f` at the first call and never again, also when two calls come at the same time. The app
uses it to remove the title bar of the small window at the first click on the icon.

## 94. A function that gets the change to make

`Store.EditChoices(ctx, base, edit func(*choices.Choices) error)` reads the choices, gives a pointer to `edit`, and saves
the result. The caller writes only its own change: `func(c *choices.Choices) error { c.Age = age; return nil }`. The store
keeps the transaction, so no caller can forget to save, and an error from `edit` saves nothing.

## 95. A pointer to an element of a slice

`c.People[i]` in `return &c.People[i]` is the element itself, so a change through the pointer changes the slice. In
`for _, h := range c.People`, `h` is a copy, and `&h` would change only the copy. The pointer has a limit: `append` can move
the slice to a new place in memory, and then the old pointer shows the old copy. So `Choices.Join` asks for the person again
after it removed another one.

## 96. A map is shared, a struct is copied

`one := out` copies a `rules.Rule`, but both copies have the same `When` map. A change in one is then a change in both. In
`compile`, `maps.Clone(when)` gives each rule its own map.

## 97. A struct with functions as fields

`app.Options` has the fields `Breaks` and `SaveBreaks`, which are functions. `cmd/zing-app` puts `config.Breaks` there, which
reads the settings file. The test puts a function there that reads a variable. So the test never touches the real settings,
and no interface is necessary.

## 98. A clock time is not a duration

`t.Add(24 * time.Hour)` goes 24 hours forward. On the day of a clock change, that is 8:00 or 10:00 and not 9:00.
`t.AddDate(0, 0, 1)` goes to the same clock time on the next day. The planner uses `AddDate` for days, and `time.Date(…, minute, …)`
for a time in the day. `time.Date` accepts 570 minutes and makes 9:30 from them. `TestFreeAfterAClockChange` checks this.

Do not compare two times with `==`, because `==` also compares the time zone. `a.Equal(b)` asks if they are the same moment.

## 99. An array is a value

`[3]bool` is an array: its length is a part of its type. Go compares two arrays with `==`, so a test can write
`done() != [3]bool{true, true, false}`. A slice such as `[]bool` cannot do this and needs `slices.Equal`.

## 100. A channel without a buffer hands over one value

`answers: make(chan string)` in `internal/connect/session.go` has no buffer. A send waits until another goroutine receives, so the value
goes from hand to hand and never waits in between. The login of Telegram runs in one goroutine and waits in `ask`:

```go
select {
case text := <-s.answers:
	return text, nil
case <-ctx.Done():
	return "", ctx.Err()
}
```

The window calls `Answer` in another goroutine, and `s.answers <- text` gives the text to the login. Both sides also wait for
`ctx.Done()`. Without it, a login that stopped would leave the other goroutine waiting forever.

## 101. Keep the cancel function, so that another goroutine can stop the work

`context.WithCancel` gives a context and a function that ends it. Usually the same function calls it with `defer`. In
`Session.begin`, the session also keeps it in the field `stop`, because the Stop button arrives in another goroutine. A cancel
function is safe to call from any goroutine and more than one time. The field itself is not safe, so `mu` guards it. `stop`
also says if work runs: it is `nil` when nothing runs, and a second `Connect` then gives an error.

## 102. A type that is a function

`type zone func(wall time.Time) time.Time` in `internal/ics/zone.go` gives a name to a kind of function. A zone of the computer and a zone that
a calendar file describes work in different ways, but both become a `zone`, and the caller writes `z(wall)` for each of them.
`inLocation(l)` makes such a function and keeps `l` in it (see section 24). With only one method, an interface would need two
types for the same result. The zero value of a function type is `nil`, and a call of it stops the program. So `readEvent` checks `e.zone == nil`.

## 103. A struct as the key of a map

`wanted := map[Task]bool{}` in `plan.Import` uses a whole task as the key. This works because each field of `Task` can be compared with
`==`. A struct with a slice, a map or a function in it does not compile as a key. Two tasks are the same key only when all fields are
the same, so the code sets `t.ID = 0` before it looks: the file does not know our numbers.

A `time.Time` in a key also compares its time zone (see section 98). Here both times are in `time.Local`. In `internal/app/reports.go`, the
key is `once{day, key}` with two texts, which is safer.

## 104. A fuzz test

`FuzzRead` in `internal/ics/ics_test.go` gives random text to `ics.Read`. `f.Add` gives a first example, and Go changes it to reach new parts of
the code. The test does not know the correct answer, so it checks what must always be true: no panic, and no meeting before the first day.

`go test` runs only the examples. `go test -fuzz FuzzRead -fuzztime 20s ./ics` searches for new ones. When it finds a problem, it saves the
text in `testdata/fuzz`, and each later `go test` tries that text again. Use it for code that reads text of other people.

## 105. A function in place of a value

`Options.Rules` in `internal/app/app.go` was a `rules.Set`, and now it is a `func() (rules.Set, error)`. A value is a copy from the start of
the program, so an app that runs for weeks applied old rules. A function reads the file at each call. `config.Rules` without `()` is
the function itself, not its result, so `cmd/zing-app/main.go` gives it to the app directly. A test gives a small function of its own.

## 106. One mutex for all the functions that use a map

`internal/config/settings.go` has one `mu` for the map `loaded`. `FromEnvironment` takes the lock and calls `outside`, which takes no lock.
`load` has the lock already and also calls `outside`. If it called `FromEnvironment`, it would wait for itself forever:
a `sync.Mutex` does not know who holds it. So one function locks, and an inner function without a lock does the work.

## 107. A regular expression with raw text

`automaticName` in `internal/core/sender.go` finds addresses such as `no-reply@`. The pattern is in backquotes, so Go reads each `\` as it is. In
double quotes, each `\` needs a second one. `regexp.MustCompile` runs one time, when the program starts, and stops the program when the
pattern is wrong, so a test finds the mistake immediately. `^` and `$` are the start and the end of the text, and `(a|b)` means a or b.
Without `^`, `system` would also fit `ana.system@`. The regular expressions of Go never get slow on a strange text, which some other
languages cannot promise. That matters here, because other people write the address.

## 108. A function that returns a function, and a style that is a value

`lipgloss.LightDark(dark)` in `internal/tui/view.go` returns a function. We keep it in `pick`, and `pick(light, dark)` then gives the color
for the background of the terminal. The returned function remembers `dark`, so we write the question only one time.

A `lipgloss.Style` is a struct, not a pointer. `bold.Foreground(c)` gives a new style and does not change `bold`. The zero value of
`tones` holds two empty styles, which change nothing, so a test can use a `model` without tones.

The terminal tells its background later, as a message. `Init` asks with `tea.RequestBackgroundColor`. This is a function without
`()`: we give the function itself to `tea.Batch`, and Bubble Tea calls it.

## 109. A zero value that means the usual choice, and `omitzero`

`plan.Hours` has the working hours of the user. `OrDefault` gives Monday to Friday, 9:00 to 17:00, when `Days` is empty. A `Plan{}` without
hours thus works, and a computer that never saved hours behaves as before. The method has the receiver `h Hours`, not `h *Hours`: it gets a
copy, so it can only return new hours and never change the ones of the caller. But a slice in the copy still points to the same days.

`json:"hours,omitzero"` leaves the field out when it has its zero value. `omitempty` does not do this for a struct: it leaves out only
`false`, `0`, `""`, `nil` and an empty slice or map.

`time.Weekday` is a type with the base type `int`, and Sunday is 0. JSON writes it as a number. JavaScript counts its days the same way, so
the page needs no translation.

## 110. One error value that many packages share

`adapter.ErrWait` is a variable that holds an error. Each source puts it in its own text with `%w`:
`fmt.Errorf("telegram: %w. The next try is in %s.", adapter.ErrWait, wait)`. The text is different each time, but
`errors.Is(err, adapter.ErrWait)` still finds the value inside. So `zing doctor` does not compare texts.

`errors.Is` looks for one value. `errors.As` looks for a type and gives you its fields, such as the code 429 in a `StatusError`.
`Waits` in `internal/adapter/adapter.go` uses both. For a nil error, both give false, so `Waits` needs no extra check.

## 111. A field that JSON does not show

`Later` in `internal/app/view.go` has the field `until` with a small first letter. Only the package `app` can use it, and `json.Marshal` leaves it
out. So Go keeps the exact time for itself, and the page gets only `at`, `id`, `name` and `text`. The page sends back the `id`, and
`laterAt` calculates the time again, because "In 2 hours" must count from the click and not from the last time that the page loaded.

## 112. A clock time that does not exist

In spring, the clock jumps from 02:00 to 03:00, so 02:30 does not exist on that day. `time.ParseInLocation` gives no error for it: it gives
a different time. `parseWhen` in `cmd/zing/remind.go` writes the result back with the same layout. When `at.Format(minuteLayout) != text`,
Go moved the time, and `zing` tells the user.

`time.Date(year, month, day, 0, start, 0, 0, zone)` takes the minutes of the day, also more than 59 (see section 58). It gives 09:00 on the
clock, also on that day. `midnight.Add(9 * time.Hour)` would give 10:00, because one hour of the night is not there (see section 98).

## 113. A constant made from constants, and named results

`const listSQL = itemsSQL + ...` in `internal/core/store/store.go` joins texts when Go builds the program. All queries of items share `itemsSQL`, so a
new column needs a change in one place, and `scanItem` reads all of them. A constant can use only constants, not the result of a function.

`parseWhen` returns `(at time.Time, hour bool, err error)`. The names tell the reader what each result is. They are also variables that start
with their zero value. In `if day, err := ...; err == nil {`, the `:=` makes a new `err` for this `if` only. The outer `err` does not change.
This is useful here, but it is a usual cause of a lost error.

## 114. One command after another in Bubble Tea, and the folder of a program

`exec.Cmd` has the field `Dir`. An empty `Dir` starts the program in the current folder, so `askAgent` in `internal/tui/tui.go` can always set it.

A `tea.Cmd` is a function that gives a message. The view calls it later, outside of `Update`. `askAgent` must first save that agents can read
the reminder, and only then start the agent. `tea.Batch` gives no order. So `askAgent` returns one new function: it writes to the store, and
then it returns `start()`, which is the message of the second command. With an error, it returns the error and never calls `start`.

## 115. Two structs with the same name, and a field that is private until code sets it

`core.Reminder` has what the item knows: the folder, the time and if agents can read it. `store.Reminder` has what a caller gives to save one.
The name of the package is a part of the type, so Go never mixes them. A caller of the store cannot set `Shared`, because `store.Reminder` has no
such field. The compiler thus protects a rule: only `ShareReminder` opens a reminder.

The zero value of `Shared` is `false`. A program that forgets the field shows too little and not too much (see section 74).

## 116. Closures that share the state of a test

`TestAgentsReadAReminderOnlyAfterC` makes the functions `read`, `private` and `afterC` inside the test. They use `st`, `sessions` and `t` without
parameters, because a closure sees the variables around it (see section 24). The test then reads as a list of steps. `t.Helper()` in each one makes Go
report the line of the step and not the line in the helper.

## 117. A map that can say "none", and a nil map

`Choices.Items` in `internal/choices/choices.go` has the project of single items. There the number 0 is an answer: "this item is in no project". A
missing key also gives 0. So `ProjectOf` uses `if id, ok := c.Items[it.Key]; ok {`. Only `ok` tells the two cases apart (see section 12).

The zero value of a map is `nil`. You can read a nil map, use `delete` on it and give it to `maps.DeleteFunc`. A write to it stops the
program with a panic. So `Move` makes the map with `map[string]int64{}` immediately before the first write.

`Move` and `DropProject` have the receiver `c *Choices`. With `c Choices`, the new map would go in a copy, and the caller would not see it.

## 118. A type that hides methods, and data in place of text

The desktop window gives each exported method of `App` to the page. So `AgentPlan` in `internal/app/agentplan.go` is a second type with an `*App` in the
field `app`. It can use the unexported helpers of `App`, because both are in one package. But the page cannot call its methods, and an agent cannot
call the methods of `App`.

`ChangeTask` returns a `PlanChange`, a struct with the task and the goal time that moved. It has no text, because a title can be private.
`Text(title Title)` makes the sentence later. `Title` is a function type (see section 102): the caller chooses which names the reader can see.

## 119. A pointer for "not given", and compare a struct with its zero value

`TaskChange.Goal` is `*int64`. `nil` means that the agent said nothing about the goal, and a pointer to 0 means "no goal". With an `int64`, both
would be 0. The JSON package does the same: a missing field stays `nil`.

`to == (TaskChange{})` asks if nothing changes. Go compares all fields. The parentheses are necessary in an `if`, because Go would read the `{` as
the start of the block. For a pointer, `==` compares the addresses and not the numbers, which is enough here: only `nil` counts.

## 120. One transaction for many steps

`EditPlanAs` in `internal/core/store/plan.go` reads the plan, changes it, finishes the item and saves the undo. All steps get the same `*sql.Tx`, so other
programs see all of them or none. `markDone(ctx, tx, key)` was a part of `Store.Done`. Now it gets the transaction as a parameter: `Done` starts one for it, and
`EditPlanAs` gives its own. A function that starts its own transaction cannot do this, because SQLite lets only one writer in at a time.

`UndoAgentPlan` also asks and writes in one transaction. If it asked first and wrote later, the user could change the plan between the two steps.

## 121. Compare values that have a time in them

`==` on two structs with a `time.Time` also compares the pointer to the time zone. The same time from JSON and from the database can thus be different.
`hasRows` in `internal/core/store/plan.go` writes both rows as JSON and compares the texts. `t.Equal(u)` compares only the moment, but it works for one time and not for
a full struct.

A text type gives names to a fixed set of values: `type action string` with the constants `added`, `moved` and others. The compiler accepts no variable of the type
`string` there. The field `did` in `PlanChange` is not exported, so only the package `app` can set it.

## 122. Run one function on two values

`EditChoicesForAgent` in `internal/core/store/store.go` gets the change as a function, `edit func(*choices.Choices) error`. It runs the function two times: on the
choices before the last change of the user, and on the choices of now. So "Undo" in the app goes back to choices that also have the change of the agent.

The function in `MoveItem` writes its answer to `text`, a variable outside of it (see section 24). The second run writes over the answer of the first.
So the store runs the function on the choices of now last. The order is a part of the contract of such a function.

`if data, err := editKeepingRules(before, edit); err == nil { old = data }` makes a new `err` that lives only in the `if`. An error there is not a problem of the
caller: the old choices then stay as they were.

## 123. A copy of a struct still shares its slices

`editKeepingRules(c choices.Choices, ...)` gets a copy of the struct. But a slice in the copy points to the same array, and a map is the same map. A change of
`c.Projects[i].Places` in the copy is thus also visible in the original. This is safe here, because the caller reads `before` and `c` from the
database as two values and uses neither of them again.

To see if the rules changed, the function compares the result of `c.Rules(...)` before and after with `reflect.DeepEqual`. `Rules` makes new texts and new maps,
so a later change of the projects cannot change the saved result. `==` does not work here, because Go cannot compare slices.

## 124. A `switch` with conditions, and a comparison of two comparisons

`switch { case m.private: ... case ruled && old == to.ID: ... }` in `internal/app/agentchoices.go` has no value after `switch`. Go takes the first case that is true, so
the order has a meaning: the case for a private item comes first, and no later case can tell something about it. A comma means "or":
`case all && placeOld == to.ID && !own, !all && old == to.ID:`.

`(in.Key == "") == (in.Number == 0)` in `cmd/zing/mcp_projects.go` compares two `bool` values. It is true when both are missing and when both are there. So one
condition finds both errors.

## 125. A duration, a clock time and the next day

`focusEnd` in `internal/app/agentchoices.go` reads two forms. `time.ParseDuration("90m")` gives a `time.Duration`, which is a number of nanoseconds.
`time.Parse("15:04", "16:00")` gives a time in the year 0, so the function uses only its `Hour()` and `Minute()`. It tries the first form and goes on when
there is an error.

At 23:30, "00:30" is tomorrow. `now.Day()+1` works also on the last day of a month, because `time.Date` changes 32 January into 1 February.

`end.Sub(now) > maxFocus` compares two durations. `const maxFocus = 4 * time.Hour` has the type `time.Duration`, because `time.Hour` has it and the 4 has no
type of its own. `end.Sub(now)` counts the real time, also in the night when the clock changes.

## 126. The same function in two files, one for each system

`cmd/zing-app/libraries_linux.go` and `cmd/zing-app/libraries_other.go` both have a function `checkLibraries`. The first line of each file, such as
`//go:build purego && linux`, tells Go when to use the file. So each program gets only one of the two functions, and `main.go` calls it with no `if`.
The end `_linux.go` of a file name does the same: Go leaves the file out for other systems.

`tell(err)` stands before `os.Exit(1)`, because `os.Exit` stops the program at once. It runs no `defer` and nothing after it.

`type planName func(key string, imported bool, title string) (string, bool)` in `cmd/zing/plan.go` gives a name to a kind of function. `zing plan` needs one
function for a terminal and a different one for an agent. The named type tells the compiler, and the reader, that both have the same form.

## 127. A copy of the database, and a file that appears complete

`copyOld` in `internal/core/store/copy.go` writes the copy to a file with a temporary name. Then `os.Rename` gives it the real name in one step. So nobody ever sees
half a copy. `os.CreateTemp` makes a new name each time, and only the user can read the file (mode `0600`).

`defer os.Remove(tmp.Name())` removes the temporary file on each way out of the function. After the rename, this name does not exist, so the call does
nothing. Go evaluates `tmp.Name()` at the line with `defer`, and calls `os.Remove` at the end.

`VACUUM INTO ?` is SQLite: it writes a complete copy also while a different program uses the database. `PRAGMA user_version` is a number in the
file that SQLite keeps for the program. `setVersion` writes it in the same transaction as the new tables, so the number and the tables always agree.

`wg.Go(func() { ... })` in `internal/core/store/copy_test.go` starts a goroutine, and `wg.Wait()` waits for all of them. The test opens one database six times
at once, as `zingd`, `zing watch` and the app can do after an update.

## 128. The folder `internal`

All packages except `cmd` and `assets` are in `internal/`. This name has a special meaning in Go: only code below the folder that holds `internal` can
import what is inside. Here that folder is the root of the module, so all of Zingatia can use `github.com/sepcy/zingatia/internal/core`. In a different
module, `go build` stops with "use of internal package ... not allowed".

So we can change these packages at any time, because no other project can depend on them. The package keeps its name: the code still says `core.Item`. Only the
import path is longer, because the path is the folder and the name comes from the `package` line.

`filepath.WalkDir("../..", ...)` in `internal/ste/ste_test.go` starts two folders up. `go test` runs each test in the folder of its package, so a relative path
in a test changes when the package moves.

## 129. A test that reads the name of a type

`TestPageCallsRealMethods` in `internal/app/page_test.go` uses the package `reflect`, which looks at types while the program runs. `reflect.TypeFor[*App]()`
gives the type `*App`. `Elem()` goes from the pointer to `App`, and `PkgPath()` gives the path of its package. The page calls the Go methods by this path, as
a text. The compiler does not read texts in JavaScript, so a new folder name broke the page and every other test passed.

`MethodByName` finds only methods that start with a capital letter, on the type that you ask. The methods of `App` have a pointer receiver, so the test asks `*App`.

## 130. One number that many calls change

`Read` in `internal/ics/ics.go` has an amount of work for the full file: `left := work(maxWork)`. `work` is a type of our own that is an `int` inside, so it
can have the method `use`. The receiver is a pointer (`w *work`), and `Read` gives the address `&left` to each event. So all events take from the same number.
With `w work`, each call gets a copy, and the limit never comes.

`*w -= work(n)` changes the number behind the pointer. `work(n)` is a conversion: Go does not mix `int` and `work` in one calculation without it.

`errors.Is(err, errWork)` separates two kinds of error. A repetition that Zingatia cannot read leaves out one event. A file with too much work stops `Read`.

`moments` is a `map[int64]bool` with the seconds of each time. Two values of `time.Time` can be the same moment in different zones, and `==` then says
that they are different. `Unix()` gives the same number for both. A map also finds a time in one step, and a slice looks at each entry.

## 131. A variable that a function uses before it has its value

`run` in `cmd/zing-app/main.go` writes `var desktop *application.App` on one line and `desktop = application.New(...)` on the next. The function
`OnSecondInstanceLaunch` is a part of the options of `New`, and it uses `desktop`. With `desktop := application.New(...)`, the name does not exist until the
statement ends, so the compiler says "undefined: desktop".

A function in Go keeps the variable and not a copy of its value. This is a closure. At the time of the second start, `desktop` has its value, so the function works.

`ByPlace` in `internal/digest/digest.go` changes `groups[i].Items` and not `g.Items` of a loop, because `for _, g := range groups` gives a copy of each
struct. A change of the copy is lost. The map `at` keeps the place of each name in the slice, because a map alone has no order.

## 132. Two sources for one channel

`Clicks` in `internal/notify/notify.go` starts two `gdbus` programs, and both send to the channel `ids`. The caller sees one channel. This is a fan-in.

Only one goroutine can close a channel, and only after the last send: a send on a closed channel stops the program. So no reader closes `ids`. A third
goroutine waits with `monitors.Wait()` until the two readers end, and then it closes the channel.

`monitors.Go(f)` is new in Go 1.25. It does the three steps `Add(1)`, `go` and `defer Done()` of section 64 in one call.

`readClicks` takes an `io.Reader` and a `chan<- uint32`. The arrow says that the function can only send to the channel. The compiler refuses a read or a mistake in the direction.

## 133. Cut a suffix, and ask if it was there

`text` in `internal/service/login.go` writes a file for Linux or for macOS. `strings.CutSuffix(name, ".plist")` gives two values: the name without the
suffix, and a `bool` that says if the suffix was there. `strings.TrimSuffix` gives only the name, so you cannot see the difference.

`if id, mac := strings.CutSuffix(name, ".plist"); mac {` makes `id` and `mac` and then tests `mac`. Both names exist only inside the `if`.

`SearchPath` in `internal/service/new.go` gets `goos` as an argument and does not read `runtime.GOOS`. So a test on Linux can also test the result for macOS.
`filepath.SplitList` cuts a PATH at each `:`. On Windows it cuts at `;`.

## 134. A named type for a table, and a test that reads the source

`commands` in `cmd/zing/help.go` is a slice of the struct `command`. `{"add", "zing add [tool]...", "Connect ..."}` gives the values in the order of the
fields, without their names. This is short for a table in the same package. With many fields, write the names.

`slices.IndexFunc(commands, func(c command) bool { ... })` gives the place of the first entry for which the function says `true`, or -1.

`isFlag := func(i int) bool { ... }` is a function in a variable. It sees `args` of the function around it, so the caller gives only the place.

A `switch` without a value tests each `case` as an `if`, from top to bottom, and it stops at the first one that is true.

`TestHelpNamesAllCommands` reads `main.go` as text. So a new command without help stops the tests. `go test` runs in the folder of the package, so the path is `main.go`.

## 135. Embed a struct in a struct

`fakeInstaller` in `cmd/zing/update_test.go` has the field `installer` without a name. This is embedding. `f.openApp(...)` and `f.version` then work on
`fakeInstaller`, as if they were its own. It is not inheritance: `openApp` gets only the inner `installer`, and it does not know the fake around it.

The functions of the fake see `f`, because they are closures. So `f` must be a pointer: with a copy, `f.calls` of the test stays empty.

`releases.Install` without `()` is a method value: a function that keeps its receiver. So the field `install` can hold it.

`t.Context()` is new in Go 1.24. Go cancels this context when the test ends.

## 136. `:=` in a block makes a new variable, and a struct for two answers

`printJSON` in `cmd/zing/json.go` has this block:

```go
if !flags.owner {
	policy, err := config.Sharing()
	if err != nil {
		return err
	}
	items = policy.Items(items)
}
```

`policy, err :=` makes two new variables that live only between the braces. This `err` is not the `err` of the lines above: it hides that one
until the block ends. Here this is safe, because the block returns the error immediately.

`items = policy.Items(items)` uses `=` and not `:=`. So it changes the `items` of the function, and the lines after the block get the filtered list. With
`items := policy.Items(items)`, the block makes a new `items`. Here the compiler stops with "declared and not used". But if the block used the new `items` one time, the program
compiles, and the full list goes to the output. When a block must change a variable from outside, use `=`.

`parseJSONArgs` returned one `bool` before. With `--owner` it has two answers, and two results of the same type are easy to swap by mistake:
`all, owner := parse()` and `owner, all := parse()` both compile. The struct `jsonFlags` gives each answer a name. Its zero value means "no flag",
so `var flags jsonFlags` is a correct start, and `return jsonFlags{}, err` gives nothing with an error.

The `switch` has conditions (section 124). `case arg == "--all" && !flags.all` is true only for the first `--all`, so a second one goes to `default`
and gives the error.

## 137. Options as a struct in a struct, and flags with `|`

`popupWindow` in `cmd/zing-app/main.go` tells macOS how the small window must behave. `Mac: application.MacWindow{...}` is a struct
inside a struct. You write only the fields that you need, and each other field keeps its zero value.

`CollectionBehavior` holds several answers in one number. Each constant is one bit, for example `1 << 0` or `1 << 8`. The operator `|`
puts the bits together, so `A | B` means "A and also B". The same options compile on Linux, and only macOS reads them.
