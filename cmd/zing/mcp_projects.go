package main

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sepcy/zingatia/internal/app"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/share"
)

type mcpAddProject struct {
	Name string `json:"name" jsonschema:"the name that the user gives, at most 60 characters"`
}

type mcpProject struct {
	Name   string `json:"name"`
	Number int64  `json:"number"`
}

type mcpProjectAdded struct {
	Message string `json:"message"`
	mcpProject
}

type mcpProjects struct {
	Projects []mcpProject `json:"projects"`
}

type mcpSetProject struct {
	Key         string `json:"key,omitempty" jsonschema:"the full key of an item, from list_items or get_plan"`
	Number      int64  `json:"number,omitempty" jsonschema:"for a task that is not an item: its number from get_plan"`
	Project     int64  `json:"project" jsonschema:"the number of the project from list_projects, or 0 for no project"`
	ProjectName string `json:"project_name,omitempty" jsonschema:"the name of the project from list_projects, without a change"`
	Title       string `json:"title,omitempty" jsonschema:"for a task: its title from get_plan, without a change"`
	Whole       bool   `json:"whole,omitempty" jsonschema:"true moves all items of the same repository, chat or sender. Use it only when the user asks for all of them"`
}

func addProjectActions(s *mcp.Server, st *store.Store, policy share.Policy) {
	mcp.AddTool(s, &mcp.Tool{
		Annotations: &mcp.ToolAnnotations{},
		Description: "Add a project. Use it only when the user asks. Use list_projects first, because the project can be there. Then repeat the answer to the user.",
		Name:        "add_project",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpAddProject) (*mcp.CallToolResult, mcpProjectAdded, error) {
		p, err := app.NewAgentChoices(st, policy).AddProject(ctx, in.Name)
		if err != nil {
			return nil, mcpProjectAdded{}, cleanError(err)
		}
		return nil, mcpProjectAdded{Message: "Zingatia added the project “" + p.Name + "”.", mcpProject: mcpProject{Name: p.Name, Number: p.ID}}, nil
	})
	mcp.AddTool(s, &mcp.Tool{
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "List the projects of the user, with the number and the name of each.",
		Name:        "list_projects",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, mcpProjects, error) {
		out := mcpProjects{Projects: []mcpProject{}}
		projects, err := app.NewAgentChoices(st, policy).Projects(ctx)
		for _, p := range projects {
			out.Projects = append(out.Projects, mcpProject{Name: p.Name, Number: p.ID})
		}
		return nil, out, cleanError(err)
	})
	mcp.AddTool(s, &mcp.Tool{
		Annotations: &mcp.ToolAnnotations{},
		Description: "Put an item or a task in a project. Give the key of an item, or the number and the title of a task. Use it only when the user asks. Then repeat the answer, because it tells what moved and the old project.",
		Name:        "set_project",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in mcpSetProject) (*mcp.CallToolResult, mcpMessage, error) {
		answer, err := setProject(ctx, st, policy, req.Session, in)
		return nil, mcpMessage{answer}, cleanError(err)
	})
}

func setProject(ctx context.Context, st *store.Store, policy share.Policy, session *mcp.ServerSession, in mcpSetProject) (string, error) {
	agent, project := app.NewAgentChoices(st, policy), app.TaskRef{ID: in.Project, Title: in.ProjectName}
	switch {
	case (in.Key == "") == (in.Number == 0):
		return "", errors.New("Give the key of an item, or the number and the title of a task.")
	case in.Key == "" && in.Whole:
		return "", errors.New("Use whole only with the key of an item.")
	case in.Key != "":
		key, err := fullKey(ctx, st, policy, in.Key)
		if err != nil {
			return "", err
		}
		answer, err := agent.MoveItem(ctx, key, project, in.Whole)
		if err != nil {
			return "", err
		}
		return "Zingatia " + answer, nil
	}
	found, err := agent.FindProject(ctx, project)
	if err != nil {
		return "", err
	}
	_, planned, err := changePlan(ctx, st, policy, session, func(p *app.AgentPlan) (app.PlanChange, error) {
		return p.SetProject(ctx, app.TaskRef{ID: in.Number, Title: in.Title}, found.ID)
	})
	return planned.Message, err
}
