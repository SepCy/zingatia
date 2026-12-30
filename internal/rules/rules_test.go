package rules

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
)

func TestDefaults(t *testing.T) {
	tests := []struct {
		name    string
		signals core.Signals
		want    core.Priority
	}{
		{"assigned to me", core.Signals{AssignedToMe: true}, core.ForYou},
		{"bulk email to me", core.Signals{Bulk: true, ToMe: true}, core.FYI},
		{"email not to me", core.Signals{}, core.FYI},
		{"email to me", core.Signals{ToMe: true}, core.ForYou},
		{"mentions me", core.Signals{MentionsMe: true}, core.ForYou},
		{"new on production", core.Signals{Env: "production", FirstSeen: true}, core.ForYou},
		{"nothing special", core.Signals{Env: "production"}, core.FYI},
		{"regressed on production", core.Signals{Env: "production", Regressed: true}, core.Urgent},
		{"regressed on staging", core.Signals{Env: "staging", Regressed: true}, core.FYI},
		{"review requested", core.Signals{ReviewRequested: true}, core.ForYou},
	}
	set := Default()
	old := time.Now().Add(-4 * 24 * time.Hour)
	for _, signals := range []core.Signals{
		{AssignedToMe: true},
		{Env: "production", Regressed: true},
		{MentionsMe: true},
		{ToMe: true},
	} {
		if got := set.Prioritize(core.Item{Signals: signals, Updated: old}); got != core.FYI {
			t.Errorf("%+v, 4 days old: got %q, want fyi", signals, got)
		}
	}
	receipt := core.Item{Author: "Shop <no-reply@shop.example>", Kind: core.KindMessage, Signals: core.Signals{ToMe: true}, Updated: time.Now()}
	if got := set.Prioritize(receipt); got != core.FYI {
		t.Errorf("automatic mail: got %q, want fyi", got)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := set.Prioritize(core.Item{Signals: tt.signals, Updated: time.Now()}); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMatch(t *testing.T) {
	set, err := Parse("rules.yaml", []byte(`
- name: ci bot
  when: {author: ci-bot, source: gitlab}
  priority: fyi
- name: payments errors
  when: {container: payments, kind: error}
  priority: urgent
- name: not bulk
  when: {bulk: False, to_me: true}
  priority: for_you
- name: fresh
  when: {source: telegram, updated_within: 12h}
  priority: for_you
`))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		item core.Item
		want string
	}{
		{"all fields of the first rule", core.Item{Author: "ci-bot", Container: "payments", Kind: core.KindError, Source: "gitlab"}, "ci bot"},
		{"bulk mail", core.Item{Signals: core.Signals{Bulk: true, ToMe: true}}, ""},
		{"false flag", core.Item{Signals: core.Signals{ToMe: true}}, "not bulk"},
		{"no rule", core.Item{Source: "sentry"}, ""},
		{"one field differs", core.Item{Container: "payments", Kind: core.KindIssue}, ""},
		{"second rule", core.Item{Author: "ana", Container: "payments", Kind: core.KindError, Source: "sentry"}, "payments errors"},
		{"fresh", core.Item{Source: "telegram", Updated: time.Now().Add(-time.Hour)}, "fresh"},
		{"too old", core.Item{Source: "telegram", Updated: time.Now().Add(-13 * time.Hour)}, ""},
		{"title does not count", core.Item{Container: "payments", Kind: core.KindError, Title: "ci-bot"}, "payments errors"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, ok := set.Match(tt.item)
			if r.Name != tt.want || ok != (tt.want != "") {
				t.Errorf("got %q (%v), want %q", r.Name, ok, tt.want)
			}
		})
	}
	if got := set.Prioritize(core.Item{}); got != core.FYI {
		t.Errorf("no match gives %q, want %q", got, core.FYI)
	}
}

// No rule can hide what the user asked for, also not a rule that matches all items.
func TestAReminderIsAlwaysForTheUser(t *testing.T) {
	it := core.Item{Kind: core.KindReminder, Source: core.SourceReminder}
	every := Set{Rules: []Rule{{Name: "all", Priority: core.FYI}}}
	for _, set := range []Set{{}, Default(), every} {
		if _, ok := set.Match(it); ok || set.Prioritize(it) != core.ForYou {
			t.Errorf("the rules %v give %q", set.Rules, set.Prioritize(it))
		}
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{"bad yaml", "- name: [", "rules.yaml: yaml:"},
		{"bad age", "- name: a\n  when: {updated_within: soon}\n  priority: fyi", `rules.yaml, line 2, rule "a": updated_within cannot use "soon"`},
		{"body", "- name: a\n  when: {body: x}\n  priority: fyi", `rules.yaml, line 2, rule "a": when cannot use "body"`},
		{"empty file", "", "rules.yaml: the file has no list of rules"},
		{"flag is text", "- name: a\n  when: {regressed: yes}\n  priority: fyi", `rules.yaml, line 2, rule "a": the field "regressed" needs true or false, not "yes"`},
		{"no name", "- priority: fyi", "rules.yaml, line 1: rule 1 has no name"},
		{"no priority", "- name: a", `rules.yaml, line 1, rule "a": the rule has no priority`},
		{"no value", "- name: a\n  when: {env: }\n  priority: fyi", `rules.yaml, line 2, rule "a": the field "env" has no value`},
		{"not a list", "name: a", "rules.yaml: the file has no list of rules"},
		{"rule not a map", "- a", "rules.yaml, line 1: rule 1 is not a map"},
		{"same name", "- name: a\n  priority: fyi\n- name: a\n  priority: urgent", `rules.yaml, line 3: the rules on line 1 and line 3 have the name "a"`},
		{"title", "- name: a\n  priority: fyi\n  when:\n    title: x", `rules.yaml, line 4, rule "a": when cannot use "title"`},
		{"unknown field in when", "- name: a\n  when: {envv: production}\n  priority: fyi", `rules.yaml, line 2, rule "a": when has no field "envv". Use one of these fields: assigned_to_me, author,`},
		{"unknown priority", "- name: a\n  priority: high", `rules.yaml, line 2, rule "a": Zingatia has no priority "high"`},
		{"unknown rule field", "- name: a\n  priority: fyi\n  if: {env: x}", `rules.yaml, line 3, rule "a": a rule has no field "if"`},
		{"when not a map", "- name: a\n  when: production\n  priority: fyi", `rules.yaml, line 2, rule "a": when is not a map`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse("rules.yaml", []byte(tt.yaml))
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("got %v, want an error that starts with %q", err, tt.want)
			}
		})
	}
}

// A new signal in core.Signals must also get a field here, or rules cannot use it.
func TestFieldsHaveEverySignal(t *testing.T) {
	fields := Fields(core.Item{})
	typ := reflect.TypeFor[core.Signals]()
	for i := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if _, ok := fields[name]; !ok {
			t.Errorf("Fields has no %q", name)
		}
	}
}
