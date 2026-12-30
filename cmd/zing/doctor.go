package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/agent"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/connect"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/polls"
)

const (
	checkTimeout = time.Minute
	startZingd   = "Run zing service install. In a copy of the repo, run make up."
	// zingd writes status.txt every 10 seconds, but a busy computer can delay it.
	zingdTimeout = 2 * time.Minute
)

type checkup struct {
	live     bool
	out      io.Writer
	problems int
}

func doctor(ctx context.Context, args []string, out io.Writer) error {
	if len(args) != 0 {
		return errors.New("zing doctor does not take an argument. Use zing doctor.")
	}
	c := &checkup{live: terminal(out), out: out}
	path, err := checkSettings()
	c.report("settings", path, err)
	set, err := config.Rules()
	c.report("rules", set.File, err)
	cursors, err := checkDatabase(ctx)
	c.report("database", config.DBPath(), err)
	c.zingd(filepath.Dir(config.DBPath()), time.Now())
	c.sources(ctx, cursors)
	c.agent(exec.LookPath)
	if c.problems > 0 {
		return fmt.Errorf("the number of problems is %d. Correct them, then run zing doctor again.", c.problems)
	}
	return nil
}

func (c *checkup) report(name, good string, err error) {
	if err != nil {
		c.problems++
		c.line("PROBLEM", name, err.Error())
		return
	}
	c.line("OK", name, good)
}

// An error can hold text from a server.
func (c *checkup) line(state, name, text string) {
	fmt.Fprintf(c.out, "%-8s %-9s %s\n", state, name, clean.Line(text))
}

func checkSettings() (string, error) {
	path, err := config.SettingsPath()
	if err != nil {
		return "", err
	}
	// After the error of main, the settings of the file are not in the environment.
	err = config.LoadSettings()
	if errors.Is(err, fs.ErrPermission) {
		return "", fmt.Errorf("zing cannot open the file. Run chmod 600 %s.", path)
	}
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist) && len(config.Sources())+len(config.Unfinished()) > 0:
		path = "zing reads the settings from the environment."
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("the file %s does not exist. Run zing init.", path)
	case err != nil:
		return "", err
	case info.Mode().Perm()&0o077 != 0:
		return "", fmt.Errorf("other users can open the file. Run chmod 600 %s.", path)
	}
	if _, err := config.Agent(); err != nil {
		return "", err
	}
	if _, err := config.Interval(); err != nil {
		return "", fmt.Errorf("%w. Use a time such as 2m.", err)
	}
	if _, err := config.MCPActions(); err != nil {
		return "", err
	}
	if _, err := config.Sharing(); err != nil {
		return "", err
	}
	_, err = config.Breaks()
	return path, err
}

func checkDatabase(ctx context.Context) (map[string]string, error) {
	st, err := store.Open(config.DBPath())
	if err != nil {
		return nil, fmt.Errorf("%w. Make sure that you can write in the folder %s.", err, filepath.Dir(config.DBPath()))
	}
	defer st.Close()
	cursors := map[string]string{}
	for _, src := range config.Sources() {
		if cursors[src.ID()], err = st.Cursor(ctx, src.ID()); err != nil {
			return nil, err
		}
	}
	return cursors, nil
}

// failing.txt is old when zingd does not run, so then only the stopped zingd is a problem.
func (c *checkup) zingd(dir string, now time.Time) {
	info, err := os.Stat(filepath.Join(dir, "status.txt"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		err = errors.New("zingd does not run yet. " + startZingd)
	case err == nil && now.Sub(info.ModTime()) > zingdTimeout:
		err = fmt.Errorf("zingd stopped at %s. %s", info.ModTime().Format("2 Jan 15:04"), startZingd)
	}
	c.report("zingd", "zingd runs.", err)
	if err != nil {
		return
	}
	failing, err := os.ReadFile(filepath.Join(dir, "failing.txt"))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	names := strings.Fields(string(failing))
	answers := polls.Answers(dir)
	broken := slices.DeleteFunc(slices.Clone(names), func(id string) bool { return answers[id].Waits })
	for _, id := range names {
		if !slices.Contains(broken, id) {
			c.waits("last poll", id)
		}
	}
	switch {
	case len(broken) > 0:
		c.report("last poll", "", fmt.Errorf("zingd cannot read %s. If you changed the settings, start zingd again. %s", strings.Join(broken, ", "), startZingd))
	case len(names) == 0:
		c.report("last poll", "zingd got an answer from each source.", nil)
	}
}

// waits is not a problem that the user can correct. A new start of zingd makes more requests, so the text must not ask for it.
func (c *checkup) waits(name, source string) {
	c.line("WARNING", name, connect.ToolName(source)+" asks zing to wait. zingd tries again at the next poll.")
}

func (c *checkup) sources(ctx context.Context, cursors map[string]string) {
	unfinished := config.Unfinished()
	for _, id := range slices.Sorted(maps.Keys(unfinished)) {
		c.report(id, "", unfinished[id])
	}
	sources := config.Sources()
	if len(sources)+len(unfinished) == 0 {
		c.report("sources", "", errors.New("zing has no source. Run zing init."))
	}
	for _, src := range sources {
		if unfinished[src.ID()] == nil {
			c.source(ctx, src, cursors[src.ID()])
		}
	}
}

func (c *checkup) source(ctx context.Context, src adapter.Source, cursor string) {
	err := c.try(ctx, src, cursor)
	if adapter.Waits(err) {
		c.waits(src.ID(), src.ID())
		return
	}
	if err != nil {
		c.report(src.ID(), "", errors.New(connect.Explain(src.ID(), err)))
		return
	}
	if warning := connect.WriteWarning(ctx, src); warning != "" {
		c.line("WARNING", src.ID(), warning)
		return
	}
	c.report(src.ID(), "zing can read it.", nil)
}

// agent reports the program that the c key starts. checkSettings already reports a wrong ZINGATIA_AGENT.
func (c *checkup) agent(lookPath func(string) (string, error)) {
	chosen, err := config.Agent()
	if err != nil {
		return
	}
	if chosen.Command != "" {
		if _, err := lookPath(chosen.Command); err != nil {
			err = fmt.Errorf("zing cannot find the %s command. Install %s or add it to PATH.", chosen.Command, chosen.Name)
			c.report("agent", "", err)
			return
		}
		c.report("agent", "The key c starts "+chosen.Name+".", nil)
		return
	}
	found := agent.Found(lookPath)
	switch len(found) {
	case 0:
		c.report("agent", "zing found no agent. You need one only for the key c.", nil)
	case 1:
		c.report("agent", "The key c starts "+found[0].Name+".", nil)
	default:
		var lines []string
		for _, a := range found {
			lines = append(lines, "ZINGATIA_AGENT="+a.Command)
		}
		c.line("WARNING", "agent", "The key c needs your choice. Put one of these in your settings: "+strings.Join(lines, ", ")+".")
	}
}

// On a terminal, a line with dots shows that the check runs. The result then replaces this line.
func (c *checkup) try(ctx context.Context, src adapter.Source, cursor string) error {
	if !c.live {
		return connect.Try(ctx, src, cursor)
	}
	fmt.Fprintf(c.out, "CHECKING %-9s ", src.ID())
	defer fmt.Fprint(c.out, "\r\x1b[K")
	return showProgress(c.out, func() error { return connect.Try(ctx, src, cursor) })
}
