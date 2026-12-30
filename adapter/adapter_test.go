package adapter

import (
	"errors"
	"fmt"
	"testing"
)

func TestWaits(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"a wait", fmt.Errorf("slack: %w. The next try is in 3s.", ErrWait), true},
		{"a wrong token", &StatusError{Code: 401, Source: "gitlab"}, false},
		{"no error", nil, false},
		{"other error", errors.New("timeout"), false},
		{"too many requests", fmt.Errorf("sentry: %w", &StatusError{Code: 429, Source: "sentry"}), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Waits(tt.err); got != tt.want {
				t.Errorf("Waits(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
