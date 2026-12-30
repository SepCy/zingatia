package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestFocusTool(t *testing.T) {
	session, st := connectMCP(t, true)
	ctx := context.Background()
	focus := func() time.Duration {
		t.Helper()
		until, err := st.Focus(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return time.Until(until).Round(time.Minute)
	}
	if text := mcpError(t, session, "set_focus", map[string]any{"until": "5h"}); !strings.Contains(text, "4 hours") || focus() > 0 {
		t.Errorf("a focus of 5 hours = %q, %s", text, focus())
	}
	var got mcpMessage
	callMCP(t, session, "set_focus", map[string]any{}, &got)
	if !strings.HasPrefix(got.Message, "Zingatia started a focus until ") || focus() != time.Hour {
		t.Errorf("set_focus = %q, %s", got.Message, focus())
	}
	callMCP(t, session, "set_focus", map[string]any{"until": "2h"}, &got)
	if focus() != 2*time.Hour {
		t.Errorf("set_focus = %q, %s", got.Message, focus())
	}
	if text := mcpError(t, session, "set_focus", map[string]any{"stop": true, "until": "1h"}); !strings.Contains(text, "stop") || focus() != 2*time.Hour {
		t.Errorf("stop with a time = %q, %s", text, focus())
	}
	callMCP(t, session, "set_focus", map[string]any{"stop": true}, &got)
	if !strings.HasPrefix(got.Message, "Zingatia stopped the focus") || focus() > 0 {
		t.Errorf("stop = %q, %s", got.Message, focus())
	}
}
