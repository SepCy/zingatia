package browser

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
)

// The first program that exists opens the link. wslview opens the Windows browser from WSL.
var openers = map[string][]string{
	"darwin": {"open"},
	"linux":  {"xdg-open", "wslview"},
}

// Open shows the link in the default browser. The browser keeps running after zing stops.
func Open(ctx context.Context, url string) error {
	return open(ctx, url, openers[runtime.GOOS], exec.LookPath, start)
}

// Start runs a program that keeps running after zing stops.
func Start(path string, args ...string) error {
	if err := start(exec.Command(path, args...)); err != nil {
		return fmt.Errorf("zing cannot start %s: %w", path, err)
	}
	return nil
}

func open(ctx context.Context, url string, programs []string, lookPath func(string) (string, error), run func(*exec.Cmd) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, name := range programs {
		path, err := lookPath(name)
		if err != nil {
			continue
		}
		if err := run(exec.Command(path, url)); err != nil {
			return fmt.Errorf("zing cannot start %s: %w. Open this link yourself: %s", name, err, url)
		}
		return nil
	}
	return fmt.Errorf("zing found no program that opens a browser. Open this link yourself: %s", url)
}

// The opener has no terminal: its output would draw over the screen of zing ui.
func start(cmd *exec.Cmd) error {
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
