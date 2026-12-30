package telegram

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPhoneNumber(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"+4915112345678", "+4915112345678", true},
		{"+49 151 1234-5678", "+4915112345678", true},
		{"015112345678", "015112345678", false},
		{"15112345678", "15112345678", false},
		{"+0123456789", "+0123456789", false},
		{"+49", "+49", false},
	}
	for _, tt := range tests {
		got, ok := phoneNumber(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("phoneNumber(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestDraftSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telegram.session")
	if got := draftSession(path); got != path+".new" {
		t.Errorf("first login writes %s", got)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := draftSession(path); got != path {
		t.Errorf("a login that exists writes %s", got)
	}
}

func TestKeepSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telegram.session")
	draft := draftSession(path)
	if err := os.WriteFile(draft, []byte("key"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := keepSession(draft, path); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("session = %v, %v, want mode 600", info, err)
	}
	if err := keepSession(path, path); err != nil {
		t.Errorf("the same file gives %v", err)
	}
}
