package transcript

import (
	"testing"
	"time"
)

func TestStamp(t *testing.T) {
	eat := time.FixedZone("EAT", 3*60*60)
	now := time.Date(2026, 12, 18, 10, 30, 0, 0, eat)
	tests := []struct {
		name string
		date time.Time
		want string
	}{
		{"today", time.Date(2026, 12, 18, 0, 5, 0, 0, eat), "00:05"},
		{"today in another zone", time.Date(2026, 12, 17, 22, 0, 0, 0, time.UTC), "01:00"},
		{"yesterday", time.Date(2026, 12, 17, 23, 59, 0, 0, eat), "Thu 23:59"},
		{"six days ago", time.Date(2026, 12, 12, 0, 0, 0, 0, eat), "Sat 00:00"},
		{"seven days ago", time.Date(2026, 12, 11, 23, 59, 0, 0, eat), "11 Dec 23:59"},
		{"this year", time.Date(2026, 1, 2, 13, 19, 0, 0, eat), "2 Jan 13:19"},
		{"last year", time.Date(2025, 12, 20, 13, 19, 0, 0, eat), "20 Dec 2025 13:19"},
	}
	for _, tt := range tests {
		if got := stamp(tt.date, now); got != tt.want {
			t.Errorf("%s: stamp = %q, want %q", tt.name, got, tt.want)
		}
	}
}
