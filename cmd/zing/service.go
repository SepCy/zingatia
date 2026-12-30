package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/service"
)

var errServiceUse = errors.New("zing service needs one command. Use install, status or uninstall. Add --yes to skip the question.")

func manageService(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	rest := slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--yes" })
	if len(rest) != 1 {
		return errServiceUse
	}
	m, err := newManager(runtime.GOOS, in, out)
	if err != nil {
		return err
	}
	m.Yes = len(rest) < len(args)
	switch rest[0] {
	case "install":
		if len(config.Sources()) == 0 {
			fmt.Fprintln(out, "zingd has no source yet. Run zing init to add one.")
		}
		return m.Install(ctx)
	case "status":
		return m.Status(ctx)
	case "uninstall":
		return m.Uninstall(ctx)
	}
	return errServiceUse
}

func newManager(goos string, in io.Reader, out io.Writer) (service.Manager, error) {
	program, err := os.Executable()
	if err != nil {
		return service.Manager{}, fmt.Errorf("service: %w", err)
	}
	m := service.Manager{Bin: filepath.Dir(program), Env: folders(), In: in, Out: out}
	if goos == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return service.Manager{}, fmt.Errorf("service: %w", err)
		}
		m.System = service.Launchd{
			Launchctl: service.RunLaunchctl,
			Logs:      filepath.Join(home, "Library", "Logs", "Zingatia"),
			UID:       os.Getuid(),
		}
		m.UnitDir = filepath.Join(home, "Library", "LaunchAgents")
		return m, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return service.Manager{}, fmt.Errorf("service: %w", err)
	}
	m.System = service.Systemd{Systemctl: service.RunSystemctl}
	m.UnitDir = filepath.Join(dir, "systemd", "user")
	return m, nil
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
