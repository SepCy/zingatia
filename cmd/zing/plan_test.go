package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	planner "github.com/sepcy/zingatia/internal/plan"
)

func TestPlanForAnAgent(t *testing.T) {
	st, ctx := privateStore(t), context.Background()
	// A meeting can be on each day, so the test also works on Saturday.
	day := planner.Day(time.Now()).AddDate(0, 0, 1)
	task := func(hour int, key, title string) planner.Task {
		return planner.Task{ID: int64(hour), Item: key, Kind: planner.Work, Minutes: 60, Start: day.Add(time.Duration(hour) * time.Hour), Title: title}
	}
	err := st.EditPlan(ctx, func(p *planner.Plan) error {
		p.Tasks = []planner.Task{
			task(8, "", "Write to mira@example.com"), task(9, "telegram:42", "Answer Mira"), task(10, "gitlab:acme/hidden#2", "ZEBRA"),
			task(11, "gitlab:gone#1", "ZEBRA is gone"), task(12, "gitlab:acme/app#1", "Mail ZEBRA@example.com"),
		}
		p.Goals = []planner.Goal{{ID: 1, Name: "Export", Week: (planner.Hours{}).Week(time.Now())}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := run(ctx, []string{"plan"}, &out); err != nil {
		t.Fatal(err)
	}
	checkPrivate(t, "zing plan", out.String())
	for _, want := range []string{strings.ToUpper(day.Format("Monday 2 January")), "08:00 to 09:00  Write to [email]", "09:00 to 10:00  Private message", "11:00 to 12:00  Finished item", "12:00 to 13:00  Mail [email]", "0 of 0 done  Export"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("zing plan has no %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "10:00 to") {
		t.Errorf("zing plan shows a hidden item:\n%s", out.String())
	}
	policy, err := config.Sharing()
	if err != nil {
		t.Fatal(err)
	}
	var got mcpPlan
	session := connectTo(t, st, policy, false)
	callMCP(t, session, "get_plan", map[string]any{}, &got)
	checkPrivate(t, "get_plan", rawMCP(t, session, "get_plan", map[string]any{}))
	var blocks []string
	for _, b := range got.Blocks {
		if b.State == "" {
			blocks = append(blocks, b.Key+" "+b.From+" "+b.Title)
		}
	}
	want := []string{" 08:00 Write to [email]", "telegram:42 09:00 Private message", " 11:00 Finished item", "gitlab:acme/app#1 12:00 Mail [email]"}
	if !slices.Equal(blocks, want) || len(got.Goals) != 1 || got.Goals[0].Title != "Export" {
		t.Errorf("get_plan = %q, want %q, goals %+v", blocks, want, got.Goals)
	}
	if err := run(ctx, []string{"plan", "now"}, &out); err == nil {
		t.Error("zing plan now gives no error")
	}
}

func TestPlanWithSuggestions(t *testing.T) {
	st, ctx := privateStore(t), context.Background()
	if err := st.Upsert(ctx, []core.Item{{Container: "acme/app", Key: "sentry:1", Kind: core.KindError, Priority: core.Urgent, Source: "sentry", Title: "Timeout", Updated: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := printPlan(ctx, st, nil, &out); err != nil || !strings.Contains(out.String(), "Suggested, urgent") {
		t.Errorf("zing plan = %q, %v", out.String(), err)
	}
	checkPrivate(t, "zing plan", out.String())
}
