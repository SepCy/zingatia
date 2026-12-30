package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/filelock"
)

const (
	// The first poll of GitLab or Sentry can take more than a minute. The user can end the wait with Enter.
	firstPollWait = 3 * time.Minute
	// The list must leave room on the screen for the text after it.
	firstItems = 10
)

var errEnter = errors.New("the user pressed Enter")

// pollState is what zingd did since zing started it. failing and waiting hold the names of tools.
type pollState struct {
	alive bool
	// dotted is true while the last line has dots and no end.
	dotted  bool
	failing []string
	waiting []string
}

// finish brings a user with one tool or more to the list and the notifications. changed has the tools of this run that work.
func (p prompter) finish(ctx context.Context, changed []string) error {
	fmt.Fprintln(p.out)
	if len(config.Sources()) == 0 {
		fmt.Fprintln(p.out, "zing has no tool yet. When you are ready, run zing add.")
		return nil
	}
	running, err := p.manager.Running(ctx)
	if err == nil && !running {
		err = p.manager.Ready(ctx)
	}
	if err != nil {
		p.noBackground(err)
		return nil
	}
	if !running && p.elsewhere() {
		fmt.Fprintln(p.out, "zingd already runs, but not as a service. It can run in Docker or in a terminal.")
		fmt.Fprintln(p.out, "zing does not start a second zingd. Start that zingd again, so that it reads the new settings.")
		fmt.Fprintln(p.out, "To see the list, run:\n  zing")
		return nil
	}
	if !running {
		wanted, err := p.yes("Run Zingatia in the background, with desktop notifications?", true)
		if err != nil {
			return err
		}
		if !wanted {
			p.byHand()
			fmt.Fprintln(p.out, "To run Zingatia in the background later, run:\n  zing service install")
			return nil
		}
	}
	if err := p.offerAddon(); err != nil {
		return err
	}
	got := pollState{alive: true}
	if len(changed) > 0 || !running {
		// A fast zingd can write its files before systemctl returns, so zing notes the old files first.
		dir := filepath.Dir(config.DBPath())
		old, before := stamps(dir), polled(dir)
		if err := p.start(ctx, running); err != nil {
			p.noBackground(err)
			return nil
		}
		got = p.firstPoll(ctx, old, before, waitFor(changed, running))
	}
	if err := p.firstList(ctx, got); err != nil {
		return err
	}
	p.whatNext(got)
	return nil
}

func (p prompter) noBackground(err error) {
	fmt.Fprintf(p.out, "zing cannot run Zingatia in the background. %s\n", clean.Line(err.Error()))
	p.byHand()
}

func (p prompter) byHand() {
	fmt.Fprintln(p.out, "To read your tools one time and see the list, run:\n  zing sync\n  zing")
	fmt.Fprintln(p.out, "For notifications, keep these two programs open, each in its own terminal:\n  zingd\n  zing watch")
}

// offerAddon comes before the wait for the first poll, because that wait reads the next line. zing add does not ask again.
func (p prompter) offerAddon() error {
	if p.command != "zing init" || p.addon.File == "" || p.addon.Installed() {
		return nil
	}
	fmt.Fprintln(p.out, "Zingatia tells you about new items when you come back from a break.")
	wanted, err := p.yes(fmt.Sprintf("Do you also want to see new items after a commit, a push or a test run?\nThis adds one line to %s.", p.addon.Place()), true)
	if err != nil || !wanted {
		return err
	}
	if err := p.addon.Install(); err != nil {
		fmt.Fprintf(p.out, "zing cannot add the line. %s\n", clean.Line(err.Error()))
		return nil
	}
	fmt.Fprintf(p.out, "zing added the line to %s. It works in each new terminal.\n", p.addon.Place())
	return nil
}

func (p prompter) start(ctx context.Context, running bool) error {
	work, text := p.manager.Start, "zing starts Zingatia in the background. "
	if running {
		work, text = p.manager.Restart, "Zingatia runs in the background. zing starts it again with the new settings. "
	}
	fmt.Fprint(p.out, text)
	defer fmt.Fprintln(p.out)
	return showProgress(p.out, func() error { return work(ctx) })
}

// stamps gives the time of status.txt, which zingd writes when it starts. The file system can store a time that is a bit older than time.Now,
// so zing looks for a change and does not compare with the clock.
func stamps(dir string) map[string]time.Time {
	old := map[string]time.Time{}
	if info, err := os.Stat(filepath.Join(dir, "status.txt")); err == nil {
		old["status.txt"] = info.ModTime()
	}
	return old
}

// waitFor gives the tools that zingd reads for the first time. Before a restart, zingd already reads the others.
func waitFor(changed []string, running bool) []string {
	var ids []string
	for _, src := range config.Sources() {
		if !running || slices.Contains(changed, src.ID()) {
			ids = append(ids, src.ID())
		}
	}
	return ids
}

// polled reads the line of each tool in polled.txt: "<tool> ok|failed <process>". zingd writes it when a tool answers.
func polled(dir string) map[string][]string {
	text, _ := os.ReadFile(filepath.Join(dir, "polled.txt"))
	lines := map[string][]string{}
	for _, line := range strings.Split(string(text), "\n") {
		if fields := strings.Fields(line); len(fields) == 3 {
			lines[fields[0]] = fields
		}
	}
	return lines
}

// firstPoll shows each tool when it answers. A line counts only when it comes from a zingd that did not write the old
// lines, so it does not need the clock, and a fast poll that ends before zing looks still counts.
func (p prompter) firstPoll(ctx context.Context, old map[string]time.Time, before map[string][]string, ids []string) pollState {
	fmt.Fprintln(p.out, "zing waits for the first answers of your tools. To see the list now, press Enter.")
	stopped, stop := p.untilEnter(ctx)
	defer stop()
	dir := filepath.Dir(config.DBPath())
	known := map[string]bool{}
	for _, fields := range before {
		known[fields[2]] = true
	}
	limit := time.NewTimer(p.patience)
	defer limit.Stop()
	tick := time.NewTicker(min(p.patience/100, 250*time.Millisecond))
	defer tick.Stop()
	// The dots show that zing still waits. A tool that answers starts a new line.
	dots := time.NewTicker(time.Second)
	defer dots.Stop()
	got := pollState{waiting: ids}
	p.check(ctx, dir, known, &got)
	for len(got.waiting) > 0 && stopped.Err() == nil {
		select {
		case <-stopped.Done():
		case <-limit.C:
			stop()
		case <-tick.C:
			p.check(ctx, dir, known, &got)
		case <-dots.C:
			if !got.dotted {
				fmt.Fprint(p.out, "  ")
			}
			fmt.Fprint(p.out, ".")
			got.dotted = true
		}
	}
	// The terminal already shows the Enter of the user as a new line.
	if got.dotted && !errors.Is(context.Cause(stopped), errEnter) {
		fmt.Fprintln(p.out)
	}
	got.alive = got.alive || changed(dir, "status.txt", old)
	for i, id := range got.waiting {
		got.waiting[i] = toolName(id)
	}
	return got
}

// untilEnter gives a context that Enter or Ctrl+C ends. The end of the input does not end it: a pipe can end early.
// No question comes after the wait, so the line that it reads is not lost.
func (p prompter) untilEnter(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, stopSignal := p.interrupt(ctx)
	ctx, cancel := context.WithCancelCause(ctx)
	go func() {
		if _, err := p.in.ReadString('\n'); err == nil {
			cancel(errEnter)
		}
	}()
	return ctx, func() {
		cancel(nil)
		stopSignal()
	}
}

// check shows the tools that answered since the last check, and takes them out of the wait.
func (p prompter) check(ctx context.Context, dir string, known map[string]bool, got *pollState) {
	lines := polled(dir)
	got.waiting = slices.DeleteFunc(got.waiting, func(id string) bool {
		fields, ok := lines[id]
		if !ok || known[fields[2]] {
			return false
		}
		got.alive = true
		p.answered(ctx, id, fields[1] == "ok", got)
		return true
	})
}

func (p prompter) answered(ctx context.Context, id string, ok bool, got *pollState) {
	if got.dotted {
		fmt.Fprintln(p.out)
		got.dotted = false
	}
	name := toolName(id)
	if !ok {
		got.failing = append(got.failing, name)
		fmt.Fprintf(p.out, "  %s: zingd cannot read it now.\n", name)
		return
	}
	switch n := countItems(ctx, id); n {
	case 1:
		fmt.Fprintf(p.out, "  %s: 1 item.\n", name)
	default:
		fmt.Fprintf(p.out, "  %s: %d items.\n", name, n)
	}
}

func countItems(ctx context.Context, source string) int {
	st, err := store.Open(config.DBPath())
	if err != nil {
		return 0
	}
	defer st.Close()
	items, _ := st.List(ctx)
	n := 0
	for _, it := range items {
		if it.Source == source {
			n++
		}
	}
	return n
}

func toolName(id string) string {
	if i := slices.IndexFunc(connections, func(c connection) bool { return c.id == id }); i >= 0 {
		return connections[i].name
	}
	return id
}

func changed(dir, name string, old map[string]time.Time) bool {
	info, err := os.Stat(filepath.Join(dir, name))
	if err != nil {
		return false
	}
	before, existed := old[name]
	return !existed || !info.ModTime().Equal(before)
}

// otherZingd finds a zingd outside the service manager: one with the lock of this data, or one in Docker or in a terminal.
func otherZingd(dir string) bool {
	release, ok, err := filelock.TryLock(filepath.Join(dir, "zingd.lock"))
	if err == nil && !ok {
		return true
	}
	if err == nil {
		release()
	}
	return exec.Command("pgrep", "-x", "zingd").Run() == nil
}

func (p prompter) firstList(ctx context.Context, got pollState) error {
	st, err := store.Open(config.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()
	items, err := visible(ctx, st, p.out)
	if err != nil {
		return err
	}
	fmt.Fprintln(p.out)
	if len(items) == 0 {
		// An empty list proves nothing while a tool did not answer.
		if len(got.waiting) == 0 && len(got.failing) == 0 {
			fmt.Fprintln(p.out, "Nothing needs you.")
		}
		return nil
	}
	shown := items[:min(len(items), firstItems)]
	if err := printItems(shown, p.out); err != nil {
		return err
	}
	if rest := len(items) - len(shown); rest > 0 {
		fmt.Fprintf(p.out, "The number of other items is %d.\n", rest)
	}
	return st.MarkSeen(ctx, shown)
}

func (p prompter) whatNext(got pollState) {
	switch {
	case !got.alive:
		fmt.Fprintln(p.out, "zingd does not answer yet. To find the cause, run:\n  zing doctor")
	case len(got.failing) > 0:
		fmt.Fprintf(p.out, "zingd cannot read %s now. To find the cause, run:\n  zing doctor\n", strings.Join(got.failing, ", "))
	}
	if len(got.waiting) > 0 && got.alive {
		fmt.Fprintf(p.out, "Zingatia still reads %s. The first time can take some minutes. New items come by themselves.\n", strings.Join(got.waiting, ", "))
	}
	fmt.Fprintln(p.out, "\nWhere are the notifications? They appear on the desktop of this computer, like those of your other programs.")
	fmt.Fprintln(p.out, "Urgent items come at once. The others wait for your next break or for the digest.")
	fmt.Fprintln(p.out, "\nTo see the list at any time, run:\n  zing")
	fmt.Fprintln(p.out, "To choose your breaks, press b in the list.")
	fmt.Fprintln(p.out, "To add or change a tool, run:\n  zing add")
}
