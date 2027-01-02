// Package service keeps zingd and zing watch running in the background with systemd
// user units on Linux and launchd agents on macOS.
package service

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
)

const (
	foreign owner = "not from zing"
	missing owner = "not installed"
	ours    owner = "from zing"
)

// This text at the start of each file tells Install and Uninstall that they can change the file.
const mark = "# zing service install wrote this file. To remove it, run zing service uninstall.\n"

type Manager struct {
	// Bin is the folder that holds zing and zingd.
	Bin string
	// Env holds NAME=value pairs that both programs need.
	Env     []string
	In      io.Reader
	Out     io.Writer
	System  System
	UnitDir string
	Yes     bool
}

// System starts and stops the programs: Systemd on Linux, Launchd on macOS.
type System interface {
	check(ctx context.Context) error
	logHelp() string
	reload(ctx context.Context) error
	restart(ctx context.Context, units []unit) error
	start(ctx context.Context, dir string, units []unit) error
	state(ctx context.Context, name string) (string, error)
	stop(ctx context.Context, units []unit) error
	units(bin string, env []string) []unit
}

type owner string

// A unit is a file that tells the system how to run one program. A file from zing starts with head.
type unit struct {
	head string
	name string
	text string
}

// Install also restarts the programs, so after an update the same command starts the new version.
func (m Manager) Install(ctx context.Context) error {
	units, err := m.prepare(ctx)
	if err != nil {
		return err
	}
	for _, u := range units {
		fmt.Fprintf(m.Out, "%s:\n\n%s\n", m.path(u), u.text)
	}
	ok, err := m.confirm("Write these two files and start the programs?")
	if err != nil || !ok {
		return err
	}
	if err := m.launch(ctx, units); err != nil {
		return err
	}
	fmt.Fprintln(m.Out, "zingd and zing watch run now. They start again when you log in.")
	fmt.Fprintln(m.Out, m.System.logHelp())
	return nil
}

// Ready gives an error when this computer cannot run the service.
func (m Manager) Ready(ctx context.Context) error {
	if err := m.checkPrograms(); err != nil {
		return err
	}
	return m.System.check(ctx)
}

// Restart makes the programs that run read their settings again. It changes no file, so it also works for the units of the user.
func (m Manager) Restart(ctx context.Context) error {
	units, err := m.live(ctx)
	if err != nil || len(units) == 0 {
		return err
	}
	return m.System.restart(ctx, units)
}

// Running tells whether the service runs zingd.
func (m Manager) Running(ctx context.Context) (bool, error) {
	units, err := m.live(ctx)
	return slices.ContainsFunc(units, func(u unit) bool { return strings.Contains(u.name, "zingd") }), err
}

// Start does the same as Install, but it shows no file and asks no question. The caller asked the user.
func (m Manager) Start(ctx context.Context) error {
	units, err := m.prepare(ctx)
	if err != nil {
		return err
	}
	return m.launch(ctx, units)
}

func (m Manager) Status(ctx context.Context) error {
	w := tabwriter.NewWriter(m.Out, 0, 0, 2, ' ', 0)
	for _, u := range m.units() {
		found, err := m.find(u)
		if err != nil {
			return err
		}
		state := "-"
		if found != missing {
			state, err = m.System.state(ctx, u.name)
			if err != nil {
				return err
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%s\n", u.name, state, found)
	}
	return w.Flush()
}

func (m Manager) Uninstall(ctx context.Context) error {
	var units []unit
	for _, u := range m.units() {
		found, err := m.find(u)
		if err != nil {
			return err
		}
		switch found {
		case foreign:
			fmt.Fprintf(m.Out, "zing did not write %s, so it stays.\n", m.path(u))
		case ours:
			units = append(units, u)
			fmt.Fprintf(m.Out, "zing will remove %s.\n", m.path(u))
		}
	}
	if len(units) == 0 {
		fmt.Fprintln(m.Out, "zing has no service to remove.")
		return nil
	}
	ok, err := m.confirm("Stop the programs and remove the files?")
	if err != nil || !ok {
		return err
	}
	if err := m.System.stop(ctx, units); err != nil {
		return err
	}
	for _, u := range units {
		if err := os.Remove(m.path(u)); err != nil {
			return fmt.Errorf("service: %w", err)
		}
	}
	if err := m.System.reload(ctx); err != nil {
		return err
	}
	fmt.Fprintln(m.Out, "zing removed the service. Your settings and your data stay.")
	return nil
}

func (m Manager) prepare(ctx context.Context) ([]unit, error) {
	if err := m.Ready(ctx); err != nil {
		return nil, err
	}
	units := m.units()
	return units, m.checkUnits(units)
}

func (m Manager) checkPrograms() error {
	for _, name := range []string{"zing", "zingd"} {
		path := filepath.Join(m.Bin, name)
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
			return fmt.Errorf("zing found no program at %s. Put zing and zingd in the same folder.", path)
		}
	}
	return nil
}

func (m Manager) units() []unit {
	return m.System.units(m.Bin, m.Env)
}

func (m Manager) checkUnits(units []unit) error {
	for _, u := range units {
		found, err := m.find(u)
		if err != nil {
			return err
		}
		if found == foreign {
			return fmt.Errorf("zing did not write %s, so it changed nothing. Remove that file, then try again.", m.path(u))
		}
	}
	return nil
}

// Lstat does not follow a link: a link to a unit in a repo is the work of a person.
func (m Manager) find(u unit) (owner, error) {
	info, err := os.Lstat(m.path(u))
	if errors.Is(err, fs.ErrNotExist) {
		return missing, nil
	}
	if err != nil {
		return "", fmt.Errorf("service: %w", err)
	}
	if !info.Mode().IsRegular() {
		return foreign, nil
	}
	data, err := os.ReadFile(m.path(u))
	if err != nil {
		return "", fmt.Errorf("service: %w", err)
	}
	if !strings.HasPrefix(string(data), u.head) {
		return foreign, nil
	}
	return ours, nil
}

func (m Manager) path(u unit) string {
	return filepath.Join(m.UnitDir, u.name)
}

func (m Manager) confirm(question string) (bool, error) {
	if m.Yes {
		return true, nil
	}
	return Confirm(m.In, m.Out, question)
}

// Confirm asks a question, and only y or yes is a yes.
func Confirm(in io.Reader, out io.Writer, question string) (bool, error) {
	fmt.Fprintf(out, "%s [y/N] ", question)
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && answer == "" {
		return false, errors.New("zing got no answer, so it changed nothing. In a script, use --yes.")
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true, nil
	}
	fmt.Fprintln(out, "zing changed nothing.")
	return false, nil
}

func (m Manager) launch(ctx context.Context, units []unit) error {
	if err := m.write(units); err != nil {
		return err
	}
	return m.System.start(ctx, m.UnitDir, units)
}

func (m Manager) write(units []unit) error {
	if err := os.MkdirAll(m.UnitDir, 0o755); err != nil {
		return fmt.Errorf("service: %w", err)
	}
	for _, u := range units {
		if err := os.WriteFile(m.path(u), []byte(u.text), 0o644); err != nil {
			return fmt.Errorf("service: %w", err)
		}
	}
	return nil
}

// live gives the units that run, and the ones that the system starts again after an error.
func (m Manager) live(ctx context.Context) ([]unit, error) {
	var units []unit
	for _, u := range m.units() {
		found, err := m.find(u)
		if err != nil {
			return nil, err
		}
		if found == missing {
			continue
		}
		state, err := m.System.state(ctx, u.name)
		if err != nil {
			return nil, err
		}
		switch state {
		case "", "deactivating", "failed", "inactive", notLoaded:
		default:
			units = append(units, u)
		}
	}
	return units, nil
}
