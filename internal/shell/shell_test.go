package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// newHome gives the test its own home folder with both add-ons in a folder with a difficult name.
func newHome(t *testing.T) (home, data string) {
	t.Helper()
	home = t.TempDir()
	data = filepath.Join(home, "my mother's data")
	t.Setenv("HOME", home)
	t.Setenv("ZDOTDIR", "")
	for _, name := range []string{"bash", "zsh"} {
		dir := filepath.Join(data, "integrations", name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "zing."+name), []byte("echo ready\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home, data
}

func TestFind(t *testing.T) {
	home, data := newHome(t)
	tests := []struct {
		name    string
		data    string
		goos    string
		shell   string
		zdotdir string
		want    string
	}{
		{"bash", data, "linux", "/bin/bash", "", filepath.Join(home, ".bashrc")},
		{"bash of macOS", data, "darwin", "/bin/bash", "", ""},
		{"zsh", data, "darwin", "/bin/zsh", "", filepath.Join(home, ".zshrc")},
		{"zsh with its own folder", data, "linux", "/usr/bin/zsh", "/dots", "/dots/.zshrc"},
		{"another shell", data, "linux", "/usr/bin/fish", "", ""},
		{"no shell", data, "linux", "", "", ""},
		{"no add-ons on this computer", t.TempDir(), "linux", "/bin/bash", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SHELL", tt.shell)
			t.Setenv("ZDOTDIR", tt.zdotdir)
			if got := Find(tt.goos, tt.data); got.File != tt.want {
				t.Errorf("Find gave %q, want %q", got.File, tt.want)
			}
		})
	}
}

func TestInstall(t *testing.T) {
	tests := []struct {
		name string
		old  string
	}{
		{"no file", ""},
		{"a file", "alias a=b\n"},
		{"no new line at the end", "alias a=b"},
		{"a comment about the add-on", "# . ~/x/integrations/bash/zing.bash\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, data := newHome(t)
			t.Setenv("SHELL", "/bin/bash")
			a := Find("linux", data)
			if a.Place() != "~/.bashrc" {
				t.Errorf("Place = %q", a.Place())
			}
			if tt.old != "" {
				if err := os.WriteFile(a.File, []byte(tt.old), 0o640); err != nil {
					t.Fatal(err)
				}
			}
			if a.Installed() {
				t.Fatal("Installed is true before Install")
			}
			if err := a.Install(); err != nil {
				t.Fatal(err)
			}
			text, err := os.ReadFile(a.File)
			if err != nil {
				t.Fatal(err)
			}
			rest, ok := strings.CutPrefix(string(text), tt.old)
			if !ok || strings.Count(strings.TrimSpace(rest), "\n") != 0 || !a.Installed() {
				t.Errorf("the file is %q, Installed is %v", text, a.Installed())
			}
			out, err := exec.Command("sh", "-c", `. "$1"`, "sh", a.File).CombinedOutput()
			if err != nil || string(out) != "ready\n" {
				t.Errorf("the shell gave %q, %v", out, err)
			}
			if err := os.Remove(a.Script); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command("sh", "-c", `. "$1"`, "sh", a.File).CombinedOutput(); err != nil || len(out) > 0 {
				t.Errorf("without the add-on, the shell gave %q, %v", out, err)
			}
		})
	}
}

func TestInstalledByHand(t *testing.T) {
	_, data := newHome(t)
	t.Setenv("SHELL", "/bin/zsh")
	a := Find("linux", data)
	if err := os.WriteFile(a.File, []byte(". ~/.local/share/zingatia/integrations/zsh/zing.zsh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !a.Installed() {
		t.Error("Installed is false for the line that the user wrote")
	}
}
