package digest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/ste"
)

var now = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

func TestAge(t *testing.T) {
	tests := []struct {
		ago  time.Duration
		want string
	}{
		{5 * time.Minute, "5m"},
		{3 * time.Hour, "3h"},
		{47 * time.Hour, "47h"},
		{72 * time.Hour, "3d"},
	}
	for _, tt := range tests {
		if got := Age(now.Add(-tt.ago), now); got != tt.want {
			t.Errorf("Age(%v) = %q, want %q", tt.ago, got, tt.want)
		}
	}
}

func TestDue(t *testing.T) {
	noon, five := time.Date(0, 1, 1, 12, 0, 0, 0, time.UTC), time.Date(0, 1, 1, 17, 0, 0, 0, time.UTC)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 3, day, hour, minute, 0, 0, time.UTC) }
	tests := []struct {
		name      string
		times     []time.Time
		last, now time.Time
		want      bool
	}{
		{"before the time", []time.Time{noon, five}, at(9, 17, 0), at(10, 11, 59), false},
		{"at the time", []time.Time{noon, five}, at(9, 17, 0), at(10, 12, 0), true},
		{"told already", []time.Time{noon, five}, at(10, 12, 0), at(10, 12, 1), false},
		{"late", []time.Time{noon, five}, at(10, 12, 0), at(10, 22, 0), true},
		{"missed yesterday", []time.Time{noon, five}, at(9, 12, 0), at(10, 8, 0), true},
		{"first day of a month", []time.Time{five}, at(0, 12, 0), at(1, 8, 0), true},
		{"off", nil, at(1, 0, 0), at(10, 12, 0), false},
	}
	for _, tt := range tests {
		if got := Due(tt.times, tt.last, tt.now); got != tt.want {
			t.Errorf("%s: Due() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestStatus(t *testing.T) {
	tests := []struct {
		counts map[core.Priority]int
		want   string
	}{
		{nil, "⚑0 ●0 ○0"},
		{map[core.Priority]int{core.FYI: 12, core.ForYou: 3, core.Urgent: 1}, "⚑1 ●3 ○12"},
	}
	for _, tt := range tests {
		if got := Status(tt.counts); got != tt.want {
			t.Errorf("Status(%v) = %q, want %q", tt.counts, got, tt.want)
		}
	}
}

func TestText(t *testing.T) {
	item := func(key string, p core.Priority, title string) core.Item {
		return core.Item{Key: key, Priority: p, Title: title, Updated: now.Add(-2 * time.Hour)}
	}
	var many []core.Item
	manyWant := "12 items need you.\n"
	for i := 1; i <= 12; i++ {
		many = append(many, item(fmt.Sprintf("WEB-%d", i), core.ForYou, "Checkout fails"))
		if i <= MaxItems {
			manyWant += fmt.Sprintf("- Checkout fails (WEB-%d, 2h)\n", i)
		}
	}
	tests := []struct {
		name  string
		items []core.Item
		want  string
	}{
		{"empty", nil, "Nothing needs you.\n"},
		{"only information", []core.Item{item("WEB-1", core.FYI, "Slow query")}, "Nothing needs you.\n"},
		{"one item", []core.Item{item("WEB-1", core.Urgent, "Checkout fails")},
			"1 item needs you.\n- Checkout fails (WEB-1, 2h)\n"},
		{"keeps the order and drops information", []core.Item{
			item("WEB-2", core.Urgent, "Login fails"),
			item("WEB-3", core.ForYou, "Search fails"),
			item("WEB-4", core.FYI, "Slow query"),
		}, "2 items need you.\n- Login fails (WEB-2, 2h)\n- Search fails (WEB-3, 2h)\n"},
		{"one line for each item", []core.Item{item("WEB-1", core.Urgent, "Checkout\nfails\r\n\tagain")},
			"1 item needs you.\n- Checkout fails again (WEB-1, 2h)\n"},
		{"limit", many, manyWant},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Text(tt.items, now)
			if got != tt.want {
				t.Errorf("Text() = %q, want %q", got, tt.want)
			}
			if problems := ste.Check(got); len(problems) > 0 {
				t.Errorf("ste.Check(%q) = %v", got, problems)
			}
			if lines := strings.Count(got, "\n"); lines > MaxItems+1 {
				t.Errorf("Text() has %d lines", lines)
			}
		})
	}
}
