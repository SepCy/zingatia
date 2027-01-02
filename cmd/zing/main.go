package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/sepcy/zingatia/internal/adapter/gmail"
	"github.com/sepcy/zingatia/internal/adapter/telegram"
	"github.com/sepcy/zingatia/internal/agent"
	"github.com/sepcy/zingatia/internal/browser"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/collect"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/digest"
	"github.com/sepcy/zingatia/internal/rules"
	"github.com/sepcy/zingatia/internal/shell"
	"github.com/sepcy/zingatia/internal/tui"
	"golang.org/x/term"
)

var headings = map[core.Priority]string{
	core.FYI:    "For information",
	core.ForYou: "For you",
	core.Urgent: "Urgent",
}

// A title shorter than this is hard to read, so a narrow terminal wraps the line.
const minTitle = 20

func main() {
	args := os.Args[1:]
	err := config.LoadSettings()
	_, help := helpTopic(args)
	// zing doctor must also run with a broken settings file, because it tells the user what is wrong.
	if err == nil || help || slices.Equal(args, []string{"doctor"}) {
		err = run(context.Background(), args, os.Stdout)
	}
	if err != nil {
		// An error can hold text from a server.
		fmt.Fprintln(os.Stderr, "zing:", clean.Text(err.Error()))
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if topic, ok := helpTopic(args); ok {
		return printHelp(topic, out)
	}
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	// These commands do not read the items, so they must not make a database.
	switch cmd {
	case "--version", "version":
		return printVersion(out)
	case "add":
		return setup(ctx, "zing add", args[1:], os.Stdin, out)
	case "app":
		return openApp(ctx, args[1:], os.Stdin, out)
	case "doctor":
		return doctor(ctx, args[1:], out)
	case "init":
		return setup(ctx, "zing init", args[1:], os.Stdin, out)
	case "service":
		return manageService(ctx, args[1:], os.Stdin, out)
	case "update":
		return updateZing(ctx, args[1:], os.Stdin, out)
	default:
		return runWithStore(ctx, cmd, args, out)
	}
}

func runWithStore(ctx context.Context, cmd string, args []string, out io.Writer) error {
	st, err := store.Open(config.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()
	switch cmd {
	case "":
		if interactive(out) {
			return ui(ctx, st, nil)
		}
		return list(ctx, st, out)
	case "--json":
		return printJSON(ctx, st, args[1:], out)
	case "auth":
		return login(ctx, args[1:], out)
	case "count":
		return count(ctx, st, out)
	case "digest":
		return printDigest(ctx, st, out)
	case "done":
		return done(ctx, st, args[1:], out)
	case "explain":
		return explain(ctx, st, args[1:], out)
	case "mcp":
		return serveMCP(ctx, st, args[1:])
	case "open":
		return openItem(ctx, st, args[1:], out)
	case "plan":
		return printPlan(ctx, st, args[1:], out)
	case "remind":
		return remind(ctx, st, args[1:], out)
	case "seen":
		return markSeen(ctx, st, args[1:], out)
	case "snooze":
		return snooze(ctx, st, args[1:], out)
	case "sync":
		return syncSources(ctx, st)
	case "telegram":
		return telegramChats(ctx, args[1:], out)
	case "ui":
		return ui(ctx, st, args[1:])
	case "undo":
		return undo(ctx, st, args[1:], out)
	case "watch":
		return watch(ctx, st, args[1:])
	default:
		return unknownCommand(cmd)
	}
}

// A person at a terminal gets the full-screen view. A pipe or a script gets the plain list.
func interactive(out io.Writer) bool {
	f, ok := out.(*os.File)
	return ok && term.IsTerminal(int(f.Fd())) && term.IsTerminal(int(os.Stdin.Fd()))
}

func list(ctx context.Context, st *store.Store, out io.Writer) error {
	items, err := visible(ctx, st, out)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		fmt.Fprintln(out, "Nothing needs you.")
		return nil
	}
	if err := printItems(items, out); err != nil {
		return err
	}
	return st.MarkSeen(ctx, items)
}

// An agent reads the output through a pipe, so only a terminal gets the full text.
func visible(ctx context.Context, st *store.Store, out io.Writer) ([]core.Item, error) {
	items, err := st.List(ctx)
	if err != nil || terminal(out) {
		return items, err
	}
	policy, err := config.Sharing()
	if err != nil {
		return nil, err
	}
	return policy.Items(items), nil
}

func printItems(items []core.Item, out io.Writer) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	room := titleRoom(items, width(out))
	// The store sorts by priority, and a reminder is for the user. So only that part changes its order.
	items = slices.Clone(items)
	slices.SortStableFunc(items, func(a, b core.Item) int { return cmp.Compare(position(a), position(b)) })
	current := ""
	for _, it := range items {
		if h := heading(it); h != current {
			current = h
			fmt.Fprintln(w, strings.ToUpper(current))
		}
		fmt.Fprintf(w, "  %s\t%s\t%s\t%s\n", clean.Line(it.Key), clean.Line(it.Container), cut(it.Title, room), digest.Age(it.Updated, time.Now()))
	}
	return w.Flush()
}

func position(it core.Item) int {
	if it.Source == core.SourceReminder {
		// Between urgent and for you.
		return 1
	}
	return 2 * slices.Index(core.Priorities, it.Priority)
}

func heading(it core.Item) string {
	if it.Source == core.SourceReminder {
		return "Reminders"
	}
	return headings[it.Priority]
}

func terminal(out io.Writer) bool {
	f, ok := out.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// width is 0 when the output is not a terminal, for example a pipe: then titles stay whole.
func width(out io.Writer) int {
	f, ok := out.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return 0
	}
	w, _, err := term.GetSize(int(f.Fd()))
	if err != nil {
		return 0
	}
	return w
}

// The title gets the width that the indent, key, container, age and the gaps between them leave.
func titleRoom(items []core.Item, width int) int {
	if width == 0 {
		return 0
	}
	var key, container int
	for _, it := range items {
		key = max(key, utf8.RuneCountInString(clean.Line(it.Key)))
		container = max(container, utf8.RuneCountInString(clean.Line(it.Container)))
	}
	const indent, gaps, age = 2, 3 * 2, 4
	return max(width-indent-key-container-age-gaps, minTitle)
}

func cut(title string, room int) string {
	title = clean.Line(title)
	if room == 0 || utf8.RuneCountInString(title) <= room {
		return title
	}
	return string([]rune(title)[:room-1]) + "…"
}

func login(ctx context.Context, args []string, out io.Writer) error {
	source := ""
	if len(args) == 1 {
		source = args[0]
	}
	switch source {
	case "gmail":
		cfg, err := config.Gmail()
		if err != nil {
			return err
		}
		return gmail.Login(ctx, cfg, out)
	case "outlook":
		cfg, err := config.Outlook()
		if err != nil {
			return err
		}
		return deviceLogin(ctx, cfg.Login(), browser.Open, out)
	case "telegram":
		cfg, err := config.Telegram()
		if err != nil {
			return err
		}
		return telegram.Login(ctx, cfg, os.Stdin, out)
	default:
		return errors.New("zing auth needs the name of a source. Use zing auth gmail, zing auth outlook or zing auth telegram.")
	}
}

func count(ctx context.Context, st *store.Store, out io.Writer) error {
	counts, err := st.Count(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, digest.Status(counts))
	return nil
}

func printDigest(ctx context.Context, st *store.Store, out io.Writer) error {
	items, err := st.List(ctx)
	if err != nil {
		return err
	}
	policy, err := config.Sharing()
	if err != nil {
		return err
	}
	_, err = io.WriteString(out, digest.Text(policy.Items(items), time.Now()))
	return err
}

func done(ctx context.Context, st *store.Store, args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("zing done needs one item. Use zing done <item>.")
	}
	it, err := st.Find(ctx, args[0])
	if err != nil {
		return err
	}
	if err := st.Done(ctx, it.Key); err != nil {
		return err
	}
	if err := st.MarkSeen(ctx, []core.Item{it}); err != nil {
		return err
	}
	fmt.Fprintf(out, "zing marked %s as done.\n", clean.Line(it.Key))
	return nil
}

func explain(ctx context.Context, st *store.Store, args []string, out io.Writer) error {
	if len(args) != 1 || args[0] == "" {
		return errors.New("zing explain needs one item key. For example: zing explain SHOP-2AF.")
	}
	set, err := activeRules(ctx, st)
	if err != nil {
		return err
	}
	it, err := st.Find(ctx, args[0])
	if err != nil {
		return err
	}
	shown := it
	if !terminal(out) {
		policy, err := config.Sharing()
		if err != nil {
			return err
		}
		var ok bool
		if shown, ok = policy.Item(it); !ok {
			return fmt.Errorf("zing has no item with the key %q.", args[0])
		}
	}
	fmt.Fprintf(out, "%s  %s\n", clean.Line(shown.Key), clean.Line(shown.Title))
	fmt.Fprintln(out, "The rules read these fields:")
	fields := rules.Fields(shown)
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		fmt.Fprintf(w, "  %s\t%s\n", k, clean.Line(fields[k]))
	}
	if err := w.Flush(); err != nil {
		return err
	}
	now := set.Prioritize(it)
	if r, ok := set.Match(it); ok && r.Line == 0 {
		fmt.Fprintf(out, "The choice %q in the desktop app gives the priority %s.\n", clean.Line(r.Name), now)
	} else if ok {
		fmt.Fprintf(out, "The rule %q (%s, line %d) gives the priority %s.\n", r.Name, set.File, r.Line, now)
	} else if it.Source == core.SourceReminder {
		fmt.Fprintln(out, "A reminder is always for you.")
	} else {
		fmt.Fprintf(out, "No rule in %s matches, so the priority is %s.\n", set.File, now)
	}
	if it.Priority != now {
		fmt.Fprintf(out, "The stored priority is %s. Run zing sync to apply the rules again.\n", it.Priority)
	}
	return st.MarkSeen(ctx, []core.Item{it})
}

func openItem(ctx context.Context, st *store.Store, args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("zing open needs one item. Use zing open <item>.")
	}
	it, err := st.Find(ctx, args[0])
	if err != nil {
		return err
	}
	if it.URL == "" {
		return fmt.Errorf("%s has no link to open.", clean.Line(it.Key))
	}
	// The user sees the link also when no browser opens, so the item counts as seen.
	if err := st.MarkSeen(ctx, []core.Item{it}); err != nil {
		return err
	}
	if err := browser.Open(ctx, it.URL); err != nil {
		return err
	}
	fmt.Fprintf(out, "zing opened %s in the browser.\n", clean.Line(it.Key))
	return nil
}

func markSeen(ctx context.Context, st *store.Store, args []string, out io.Writer) error {
	if len(args) != 0 {
		return errors.New("zing seen does not take an item. Use zing seen.")
	}
	items, err := st.Unseen(ctx)
	if err != nil {
		return err
	}
	if err := st.MarkSeen(ctx, items); err != nil {
		return err
	}
	switch len(items) {
	case 0:
		fmt.Fprintln(out, "zing has no new items.")
	case 1:
		fmt.Fprintln(out, "zing marked 1 new item as seen.")
	default:
		fmt.Fprintf(out, "zing marked %d new items as seen.\n", len(items))
	}
	return nil
}

func snooze(ctx context.Context, st *store.Store, args []string, out io.Writer) error {
	if len(args) != 2 {
		return errors.New("zing snooze needs an item and a time. Use zing snooze <item> <time>.")
	}
	now := time.Now()
	until, err := parseUntil(args[1], now)
	if err != nil {
		return err
	}
	it, err := st.Find(ctx, args[0])
	if err != nil {
		return err
	}
	if err := st.Snooze(ctx, it.Key, until); err != nil {
		return err
	}
	if err := st.MarkSeen(ctx, []core.Item{it}); err != nil {
		return err
	}
	fmt.Fprintf(out, "%s stays hidden until %s.\n", clean.Line(it.Key), untilText(until, now))
	return nil
}

// The location of now sets the meaning of "local time".
func parseUntil(text string, now time.Time) (time.Time, error) {
	if text == "tomorrow" {
		year, month, day := now.Date()
		return time.Date(year, month, day+1, 9, 0, 0, 0, now.Location()), nil
	}
	var until time.Time
	if number, isDays := strings.CutSuffix(text, "d"); isDays {
		if days, err := strconv.Atoi(number); err == nil {
			until = now.AddDate(0, 0, days)
		}
	} else if d, err := time.ParseDuration(text); err == nil {
		until = now.Add(d)
	}
	// The store keeps a year of four digits.
	if !until.After(now) || until.Year() > 9999 {
		return time.Time{}, fmt.Errorf("zing cannot use the time %q. Use 30m, 2h, 3d or tomorrow.", text)
	}
	return until, nil
}

// activeRules gives the rules that decide now: the choices of the desktop app, then the rules file.
func activeRules(ctx context.Context, st *store.Store) (rules.Set, error) {
	set, err := config.Rules()
	if err != nil {
		return rules.Set{}, err
	}
	chosen, err := st.Choices(ctx)
	if err != nil {
		return rules.Set{}, err
	}
	return chosen.Rules(set), nil
}

// After six days, a day name alone can mean two different days.
func untilText(until, now time.Time) string {
	if until.After(now.AddDate(0, 0, 6)) {
		return until.Format("Mon 2 Jan 15:04")
	}
	return until.Format("Mon 15:04")
}

func syncSources(ctx context.Context, st *store.Store) error {
	set, err := config.Rules()
	if err != nil {
		return err
	}
	return collect.Run(ctx, st, config.Sources(), set, nil)
}

func telegramChats(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 || args[0] != "chats" {
		return errors.New("zing telegram has one command. Use zing telegram chats, or zing telegram chats <name>.")
	}
	cfg, err := config.Telegram()
	if err != nil {
		return err
	}
	return telegram.Chats(ctx, cfg, strings.Join(args[1:], " "), out)
}

func ui(ctx context.Context, st *store.Store, args []string) error {
	if len(args) != 0 {
		return errors.New("zing ui does not take an item. Use zing ui.")
	}
	set, err := activeRules(ctx, st)
	if err != nil {
		return err
	}
	ag, err := config.Agent()
	if err != nil {
		return err
	}
	if ag.Command == "" {
		ag = agent.Installed(exec.LookPath)
	}
	policy, err := config.Sharing()
	if err != nil {
		return err
	}
	dir := filepath.Dir(config.DBPath())
	return tui.Run(ctx, st, set, dir, ag, policy, tui.Breaks{
		Addon: shell.Find(runtime.GOOS, dir),
		Load:  config.Breaks,
		Save:  config.SaveBreaks,
	})
}

func undo(ctx context.Context, st *store.Store, args []string, out io.Writer) error {
	if len(args) != 0 {
		return errors.New("zing undo does not take an item. Use zing undo.")
	}
	action, found, err := st.Undo(ctx)
	if err != nil {
		return err
	}
	if !found {
		fmt.Fprintln(out, "zing has no action to undo.")
		return nil
	}
	fmt.Fprintf(out, "zing reversed the %s action for %s.\n", action.Name, clean.Line(action.Key))
	return nil
}
