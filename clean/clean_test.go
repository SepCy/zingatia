package clean

import "testing"

func TestText(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "Fix the login", "Fix the login"},
		{"escape code", "a\x1b[2Jb", "a[2Jb"},
		{"title change", "\x1b]0;pwned\x07ok", "]0;pwnedok"},
		{"C1 control", "a\u009bb", "ab"},
		{"bidi override", "abc\u202edef\u2066", "abcdef"},
		{"tab", "a\tb", "a b"},
		{"line break stays", "a\r\nb", "a\nb"},
	}
	for _, tt := range tests {
		if got := Text(tt.in); got != tt.want {
			t.Errorf("%s: Text(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestLine(t *testing.T) {
	if got := Line("  a\n\x1b[1mb \r\n c "); got != "a [1mb c" {
		t.Errorf("Line = %q", got)
	}
}
