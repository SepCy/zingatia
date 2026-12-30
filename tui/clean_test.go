package tui

import "testing"

func TestText(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"\n\nhello  \n\n\n\nbye\n\n", "hello\n\nbye"},
		{"one\ntwo", "one\ntwo"},
		{"\x1b[2J", "[2J"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := text(tt.in); got != tt.want {
			t.Errorf("text(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
