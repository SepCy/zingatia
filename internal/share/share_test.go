package share

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
)

func chat(source string) core.Item {
	return core.Item{
		Author: "Mira", Body: "We close the office on Friday", Container: "Mira", Facts: []core.Fact{{Label: "Chat", Value: "Mira"}},
		Key: source + ":42", Kind: core.KindMessage, Priority: core.ForYou, Source: source, Title: "Mira: 2 unread", URL: "https://t.me/mira",
	}
}

func TestMailAndChatsArePrivate(t *testing.T) {
	for _, source := range []string{"gmail", "jmap", "outlook", "slack", "telegram", "a new source"} {
		t.Run(source, func(t *testing.T) {
			got, ok := Policy{}.Item(chat(source))
			want := core.Item{Key: source + ":42", Kind: core.KindMessage, Priority: core.ForYou, Source: source, Title: PrivateTitle}
			if !ok || !reflect.DeepEqual(got, want) {
				t.Errorf("Item() = %+v, %t, want %+v", got, ok, want)
			}
			if (Policy{}).Readable(chat(source)) {
				t.Error("Readable() = true")
			}
		})
	}
	unknown := chat("gitlab")
	unknown.Kind = "calendar"
	if (Policy{}).Readable(unknown) {
		t.Error("an unknown kind of item is readable")
	}
}

func TestShare(t *testing.T) {
	p, err := New([]string{"telegram"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := p.Item(chat("telegram")); got.Title != "Mira: 2 unread" || got.Body == "" {
		t.Errorf("a shared source gives %+v", got)
	}
	if p.Readable(chat("gmail")) {
		t.Error("telegram shares gmail too")
	}
	every, err := New([]string{"all"}, nil)
	if err != nil || !every.Readable(chat("gmail")) || !every.Readable(chat("slack")) {
		t.Errorf("all does not share each source: %v", err)
	}
	if _, err := New([]string{"gitlab"}, nil); err == nil || !strings.Contains(err.Error(), `"gitlab" is not a mail or chat source`) {
		t.Errorf("err = %v", err)
	}
}

func TestAReminderIsPrivateUntilTheUserSharesIt(t *testing.T) {
	it := chat(core.SourceReminder)
	it.Kind = core.KindReminder
	it.Reminder = core.Reminder{Due: time.Date(2026, 12, 30, 9, 0, 0, 0, time.Local), Folder: "/home/me/secret", Hour: true}
	got, ok := (Policy{}).Item(it)
	want := core.Item{
		Facts: []core.Fact{{Label: "Day", Value: "Wednesday 30 December 2026"}}, Key: it.Key, Kind: it.Kind, Priority: it.Priority,
		Reminder: core.Reminder{Due: it.Reminder.Due}, Source: it.Source, Title: "Private reminder",
	}
	if !ok || !reflect.DeepEqual(got, want) || (Policy{}).Readable(it) {
		t.Errorf("a new reminder = %+v, want %+v", got, want)
	}
	every, err := New([]string{core.SourceReminder}, nil)
	if err != nil || !every.Readable(it) || every.Readable(chat("slack")) {
		t.Errorf("the choice reminder does not share the reminders only: %v", err)
	}
	it.Reminder.Shared = true
	if got, ok := (Policy{}).Item(it); !ok || got.Title != it.Title || got.Body != it.Body {
		t.Errorf("a shared reminder = %+v, %t", got, ok)
	}
	hidden, err := New(nil, []string{core.SourceReminder})
	if err != nil || hidden.Readable(it) {
		t.Errorf("a hidden reminder is readable, %v", err)
	}
}

func TestHide(t *testing.T) {
	issue := core.Item{Container: "acme/secret/api", Key: "gitlab:acme/secret/api#7", Kind: core.KindIssue, Source: "gitlab"}
	tests := []struct {
		hide string
		it   core.Item
		want bool
	}{
		{"gitlab", issue, true},
		{"acme/secret/api", issue, true},
		{"Acme/Secret", issue, true},
		{"acme/sec", issue, false},
		{"gitlab:acme/secret/api#7", issue, true},
		{"github", issue, false},
		{"@mira", chat("telegram"), true},
	}
	for _, tt := range tests {
		t.Run(tt.hide, func(t *testing.T) {
			p, err := New([]string{"all"}, []string{tt.hide})
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := p.Item(tt.it); ok == tt.want {
				t.Errorf("hidden = %t, want %t", !ok, tt.want)
			}
			if got := len(p.Items([]core.Item{tt.it})); (got == 0) != tt.want {
				t.Errorf("Items() gives %d items", got)
			}
		})
	}
}

func TestItemRedactsEachField(t *testing.T) {
	const s = "ana@example.com"
	it := core.Item{
		Author: s, Body: s, Container: s, Facts: []core.Fact{{Label: s, Value: s}}, Key: "gitlab:a#1", Kind: core.KindIssue,
		Source: "gitlab", Title: s, URL: "https://x.example/?mail=" + s,
	}
	got, _ := Policy{}.Item(it)
	want := core.Item{
		Author: "[email]", Body: "[email]", Container: "[email]", Facts: []core.Fact{{Label: "[email]", Value: "[email]"}}, Key: "gitlab:a#1",
		Kind: core.KindIssue, Source: "gitlab", Title: "[email]", URL: "https://x.example/?mail=[email]",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Item() = %+v, want %+v", got, want)
	}
	if it.Facts[0].Value != s {
		t.Error("Item changed the facts that the user sees")
	}
}

func TestRedact(t *testing.T) {
	tests := []struct{ in, want string }{
		{"use glpat-abcDEF123456 now", "use [secret] now"},
		{"ghp_" + strings.Repeat("a1", 18), "[secret]"},
		{"xoxp-123-456-abcdef", "[secret]"},
		{"key AKIAIOSFODNN7EXAMPLE", "key [secret]"},
		{"glp\x00at-abcDEF123456", "[secret]"},
		{"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.abc-DEF", "[secret]"},
		{"Authorization: Bearer abcdefghijklmnop1234", "Authorization: Bearer [secret]"},
		{"-----BEGIN RSA PRIVATE KEY-----\nMIIE\nAAAA", "[secret]"},
		{"postgres://app:hunter2@db.example.com/shop", "postgres://app:[secret]@db.example.com/shop"},
		{"DB_PASSWORD=hunter", "DB_PASSWORD=[secret]"},
		{`{"password": "a b"}`, `{"password": "[secret] b"}`},
		{"The password is hunter2.", "The password is [secret]"},
		{"mot de passe : soleil", "mot de passe : [secret]"},
		{"https://x.example/a?token=abc123&b=1", "https://x.example/a?token=[secret]&b=1"},
		{"api_key: abc123def", "api_key: [secret]"},
		{"Ana <ana.b+c@mail.example.com>", "Ana <[email]>"},
		{"call +49 170 1234567 or 06 12 34 56 78", "call [phone] or [phone]"},
		{"card 4242 4242 4242 4242", "card [card]"},
		{"DE89 3704 0044 0532 0130 00", "[account]"},
		{"two: a@b.example, c@d.example", "two: [email], [email]"},
	}
	for _, tt := range tests {
		if got := Redact(tt.in); got != tt.want {
			t.Errorf("Redact(%q) = %q, want %q", tt.in, got, tt.want)
		}
		if again := Redact(tt.want); again != tt.want {
			t.Errorf("Redact(%q) = %q, want no change", tt.want, again)
		}
	}
}

// A model needs these texts to help with an error, so the patterns must not touch them.
func TestRedactKeepsTechnicalText(t *testing.T) {
	for _, s := range []string{
		"TimeoutError: payment did not answer", "SyntaxError: Unexpected token: foo", "TokenError: payment", "react@18.2.0 and shop@3.2.0",
		"pay/client.go:88 in Charge", "2026-12-20 14:59:38", "2026-12-20T14:59:38Z +0100", "+1200 -4500", "140 in 24h", "10.0.0.12:8080",
		"commit 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b", "https://sentry.example/organizations/acme/issues/4507311/", "line 4164, 1734346800",
		"550e8400-e29b-41d4-a716-446655440000", "@ana please look", "first line\nsecond line",
	} {
		if got := Redact(s); got != s {
			t.Errorf("Redact(%q) = %q, want no change", s, got)
		}
	}
}
