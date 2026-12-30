// Package shell connects the add-on that tells Zingatia about a commit, a push or a test run.
package shell

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Addon is the add-on for the shell of the user. File is the settings file of the shell. An empty File means that there is no add-on.
type Addon struct {
	File   string
	Script string
}

// Find gives the add-on for the login shell. data is the folder that holds integrations.
func Find(goos, data string) Addon {
	home, err := os.UserHomeDir()
	if err != nil {
		return Addon{}
	}
	name := filepath.Base(os.Getenv("SHELL"))
	var file string
	switch {
	case name == "bash" && goos != "darwin":
		// macOS has bash 3.2, and the add-on needs bash 4.4.
		file = filepath.Join(home, ".bashrc")
	case name == "zsh":
		dir := os.Getenv("ZDOTDIR")
		if dir == "" {
			dir = home
		}
		file = filepath.Join(dir, ".zshrc")
	default:
		return Addon{}
	}
	script, err := filepath.Abs(filepath.Join(data, "integrations", name, "zing."+name))
	if err != nil {
		return Addon{}
	}
	if _, err := os.Stat(script); err != nil {
		return Addon{}
	}
	return Addon{File: file, Script: script}
}

// Install adds one line at the end of the settings file. Every other line stays as it is.
func (a Addon) Install() error {
	text, err := os.ReadFile(a.File)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("shell: %w", err)
	}
	line := a.line()
	if len(text) > 0 && !strings.HasSuffix(string(text), "\n") {
		line = "\n" + line
	}
	f, err := os.OpenFile(a.File, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("shell: %w", err)
	}
	if _, err := f.WriteString(line); err != nil {
		f.Close()
		return fmt.Errorf("shell: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("shell: %w", err)
	}
	return nil
}

// Installed tells if a line of the settings file already names the add-on, also when the user wrote it.
func (a Addon) Installed() bool {
	text, err := os.ReadFile(a.File)
	if err != nil {
		return false
	}
	shell := filepath.Base(filepath.Dir(a.Script))
	name := "integrations/" + shell + "/" + filepath.Base(a.Script)
	for line := range strings.Lines(string(text)) {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && strings.Contains(line, name) {
			return true
		}
	}
	return false
}

// Place gives the settings file as a person writes it, such as ~/.bashrc.
func (a Addon) Place() string {
	home, err := os.UserHomeDir()
	if rest, ok := strings.CutPrefix(a.File, home+string(filepath.Separator)); err == nil && ok {
		return "~/" + rest
	}
	return a.File
}

// The test for the file keeps the shell quiet after the user removes Zingatia.
func (a Addon) line() string {
	path := "'" + strings.ReplaceAll(a.Script, "'", `'\''`) + "'"
	return "if [ -f " + path + " ]; then . " + path + "; fi # Zingatia: a commit, a push or a test run is a break\n"
}
