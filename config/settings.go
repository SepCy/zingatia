package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// loaded holds the values that LoadSettings put in the environment. Only the other values come from outside.
var loaded = map[string]string{}

// FromEnvironment tells if the shell, Docker or a command line set the variable, and not the settings file.
func FromEnvironment(key string) bool {
	value, set := os.LookupEnv(key)
	old, ours := loaded[key]
	return set && !(ours && old == value)
}

// LoadSettings reads the settings file into the environment. A variable that the environment already
// has wins, so a command line or Docker can change one setting. The file may be missing.
func LoadSettings() error {
	settings, err := ReadSettings()
	if err != nil {
		return err
	}
	for key, value := range settings {
		if _, set := os.LookupEnv(key); !set {
			if err := os.Setenv(key, value); err != nil {
				return fmt.Errorf("settings: %w", err)
			}
			loaded[key] = value
		}
	}
	return nil
}

// ReadSettings gives the settings in the file only, without the environment. The file may be missing.
func ReadSettings() (map[string]string, error) {
	path, text, err := settingsText()
	if err != nil {
		return nil, err
	}
	settings, err := parseSettings(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return settings, nil
}

// SaveSettings writes the changes into the settings file and keeps every other line as it is.
func SaveSettings(changes map[string]string) error {
	path, text, err := settingsText()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	// MkdirAll keeps the mode of a folder that is already there.
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	// The file can be a link, for example to a folder of dotfiles. A rename would replace the link.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	if err := writePrivate(path, editSettings(text, changes)); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	return nil
}

// SettingsPath follows the XDG rules: $XDG_CONFIG_HOME/zingatia/env, or ~/.config/zingatia/env.
func SettingsPath() (string, error) {
	dir, err := xdgDir("XDG_CONFIG_HOME", ".config")
	return filepath.Join(dir, "env"), err
}

// Setenv puts a setting in the environment of this program, as LoadSettings does for the file.
func Setenv(key, value string) error {
	if err := os.Setenv(key, value); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	loaded[key] = value
	return nil
}

func settingsText() (path, text string, err error) {
	path, err = SettingsPath()
	if err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", "", fmt.Errorf("settings: %w", err)
	}
	return path, string(data), nil
}

// The values are plain text. No shell reads them, so $ and ` have no special meaning.
func parseSettings(text string) (map[string]string, error) {
	settings := map[string]string{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			// The line can hold a token, so the error gives only its number.
			return nil, fmt.Errorf("line %d has no =. Write each setting as NAME=value.", i+1)
		}
		settings[strings.TrimSpace(key)] = unquote(strings.TrimSpace(value))
	}
	return settings, nil
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// When a name is there more than once, the last one wins, so each of them gets the new value.
func editSettings(text string, changes map[string]string) string {
	missing := maps.Clone(changes)
	lines := strings.SplitAfter(text, "\n")
	for i, line := range lines {
		key, _, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if value, changed := changes[key]; ok && changed {
			lines[i] = key + "=" + quote(value) + "\n"
			delete(missing, key)
		}
	}
	out := strings.Join(lines, "")
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	for _, key := range slices.Sorted(maps.Keys(missing)) {
		out += key + "=" + quote(missing[key]) + "\n"
	}
	return out
}

// parseSettings removes the outer spaces and one pair of quotes, so a value that has them needs a pair.
func quote(s string) string {
	if unquote(strings.TrimSpace(s)) != s {
		return `"` + s + `"`
	}
	return s
}

// os.CreateTemp gives mode 0600, and the rename keeps it, so no other user can read the tokens at any time.
func writePrivate(path, text string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := tmp.WriteString(text); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func xdgDir(key, fallback string) (string, error) {
	// The XDG rules say to ignore a relative path.
	if dir := os.Getenv(key); filepath.IsAbs(dir) {
		return filepath.Join(dir, "zingatia"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("settings: %w", err)
	}
	return filepath.Join(home, fallback, "zingatia"), nil
}
