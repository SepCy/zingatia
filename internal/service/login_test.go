package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogin(t *testing.T) {
	l := Login{File: filepath.Join(t.TempDir(), "autostart", "org.example.app.desktop"), Program: "/home/ana/my tools/zing-app"}
	want := func(want bool) {
		t.Helper()
		if on, err := l.On(); err != nil || on != want {
			t.Errorf("On = %v, %v, want %v", on, err, want)
		}
	}
	set := func(on bool) {
		t.Helper()
		if err := l.Set(on); err != nil {
			t.Fatal(err)
		}
	}
	want(false)
	set(false)
	set(true)
	want(true)
	text, err := os.ReadFile(l.File)
	if err != nil || string(text) != "[Desktop Entry]\nExec=\"/home/ana/my tools/zing-app\" --tray\nIcon=org.example.app\nName=Zingatia\nType=Application\n" {
		t.Errorf("file = %q, %v", text, err)
	}
	if err := os.WriteFile(l.File, append(text, "Hidden=true\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	want(false)
	set(true)
	want(true)
	set(false)
	want(false)
}

func TestLoginMac(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	l, err := NewLogin("darwin", "org.example.app")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", "org.example.app.plist"); l.File != want {
		t.Errorf("file = %s, want %s", l.File, want)
	}
	l.Program = "/Applications/My & Apps/zing-app"
	if err := l.Set(true); err != nil {
		t.Fatal(err)
	}
	if on, err := l.On(); err != nil || !on {
		t.Errorf("On = %v, %v, want true", on, err)
	}
	text, err := os.ReadFile(l.File)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<string>org.example.app</string>", "<string>/Applications/My &amp; Apps/zing-app</string>\n\t\t<string>--tray</string>"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("the file has no %s:\n%s", want, text)
		}
	}
	if err := l.Set(false); err != nil {
		t.Fatal(err)
	}
	if on, err := l.On(); err != nil || on {
		t.Errorf("On = %v, %v, want false", on, err)
	}
}

func TestQuoteExec(t *testing.T) {
	for path, want := range map[string]string{
		"/opt/zing-app":  `"/opt/zing-app"`,
		"/opt/100%/$a/b": `"/opt/100%%/\\$a/b"`,
		`/opt/a"b\c`:     `"/opt/a\\"b\\\\c"`,
	} {
		if got := quoteExec(path); got != want {
			t.Errorf("quoteExec(%s) = %s, want %s", path, got, want)
		}
	}
}
