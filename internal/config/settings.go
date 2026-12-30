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
	"sync"
	"time"
)

// mu guards the values below, because the desktop app connects a tool and reads the settings at the same time.
var (
	mu sync.Mutex
	// loaded holds the values that LoadSettings put in the environment. Only the other values come from outside.
	loaded = map[string]string{}
	// written is the time of the settings file at the last read.
	written time.Time
)

// FromEnvironment tells if the shell, Docker or a command line set the variable, and not the settings file.
func FromEnvironment(key string) bool {
	mu.Lock()
	defer mu.Unlock()
	return outside(key)
}

func outside(key string) bool {
	value, set := os.LookupEnv(key)
	old, ours := loaded[key]
	return set && !(ours && old == value)
}

// LoadSettings reads the settings file into the environment. A variable that the environment already
// has wins, so a command line or Docker can change one setting. The file may be missing.
func LoadSettings() error {
	return load(func(key string) bool { _, set := os.LookupEnv(key); return set }, false)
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

// RefreshSettings loads the settings again when another program changed the file. A login that runs keeps its values,
// because it writes the file only at the end.
func RefreshSettings() error {
	at, err := settingsTime()
	if err != nil {
		return err
	}
	mu.Lock()
	same := at.Equal(written)
	mu.Unlock()
	if same {
		return nil
	}
	return load(outside, true)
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
	mu.Lock()
	defer mu.Unlock()
	if err := os.Setenv(key, value); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	loaded[key] = value
	return nil
}

// load puts the file in the environment, but not the keys that keep their value. With drop, a key that left the file goes away.
func load(keeps func(string) bool, drop bool) error {
	at, err := settingsTime()
	if err != nil {
		return err
	}
	settings, err := ReadSettings()
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	written = at
	for key := range loaded {
		if _, stays := settings[key]; !drop || stays || outside(key) {
			continue
		}
		if err := os.Unsetenv(key); err != nil {
			return fmt.Errorf("settings: %w", err)
		}
		delete(loaded, key)
	}
	for key, value := range settings {
		if keeps(key) {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("settings: %w", err)
		}
		loaded[key] = value
	}
	return nil
}

// settingsTime gives the zero time when the file is missing.
func settingsTime() (time.Time, error) {
	path, err := SettingsPath()
	if err != nil {
		return time.Time{}, err
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("settings: %w", err)
	}
	return info.ModTime(), nil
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
