package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
)

func TestParseUntil(t *testing.T) {
	zone := time.FixedZone("test", 3*60*60)
	now := time.Date(2026, 12, 31, 22, 15, 0, 0, zone)
	tests := []struct {
		text string
		want time.Time
	}{
		{"30m", now.Add(30 * time.Minute)},
		{"2h", now.Add(2 * time.Hour)},
		{"1h30m", now.Add(90 * time.Minute)},
		{"3d", time.Date(2027, 1, 3, 22, 15, 0, 0, zone)},
		{"tomorrow", time.Date(2027, 1, 1, 9, 0, 0, 0, zone)},
		{"", time.Time{}},
		{"0m", time.Time{}},
		{"-2h", time.Time{}},
		{"0d", time.Time{}},
		{"-1d", time.Time{}},
		{"1.5d", time.Time{}},
		{"9999999d", time.Time{}},
		{"soon", time.Time{}},
	}
	for _, tt := range tests {
		got, err := parseUntil(tt.text, now)
		if !got.Equal(tt.want) || (err != nil) != tt.want.IsZero() {
			t.Errorf("parseUntil(%q) = %v, %v, want %v", tt.text, got, err, tt.want)
		}
	}
}

func TestUntilText(t *testing.T) {
	now := time.Date(2026, 12, 16, 22, 0, 0, 0, time.UTC)
	tests := []struct {
		until time.Time
		want  string
	}{
		{time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC), "Thu 09:00"},
		{time.Date(2026, 12, 26, 22, 0, 0, 0, time.UTC), "Sat 26 Dec 22:00"},
	}
	for _, tt := range tests {
		if got := untilText(tt.until, now); got != tt.want {
			t.Errorf("untilText(%v) = %q, want %q", tt.until, got, tt.want)
		}
	}
}

func TestRunActions(t *testing.T) {
	ctx := context.Background()
	t.Setenv("ZINGATIA_DB", filepath.Join(t.TempDir(), "zingatia.db"))
	st, err := store.Open(config.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Upsert(ctx, []core.Item{{Key: "sentry:SHOP-2AF", Priority: core.Urgent}}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		args    string
		want    string
		wantErr bool
	}{
		{args: "seen", want: "zing marked 1 new item as seen.\n"},
		{args: "seen", want: "zing has no new items.\n"},
		{args: "undo", want: "zing has no action to undo.\n"},
		{args: "done SHOP-2AF", want: "zing marked sentry:SHOP-2AF as done.\n"},
		{args: "count", want: "⚑0 ●0 ○0\n"},
		{args: "undo", want: "zing reversed the done action for sentry:SHOP-2AF.\n"},
		{args: "count", want: "⚑1 ●0 ○0\n"},
		{args: "snooze 2AF 2h", want: "sentry:SHOP-2AF stays hidden until "},
		{args: "digest", want: "Nothing needs you.\n"},
		{args: "undo", want: "zing reversed the snooze action for sentry:SHOP-2AF.\n"},
		{args: "done", wantErr: true},
		{args: "done other", wantErr: true},
		{args: "snooze 2AF", wantErr: true},
		{args: "snooze 2AF soon", wantErr: true},
		{args: "undo now", wantErr: true},
		{args: "seen now", wantErr: true},
		{args: "open", wantErr: true},
		{args: "open SHOP-2AF", wantErr: true},
		{args: "open other", wantErr: true},
		{args: "ui now", wantErr: true},
	}
	for _, tt := range tests {
		var out strings.Builder
		err := run(ctx, strings.Fields(tt.args), &out)
		if (err != nil) != tt.wantErr || !strings.HasPrefix(out.String(), tt.want) {
			t.Errorf("zing %s = %q, %v, want %q", tt.args, out.String(), err, tt.want)
		}
	}
}
