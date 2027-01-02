package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/sepcy/zingatia/internal/browser"
	"github.com/sepcy/zingatia/internal/service"
	"github.com/sepcy/zingatia/internal/update"
)

// The functions are fields so that a test starts no program and needs no network.
type installer struct {
	// app gives the command that opens the desktop app, or nothing when it is not on this computer.
	app     func() []string
	in      io.Reader
	install func(ctx context.Context, version string) error
	newest  func(ctx context.Context) (string, error)
	out     io.Writer
	// place gives an error when the install script did not put zing here.
	place   func() error
	restart func(ctx context.Context) error
	start   func(path string, args ...string) error
	version string
}

func newInstaller(in io.Reader, out io.Writer) (installer, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return installer{}, err
	}
	zing, err := os.Executable()
	if err != nil {
		return installer{}, err
	}
	releases := update.New()
	return installer{
		app:     func() []string { return appCommand(runtime.GOOS, home, desktopApp()) },
		in:      in,
		install: releases.Install,
		newest: func(ctx context.Context) (string, error) {
			return releases.Newest(ctx, runtime.GOOS+"_"+runtime.GOARCH)
		},
		out:   out,
		place: func() error { return update.CheckPlace(zing, home) },
		restart: func(ctx context.Context) error {
			return restartService(ctx, filepath.Join(home, ".local", "bin", "zing"))
		},
		start:   browser.Start,
		version: version,
	}, nil
}

func openApp(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	yes := slices.Equal(args, []string{"--yes"})
	if len(args) > 0 && !yes {
		return errors.New("zing app takes only --yes, which skips the question.")
	}
	i, err := newInstaller(in, out)
	if err != nil {
		return err
	}
	return i.openApp(ctx, yes)
}

func updateZing(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	yes := slices.Equal(args, []string{"--yes"})
	if len(args) > 0 && !yes {
		return errors.New("zing update takes only --yes, which skips the question.")
	}
	i, err := newInstaller(in, out)
	if err != nil {
		return err
	}
	return i.update(ctx, yes)
}

// openApp installs the version of zing, because an older or newer app can read the data in a different way.
func (i installer) openApp(ctx context.Context, yes bool) error {
	if command := i.app(); command != nil {
		return i.start(command[0], command[1:]...)
	}
	if err := i.check(); err != nil {
		return err
	}
	if !yes {
		ok, err := service.Confirm(i.in, i.out, "The desktop app is not on this computer. Download and install it?")
		if err != nil || !ok {
			return err
		}
	}
	fmt.Fprintf(i.out, "Downloading Zingatia %s. This can take some minutes.\n", i.version)
	if err := i.install(ctx, i.version); err != nil {
		return err
	}
	command := i.app()
	if command == nil {
		return fmt.Errorf("Zingatia %s has no desktop app for this computer.", i.version)
	}
	fmt.Fprintln(i.out, "zing installed the desktop app. zing app opens it.")
	return i.start(command[0], command[1:]...)
}

func (i installer) update(ctx context.Context, yes bool) error {
	if err := i.check(); err != nil {
		return err
	}
	newest, err := i.newest(ctx)
	if err != nil {
		return err
	}
	if !update.Newer(newest, i.version) {
		fmt.Fprintf(i.out, "You have Zingatia %s. There is no newer version.\n", i.version)
		return nil
	}
	if !yes {
		ok, err := service.Confirm(i.in, i.out, fmt.Sprintf("Update Zingatia from %s to %s?", i.version, newest))
		if err != nil || !ok {
			return err
		}
	}
	fmt.Fprintf(i.out, "Downloading Zingatia %s. This can take some minutes.\n", newest)
	if err := i.install(ctx, newest); err != nil {
		return err
	}
	if err := i.restart(ctx); err != nil {
		return fmt.Errorf("zing installed Zingatia %s, but the background programs did not start again: %w. Run zing service install.", newest, err)
	}
	fmt.Fprintf(i.out, "zing installed Zingatia %s. Your settings and your items stay.\n", newest)
	if i.app() != nil {
		fmt.Fprintln(i.out, "If the desktop app is open, quit it and start it again.")
	}
	return nil
}

func (i installer) check() error {
	if !update.IsRelease(i.version) {
		return errors.New("this zing is a build from source. Build it again to update it.")
	}
	return i.place()
}

// appCommand looks for the app in the folders of macOS. On Linux, beside is the path of zing-app.
func appCommand(goos, home, beside string) []string {
	if goos == "darwin" {
		for _, dir := range []string{filepath.Join(home, "Applications"), "/Applications"} {
			path := filepath.Join(dir, "Zingatia.app")
			if info, err := os.Stat(path); err == nil && info.IsDir() {
				return []string{"/usr/bin/open", path}
			}
		}
		return nil
	}
	if beside == "" {
		return nil
	}
	return []string{beside}
}

// restartService uses the new program, because its files for the service can differ. It starts nothing that the user stopped.
func restartService(ctx context.Context, zing string) error {
	m, err := service.New(runtime.GOOS, nil, io.Discard)
	if err != nil {
		return err
	}
	running, err := m.Running(ctx)
	if err != nil || !running {
		return err
	}
	if exec.CommandContext(ctx, zing, "service", "install", "--yes").Run() == nil {
		return nil
	}
	// The user wrote the files of the service, so zing only restarts the programs.
	return m.Restart(ctx)
}
