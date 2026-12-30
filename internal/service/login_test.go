package service

import (
	"os"
	"path/filepath"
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
