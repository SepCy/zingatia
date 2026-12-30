package main

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sepcy/zingatia/internal/app"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/share"
)

type mcpFocus struct {
	Stop  bool   `json:"stop,omitempty" jsonschema:"true stops the focus"`
	Until string `json:"until,omitempty" jsonschema:"the end, such as 16:00, or a length, such as 90m or 2h. At most 4 hours from now. Without it, 1 hour"`
}

func addFocusAction(s *mcp.Server, st *store.Store, policy share.Policy) {
	mcp.AddTool(s, &mcp.Tool{
		Annotations: &mcp.ToolAnnotations{},
		Description: "Start a focus, or stop it. In a focus, only urgent items and reminders with an hour give a notification. Use it only when the user asks. Then repeat the answer, because it names the time.",
		Name:        "set_focus",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in mcpFocus) (*mcp.CallToolResult, mcpMessage, error) {
		answer, err := setFocus(ctx, app.NewAgentChoices(st, policy), in)
		if err != nil {
			return nil, mcpMessage{}, cleanError(err)
		}
		return nil, mcpMessage{"Zingatia " + answer}, nil
	})
}

func setFocus(ctx context.Context, agent *app.AgentChoices, in mcpFocus) (string, error) {
	switch {
	case in.Stop && in.Until != "":
		return "", errors.New("Use stop without a time.")
	case in.Stop:
		return agent.StopFocus(ctx)
	default:
		return agent.StartFocus(ctx, in.Until)
	}
}
