package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/rules"
)

func TestWriteSummaries(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	err = st.Upsert(ctx, []core.Item{{Key: "WEB-1", Kind: core.KindError, Priority: core.Urgent, Title: "Checkout fails", Updated: time.Now()}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "status.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := writeSummaries(ctx, st, dir); err != nil {
		t.Fatal(err)
	}
	newText, err := os.ReadFile(filepath.Join(dir, "new.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(newText), "urgent\tWEB-1\t") {
		t.Errorf("new.tsv = %q, want the item WEB-1", newText)
	}
	if err := st.MarkSeen(ctx, []core.Item{{Key: "WEB-1", Updated: time.Now().Add(time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	if err := writeSummaries(ctx, st, dir); err != nil {
		t.Fatal(err)
	}
	urgentText, err := os.ReadFile(filepath.Join(dir, "urgent.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(urgentText), "urgent\tWEB-1\t") {
		t.Errorf("urgent.tsv = %q, want the seen item WEB-1", urgentText)
	}

	tests := []struct {
		name string
		want string
	}{
		{"digest.md", "1 item needs you.\n- Checkout fails (WEB-1, 0m)\n"},
		{"status.txt", "⚑1 ●0 ○0\n"},
	}
	for _, tt := range tests {
		got, err := os.ReadFile(filepath.Join(dir, tt.name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != tt.want {
			t.Errorf("%s = %q, want %q", tt.name, got, tt.want)
		}
	}
	left, err := filepath.Glob(filepath.Join(dir, "*.tmp*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) > 0 {
		t.Errorf("temp files stay: %v", left)
	}
}

func TestDigestFileKeepsPrivateText(t *testing.T) {
	t.Setenv("ZINGATIA_AGENT_HIDE", "acme/hidden")
	t.Setenv("ZINGATIA_AGENT_SHARE", "")
	ctx, dir := context.Background(), t.TempDir()
	st, err := store.Open(filepath.Join(dir, "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	err = st.Upsert(ctx, []core.Item{
		{Key: "telegram:42", Kind: core.KindMessage, Priority: core.Urgent, Source: "telegram", Title: "Mira: zebra", Updated: time.Now()},
		{Container: "acme/hidden", Key: "gitlab:acme/hidden#2", Kind: core.KindIssue, Priority: core.ForYou, Source: "gitlab", Title: "zebra", Updated: time.Now()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeSummaries(ctx, st, dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "digest.md"))
	if want := "1 item needs you.\n- Private message (telegram:42, 0m)\n"; err != nil || string(got) != want {
		t.Errorf("digest.md = %q, %v, want %q", got, err, want)
	}
}

func TestServeRefreshesSummaries(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Upsert(ctx, []core.Item{{Key: "WEB-1", Priority: core.Urgent}}); err != nil {
		t.Fatal(err)
	}
	refreshes := make(chan time.Time)
	stopped := make(chan struct{})
	go func() {
		serve(ctx, st, nil, rules.Default(), dir, nil, refreshes)
		close(stopped)
	}()

	refreshes <- time.Now()
	if err := st.Done(ctx, "WEB-1"); err != nil {
		t.Fatal(err)
	}
	refreshes <- time.Now()
	// The channel has no buffer, so this send ends only after the write above.
	refreshes <- time.Now()
	cancel()
	<-stopped

	got, err := os.ReadFile(filepath.Join(dir, "status.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "⚑0 ●0 ○0\n"; string(got) != want {
		t.Errorf("status.txt = %q, want %q", got, want)
	}
}

// Later ends for each item with news, so the files name the item again.
func TestRefreshEndsASnooze(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	st, err := store.Open(filepath.Join(dir, "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	it := core.Item{Key: "WEB-1", Kind: core.KindError, Priority: core.Urgent, Title: "Checkout fails", Updated: time.Now().Add(-time.Hour)}
	if err := st.Upsert(ctx, []core.Item{it}); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkSeen(ctx, []core.Item{it}); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(-time.Second)
	if err := st.Snooze(ctx, "WEB-1", until); err != nil {
		t.Fatal(err)
	}
	refresh(ctx, st, dir)
	got, err := os.ReadFile(filepath.Join(dir, "new.tsv"))
	if want := "\t" + until.UTC().Format(time.RFC3339) + "\t"; err != nil || !strings.HasPrefix(string(got), "urgent\tWEB-1\t") || !strings.Contains(string(got), want) {
		t.Errorf("new.tsv = %q, %v, want WEB-1 with the time %q", got, err, want)
	}
}

type slowSource struct {
	release chan struct{}
}

func (slowSource) ID() string {
	return "slow"
}

func (s slowSource) Poll(context.Context, string) (adapter.Result, error) {
	<-s.release
	return adapter.Result{}, nil
}

func TestServeRefreshesDuringAPoll(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	slow := slowSource{make(chan struct{})}
	refreshes := make(chan time.Time)
	stopped := make(chan struct{})
	go func() {
		serve(ctx, st, []adapter.Source{slow}, rules.Default(), dir, nil, refreshes)
		close(stopped)
	}()
	if err := st.Upsert(ctx, []core.Item{{Key: "WEB-1", Priority: core.Urgent}}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case refreshes <- time.Now():
		case <-time.After(5 * time.Second):
			t.Error("serve waits for the slow source")
		}
	}
	got, err := os.ReadFile(filepath.Join(dir, "status.txt"))
	if want := "⚑1 ●0 ○0\n"; string(got) != want {
		t.Errorf("status.txt = %q, %v, want %q", got, err, want)
	}

	cancel()
	select {
	case <-stopped:
		t.Error("serve stopped before its poll, so the store can close too early")
	case <-time.After(50 * time.Millisecond):
	}
	close(slow.release)
	<-stopped
}

type brokenSource struct{}

func (brokenSource) ID() string {
	return "gitlab"
}

func (brokenSource) Poll(context.Context, string) (adapter.Result, error) {
	return adapter.Result{}, errors.New("401 Unauthorized")
}

func TestPollWritesFailingSources(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	tests := []struct {
		name    string
		sources []adapter.Source
		want    string
	}{
		{"broken source", []adapter.Source{brokenSource{}}, "gitlab\n"},
		{"all sources work", nil, "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			poll(ctx, st, tt.sources, rules.Default(), dir)
			got, err := os.ReadFile(filepath.Join(dir, "failing.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("failing.txt = %q, want %q", got, tt.want)
			}
		})
	}
}

type busySource struct{}

func (busySource) ID() string {
	return "telegram"
}

func (busySource) Poll(context.Context, string) (adapter.Result, error) {
	return adapter.Result{}, fmt.Errorf("telegram: %w. The next try is in 3s.", adapter.ErrWait)
}

type goodSource struct{}

func (goodSource) ID() string {
	return "sentry"
}

func (goodSource) Poll(context.Context, string) (adapter.Result, error) {
	return adapter.Result{Items: []core.Item{{Key: "sentry:1", Source: "sentry", Title: "One"}}}, nil
}

// A poll keeps the lines of the sources that it does not read. Each line names this zingd.
func TestPollWritesEachSource(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	read := func() []string {
		text, err := os.ReadFile(filepath.Join(dir, "polled.txt"))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSpace(string(text)), "\n")
	}
	poll(ctx, st, []adapter.Source{brokenSource{}, goodSource{}}, rules.Default(), dir)
	first := read()
	if want := []string{"gitlab failed " + process, "sentry ok " + process}; !slices.Equal(first, want) {
		t.Fatalf("polled.txt = %q", first)
	}
	writeAtomic(filepath.Join(dir, "polled.txt"), "gitlab failed old\nsentry failed old\n")
	poll(ctx, st, []adapter.Source{goodSource{}}, rules.Default(), dir)
	second := read()
	if want := []string{"gitlab failed old", "sentry ok " + process}; !slices.Equal(second, want) {
		t.Errorf("after a second poll, polled.txt = %q, before %q", second, first)
	}
	poll(ctx, st, []adapter.Source{busySource{}}, rules.Default(), dir)
	if third := read(); !slices.Contains(third, "telegram waits "+process) {
		t.Errorf("after a poll that must wait, polled.txt = %q", third)
	}
}

func TestPollReportsWrongTelegramSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZINGATIA_DB", filepath.Join(dir, "zingatia.db"))
	for _, v := range []string{"GITHUB_NOTIFICATIONS_TOKEN", "GITLAB_TOKEN", "GMAIL_CLIENT_ID", "JMAP_TOKEN", "OUTLOOK_CLIENT_ID", "SENTRY_TOKEN", "SLACK_TOKEN"} {
		t.Setenv(v, "")
	}
	t.Setenv("TELEGRAM_APP_HASH", "hash")
	t.Setenv("TELEGRAM_APP_ID", "123")
	t.Setenv("TELEGRAM_WATCH", "private,channels")
	st, err := store.Open(config.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var logs bytes.Buffer
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))

	poll(context.Background(), st, config.Sources(), rules.Default(), dir)
	got, err := os.ReadFile(filepath.Join(dir, "failing.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "telegram\n" {
		t.Errorf("failing.txt = %q, want %q", got, "telegram\n")
	}
	for _, want := range []string{"TELEGRAM_WATCH", "channels", "listed, private, mentions"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log %q does not contain %q", logs.String(), want)
		}
	}
}

func TestItemsTSV(t *testing.T) {
	changed := time.Date(2026, 12, 18, 10, 30, 0, 0, time.FixedZone("test", 3*60*60))
	updated := changed.Add(time.Hour)
	tests := []struct {
		name string
		item core.Item
		want string
	}{
		{
			"plain",
			core.Item{Container: "web", Key: "sentry:WEB-1", Priority: core.Urgent, Source: "sentry", Title: "Checkout fails", Changed: changed, Updated: updated},
			"urgent\tsentry:WEB-1\tsentry\tweb\t2026-12-18T07:30:00Z\tCheckout fails\n",
		},
		{
			"tabs and line breaks",
			core.Item{Container: "Team\tchat", Key: "telegram:1", Priority: core.ForYou, Source: "telegram", Title: "Hi\tall\nsee\r\nthis\rnow", Changed: changed, Updated: updated},
			"for_you\ttelegram:1\ttelegram\tTeam chat\t2026-12-18T07:30:00Z\tHi all see this now\n",
		},
		{
			"escape codes",
			core.Item{Container: "web\u202e", Key: "gitlab:1", Priority: core.ForYou, Source: "gitlab", Title: "Fix\x1b[2J it", Changed: changed, Updated: updated},
			"for_you\tgitlab:1\tgitlab\tweb\t2026-12-18T07:30:00Z\tFix[2J it\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := itemsTSV([]core.Item{tt.item}); got != tt.want {
				t.Errorf("itemsTSV = %q, want %q", got, tt.want)
			}
		})
	}
	if got := itemsTSV(nil); got != "" {
		t.Errorf("itemsTSV(nil) = %q, want no bytes", got)
	}
}

func TestUrgentOnly(t *testing.T) {
	urgent := core.Item{Key: "a", Priority: core.Urgent}
	forYou := core.Item{Key: "b", Priority: core.ForYou}
	fyi := core.Item{Key: "c", Priority: core.FYI}
	tests := []struct {
		name  string
		items []core.Item
		want  []string
	}{
		{"none", nil, nil},
		{"mixed", []core.Item{urgent, forYou, fyi}, []string{"a"}},
		{"no urgent", []core.Item{forYou, fyi}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, it := range urgentOnly(tt.items) {
				got = append(got, it.Key)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("urgentOnly = %v, want %v", got, tt.want)
			}
		})
	}
}

// Two zingd on the same data poll each source twice and send each notification twice.
func TestClaim(t *testing.T) {
	dir := t.TempDir()
	release, err := claim(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := claim(dir); err == nil || !strings.Contains(err.Error(), "zingd already runs") {
		t.Errorf("second claim: %v", err)
	}
	release()
	again, err := claim(dir)
	if err != nil {
		t.Errorf("claim after the release: %v", err)
	} else {
		again()
	}
}
