package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/collect"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/digest"
	"github.com/sepcy/zingatia/internal/filelock"
	"github.com/sepcy/zingatia/internal/rules"
)

// zing changes the store between two polls, and a snooze can end at any time.
const refreshInterval = 10 * time.Second

// A tab or a line break inside a field would start a new field or a new item.
func main() {
	err := config.LoadSettings()
	if err == nil {
		err = run()
	}
	if err != nil {
		slog.Error("zingd stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	interval, err := config.Interval()
	if err != nil {
		return err
	}
	set, err := config.Rules()
	if err != nil {
		return err
	}
	if _, err := config.Sharing(); err != nil {
		return err
	}
	sources := config.Sources()
	if len(sources) == 0 {
		return errors.New("zingd has no source. Put a source token in the settings file, or run zing init.")
	}
	release, err := claim(filepath.Dir(config.DBPath()))
	if err != nil {
		return err
	}
	defer release()
	st, err := store.Open(config.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	polls := time.NewTicker(interval)
	defer polls.Stop()
	refreshes := time.NewTicker(refreshInterval)
	defer refreshes.Stop()

	slog.Info("zingd started", "interval", interval, "rules", set.File, "sources", len(sources))
	serve(ctx, st, sources, set, filepath.Dir(config.DBPath()), polls.C, refreshes.C)
	return nil
}

// claim makes sure that this is the only zingd on the data. zing also looks at the lock before it starts a zingd.
func claim(dir string) (release func(), err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	release, ok, err := filelock.TryLock(filepath.Join(dir, "zingd.lock"))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("zingd already runs with the data in %s. Stop the other zingd first.", dir)
	}
	return release, nil
}

// A poll runs next to the loop, so the files show the items of a fast source while a slow source still works.
func serve(ctx context.Context, st *store.Store, sources []adapter.Source, set rules.Set, dir string, polls, refreshes <-chan time.Time) {
	var running sync.WaitGroup
	// The caller closes the store after serve, so the last poll must end first.
	defer running.Wait()
	polled := make(chan struct{}, 1)
	start := func() {
		running.Go(func() {
			poll(ctx, st, sources, set, dir)
			polled <- struct{}{}
		})
	}
	start()
	// A nil channel blocks for ever, so a second poll cannot start before the first one ends.
	var next <-chan time.Time
	for {
		refresh(ctx, st, dir)
		select {
		case <-ctx.Done():
			return
		case <-next:
			next = nil
			start()
		case <-polled:
			next = polls
		case <-refreshes:
		}
	}
}

// failing.txt names the sources that failed in the last poll, so the status line can warn about a broken source.
func poll(ctx context.Context, st *store.Store, sources []adapter.Source, set rules.Set, dir string) {
	err := collect.Run(ctx, st, sources, set, progress(filepath.Join(dir, "polled.txt")))
	if err != nil {
		slog.Warn("poll failed", "err", err)
	} else {
		slog.Info("polled")
	}
	failing := strings.Join(collect.Failed(err), " ")
	if err := writeAtomic(filepath.Join(dir, "failing.txt"), failing+"\n"); err != nil {
		slog.Warn("zingd did not write failing.txt", "err", err)
	}
}

// process is a name for this zingd. Its start time is only a name here: zing never compares it with the clock.
var process = strconv.FormatInt(time.Now().UnixNano(), 36)

// progress writes a line "<source> ok|failed|waits <process>" when a source ends its poll. zing init notes the lines before
// it starts zingd, and then waits for lines with a new process. So it needs no clock, and an old zingd cannot fool it.
func progress(path string) func(source string, err error) {
	var mu sync.Mutex
	lines := map[string]string{}
	if old, err := os.ReadFile(path); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(old)), "\n") {
			if source, _, ok := strings.Cut(line, " "); ok {
				lines[source] = line
			}
		}
	}
	return func(source string, err error) {
		result := "ok"
		switch {
		case adapter.Waits(err):
			result = "waits"
		case err != nil:
			result = "failed"
		}
		mu.Lock()
		defer mu.Unlock()
		lines[source] = source + " " + result + " " + process
		var text strings.Builder
		for _, key := range slices.Sorted(maps.Keys(lines)) {
			text.WriteString(lines[key] + "\n")
		}
		if err := writeAtomic(path, text.String()); err != nil {
			slog.Warn("zingd did not write polled.txt", "err", err)
		}
	}
}

func refresh(ctx context.Context, st *store.Store, dir string) {
	// The files must also name the items that come back now.
	if err := st.EndSnoozes(ctx); err != nil {
		slog.Warn("zingd did not end the snoozes", "err", err)
	}
	if err := writeSummaries(ctx, st, dir); err != nil {
		slog.Warn("zingd did not write the summary files", "err", err)
	}
}

func writeSummaries(ctx context.Context, st *store.Store, dir string) error {
	counts, err := st.Count(ctx)
	if err != nil {
		return err
	}
	items, err := st.List(ctx)
	if err != nil {
		return err
	}
	unseen, err := st.Unseen(ctx)
	if err != nil {
		return err
	}
	// The session hook gives digest.md to a model. The other files stay on the screen.
	policy, err := config.Sharing()
	if err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(dir, "digest.md"), digest.Text(policy.Items(items), time.Now())); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(dir, "new.tsv"), itemsTSV(unseen)); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(dir, "status.txt"), digest.Status(counts)+"\n"); err != nil {
		return err
	}
	// Seen urgent items stay in urgent.tsv, so the status line can name them until they are done.
	return writeAtomic(filepath.Join(dir, "urgent.tsv"), itemsTSV(urgentOnly(items)))
}

// The status line and the Claude Code hook read new.tsv and urgent.tsv with awk, so the format must not change.
// The hook tells the user about each key and time once, so the time column is Changed: an update that is not news must not make the hook speak again.
func itemsTSV(items []core.Item) string {
	var b strings.Builder
	for _, it := range items {
		fields := []string{string(it.Priority), it.Key, it.Source, it.Container, it.Changed.UTC().Format(time.RFC3339), it.Title}
		for i, f := range fields {
			fields[i] = clean.Line(f)
		}
		b.WriteString(strings.Join(fields, "\t") + "\n")
	}
	return b.String()
}

func urgentOnly(items []core.Item) []core.Item {
	var urgent []core.Item
	for _, it := range items {
		if it.Priority == core.Urgent {
			urgent = append(urgent, it)
		}
	}
	return urgent
}

// A reader must never see a partial file, so write a temporary file and then rename it.
func writeAtomic(path, text string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := tmp.WriteString(text); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
