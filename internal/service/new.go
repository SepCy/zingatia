package service

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/sepcy/zingatia/internal/filelock"
)

// New makes the manager for this computer.
func New(goos string, in io.Reader, out io.Writer) (Manager, error) {
	program, err := os.Executable()
	if err != nil {
		return Manager{}, fmt.Errorf("service: %w", err)
	}
	m := Manager{Bin: programs(filepath.Dir(program), exec.LookPath), Env: folders(), In: in, Out: out}
	if goos == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Manager{}, fmt.Errorf("service: %w", err)
		}
		m.System = Launchd{
			Launchctl: RunLaunchctl,
			Logs:      filepath.Join(home, "Library", "Logs", "Zingatia"),
			UID:       os.Getuid(),
		}
		m.UnitDir = filepath.Join(home, "Library", "LaunchAgents")
		return m, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return Manager{}, fmt.Errorf("service: %w", err)
	}
	m.System = Systemd{Systemctl: RunSystemctl}
	m.UnitDir = filepath.Join(dir, "systemd", "user")
	return m, nil
}

// programs gives the folder of zing and zingd. The desktop app can be in a different folder than these two.
func programs(dir string, lookPath func(string) (string, error)) string {
	if info, err := os.Stat(filepath.Join(dir, "zing")); err == nil && info.Mode().IsRegular() {
		return dir
	}
	if path, err := lookPath("zing"); err == nil {
		return filepath.Dir(path)
	}
	return dir
}

// systemd and launchd do not read ~/.bashrc. Without these, zingd can use a different data folder than zing.
func folders() []string {
	var env []string
	for _, key := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		if dir := os.Getenv(key); filepath.IsAbs(dir) {
			env = append(env, key+"="+dir)
		}
	}
	return env
}

// Elsewhere finds a zingd outside the service manager: one with the lock of this data, or one in Docker or in a terminal.
func Elsewhere(dir string) bool {
	release, ok, err := filelock.TryLock(filepath.Join(dir, "zingd.lock"))
	if err == nil && !ok {
		return true
	}
	if err == nil {
		release()
	}
	return exec.Command("pgrep", "-x", "zingd").Run() == nil
}
