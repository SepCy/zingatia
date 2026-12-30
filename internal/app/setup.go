package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/agent"
	"github.com/sepcy/zingatia/internal/clean"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/connect"
	"github.com/sepcy/zingatia/internal/polls"
)

const agentWait = 30 * time.Second

// The states of a connected tool. Zingatia reads a tool for some minutes before the first items come.
const (
	toolFailed  = "failed"
	toolReading = "reading"
	toolReady   = "ready"
)

// The states of zingd. "elsewhere" is a zingd in Docker or in a terminal, which only the user can start again.
const (
	zingdElsewhere = "elsewhere"
	zingdMissing   = "missing"
	zingdRuns      = "runs"
	zingdStopped   = "stopped"
)

// Background starts zingd and zing watch. It has functions, so a test starts no service.
type Background struct {
	Elsewhere func() bool
	Ready     func(context.Context) error
	Restart   func(context.Context) error
	Running   func(context.Context) (bool, error)
	Start     func(context.Context) error
}

// Setup is what the first-run pages show.
type Setup struct {
	Agents     []SetupAgent     `json:"agents"`
	Background string           `json:"background"`
	First      bool             `json:"first"`
	Groups     []SetupGroup     `json:"groups"`
	Progress   connect.Progress `json:"progress"`
	Tools      []SetupTool      `json:"tools"`
}

type SetupAgent struct {
	Command string `json:"command"`
	ID      string `json:"id"`
	Name    string `json:"name"`
}

type SetupField struct {
	Company  bool   `json:"company"`
	Help     string `json:"help"`
	Key      string `json:"key"`
	Label    string `json:"label"`
	Optional bool   `json:"optional"`
	Secret   bool   `json:"secret"`
}

// A SetupGroup is a project that Zingatia proposes. Nothing is saved before the user accepts it.
type SetupGroup struct {
	Name   string `json:"name"`
	Places []Spot `json:"places"`
}

type SetupTool struct {
	Connected bool         `json:"connected"`
	Fields    []SetupField `json:"fields"`
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	// OneClick is true when a login in the browser is enough.
	OneClick bool     `json:"oneClick"`
	State    string   `json:"state"`
	Steps    []string `json:"steps"`
	Warning  string   `json:"warning"`
	Why      string   `json:"why"`
}

// AddToAgent runs the command that the page showed. The page gives only the name, so it cannot run another command.
func (a *App) AddToAgent(ctx context.Context, id string) (string, error) {
	i := slices.IndexFunc(a.agents(), func(g agent.Agent) bool { return g.Command == id })
	if i < 0 {
		return "", errors.New("Zingatia did not find this agent on this computer.")
	}
	g := a.agents()[i]
	ctx, cancel := context.WithTimeout(ctx, agentWait)
	defer cancel()
	out, err := a.options.Run(ctx, g.Command, append(slices.Clone(g.Add), a.options.Zing, "mcp")...)
	switch {
	case err != nil && strings.Contains(out, "already exists"):
		return fmt.Sprintf("%s already has Zingatia.", g.Name), nil
	case err != nil:
		return "", fmt.Errorf("%s did not add Zingatia. Run the command in a terminal to see why.", g.Name)
	}
	return fmt.Sprintf("%s has Zingatia now.", g.Name), nil
}

func (a *App) Answer(ctx context.Context, text string) error {
	return a.options.Session.Answer(ctx, text)
}

// Connect waits until the tool works, so it can take minutes. It gives a warning, or an empty text.
func (a *App) Connect(ctx context.Context, id string, values map[string]string) (string, error) {
	warning, err := a.options.Session.Connect(ctx, id, values)
	if err != nil {
		return "", err
	}
	if a.background(ctx) == zingdRuns {
		// zingd reads the settings only when it starts.
		if err := a.restart(ctx, a.options.Background.Restart); err != nil {
			return "", fmt.Errorf("The tool works and Zingatia saved it, but zingd did not start again. %w", err)
		}
	}
	return clean.Line(warning), nil
}

func (a *App) OpenPage(ctx context.Context, id string, values map[string]string) error {
	return a.options.Session.OpenPage(ctx, id, values)
}

func (a *App) RunBackground(ctx context.Context) error {
	switch a.background(ctx) {
	case zingdRuns:
		return nil
	case zingdElsewhere:
		return errors.New("zingd already runs in Docker or in a terminal. Start it again there.")
	}
	if err := a.options.Background.Ready(ctx); err != nil {
		return errors.New(clean.Line(err.Error()))
	}
	return a.restart(ctx, a.options.Background.Start)
}

func (a *App) Setup(ctx context.Context) (Setup, error) {
	items, err := a.st.List(ctx)
	if err != nil {
		return Setup{}, err
	}
	c, err := a.st.Choices(ctx)
	if err != nil {
		return Setup{}, err
	}
	s := Setup{Agents: []SetupAgent{}, Background: a.background(ctx), Groups: []SetupGroup{}, Progress: a.options.Session.Progress(), Tools: a.setupTools()}
	s.First = len(items) == 0 && !slices.ContainsFunc(s.Tools, func(t SetupTool) bool { return t.Connected })
	if len(c.Projects) == 0 {
		for _, p := range suggested(c, items) {
			g := SetupGroup{Name: clean.Line(p.Name)}
			for _, place := range p.Places {
				g.Places = append(g.Places, spot(c, place, false))
			}
			s.Groups = append(s.Groups, g)
		}
	}
	for _, g := range a.agents() {
		words := slices.Concat([]string{g.Command}, g.Add, []string{quote(a.options.Zing), "mcp"})
		s.Agents = append(s.Agents, SetupAgent{Command: strings.Join(words, " "), ID: g.Command, Name: g.Name})
	}
	return s, nil
}

func (a *App) StopConnect() {
	a.options.Session.Stop()
}

func (a *App) agents() []agent.Agent {
	return agent.Found(a.options.LookPath)
}

func (a *App) background(ctx context.Context) string {
	b := a.options.Background
	running, err := b.Running(ctx)
	switch {
	case err == nil && running:
		return zingdRuns
	case b.Elsewhere():
		return zingdElsewhere
	case err != nil:
		return zingdMissing
	}
	return zingdStopped
}

// restart remembers the zingd that wrote the old answers, so a tool counts as ready only when the new zingd read it.
func (a *App) restart(ctx context.Context, start func(context.Context) error) error {
	old := map[string]bool{}
	for _, answer := range polls.Answers(a.options.Dir) {
		old[answer.Process] = true
	}
	if err := start(ctx); err != nil {
		return errors.New(clean.Line(err.Error()))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.old = old
	return nil
}

func (a *App) setupTools() []SetupTool {
	a.mu.Lock()
	old := a.old
	a.mu.Unlock()
	answers, sources, tools := polls.Answers(a.options.Dir), a.options.Sources(), []SetupTool{}
	for _, c := range connect.Tools {
		_, public, login := config.Login(c.ID)
		login = login && !c.OwnServer(os.Getenv, public)
		t := SetupTool{
			Connected: slices.Contains(sources, c.ID), Fields: []SetupField{}, ID: c.ID, Name: c.Name, OneClick: login, Steps: c.Steps, Warning: c.Warning, Why: c.Why,
		}
		for _, f := range c.Fields {
			if !f.Quiet && (!f.Rare || os.Getenv(f.Key) != "") {
				t.Fields = append(t.Fields, SetupField{Company: f.Company, Help: f.Help, Key: f.Key, Label: f.Label, Optional: f.Optional, Secret: f.Secret})
			}
		}
		if t.Connected {
			t.State = toolReading
			if answer, ok := answers[c.ID]; ok && !old[answer.Process] && !answer.Waits {
				t.State = toolFailed
				if answer.OK {
					t.State = toolReady
				}
			}
		}
		tools = append(tools, t)
	}
	return tools
}

// quote is for the text that the page shows. A path with a space needs quotes when the user copies the command.
func quote(path string) string {
	if strings.ContainsAny(path, " '\"$&()") {
		return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	}
	return path
}
