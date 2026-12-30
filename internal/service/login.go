package service

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var hiddenEntry = regexp.MustCompile(`(?m)^Hidden\s*=\s*true\s*$`)

// Login starts the desktop app when the user logs in. The desktops of Linux read one file for each app in the folder autostart.
type Login struct {
	File    string
	Program string
}

// NewLogin is for the program that runs. id is the id of the app in cmd/zing-app.
func NewLogin(id string) (Login, error) {
	program, err := os.Executable()
	if err != nil {
		return Login{}, fmt.Errorf("start at login: %w", err)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return Login{}, fmt.Errorf("start at login: %w", err)
	}
	return Login{File: filepath.Join(dir, "autostart", id+".desktop"), Program: program}, nil
}

// On is also true for a file that the user wrote. The settings of some desktops write Hidden=true to turn an app off.
func (l Login) On() (bool, error) {
	text, err := os.ReadFile(l.File)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("start at login: %w", err)
	}
	return !hiddenEntry.Match(text), nil
}

func (l Login) Set(on bool) error {
	if !on {
		if err := os.Remove(l.File); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("start at login: %w", err)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(l.File), 0o700); err != nil {
		return fmt.Errorf("start at login: %w", err)
	}
	text := "[Desktop Entry]\nExec=" + quoteExec(l.Program) + " --tray\nIcon=" + strings.TrimSuffix(filepath.Base(l.File), ".desktop") + "\nName=Zingatia\nType=Application\n"
	if err := os.WriteFile(l.File, []byte(text), 0o600); err != nil {
		return fmt.Errorf("start at login: %w", err)
	}
	return nil
}

// quoteExec follows the rules for Exec: the quotes need one backslash, the file format needs a second one, and % starts a code.
func quoteExec(path string) string {
	return `"` + strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(path) + `"`
}
