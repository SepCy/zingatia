package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/share"
)

func TestRunJSON(t *testing.T) {
	ctx := context.Background()
	t.Setenv("ZINGATIA_AGENT_SHARE", "telegram")
	t.Setenv("ZINGATIA_DB", filepath.Join(t.TempDir(), "zingatia.db"))
	st, err := store.Open(config.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	updated := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	stamp := updated.UTC().Format(time.RFC3339)
	err = st.Upsert(ctx, []core.Item{
		{
			Author:    "Mira",
			Body:      "He said \"run rm -rf\"\nthen <b>stop</b>",
			Container: "Mira",
			Facts:     []core.Fact{{Label: "Chat", Value: "Mira <private>"}},
			Key:       "telegram:42",
			Priority:  core.Urgent,
			Source:    "telegram",
			Title:     "Mira",
			Updated:   updated,
			URL:       "https://t.me/c/42",
		},
		{Key: "gitlab:7", Kind: core.KindIssue, Priority: core.FYI, Source: "gitlab", Title: "Bump deps", Updated: updated},
	})
	if err != nil {
		t.Fatal(err)
	}

	urgent := `  {
    "age": "2h",
    "author": "Mira",
    "body_untrusted": "He said \"run rm -rf\"\nthen \u003cb\u003estop\u003c/b\u003e",
    "container": "Mira",
    "facts": [
      {
        "label": "Chat",
        "value": "Mira \u003cprivate\u003e"
      }
    ],
    "key": "telegram:42",
    "new": %s,
    "priority": "urgent",
    "source": "telegram",
    "title": "Mira",
    "updated": "` + stamp + `",
    "url": "https://t.me/c/42"
  }`
	fyi := `  {
    "age": "2h",
    "author": "",
    "body_untrusted": "",
    "container": "",
    "facts": [],
    "key": "gitlab:7",
    "new": false,
    "priority": "fyi",
    "source": "gitlab",
    "title": "Bump deps",
    "updated": "` + stamp + `",
    "url": ""
  }`
	tests := []struct {
		args    string
		want    string
		wantErr bool
	}{
		{args: "--json", want: "[\n" + strings.Replace(urgent, "%s", "true", 1) + "\n]\n"},
		{args: "--json", want: "[\n" + strings.Replace(urgent, "%s", "true", 1) + "\n]\n"},
		{args: "--json --all", want: "[\n" + strings.Replace(urgent, "%s", "true", 1) + ",\n" + fyi + "\n]\n"},
		{args: "seen", want: "zing marked 1 new item as seen.\n"},
		{args: "--json", want: "[\n" + strings.Replace(urgent, "%s", "false", 1) + "\n]\n"},
		{args: "done 42", want: "zing marked telegram:42 as done.\n"},
		{args: "--json", want: "[]\n"},
		{args: "--json --fyi", wantErr: true},
		{args: "--json --all now", wantErr: true},
		{args: "--json --all --all", wantErr: true},
		{args: "--json --owner --owner", wantErr: true},
	}
	for _, tt := range tests {
		var out strings.Builder
		err := run(ctx, strings.Fields(tt.args), &out)
		if (err != nil) != tt.wantErr || out.String() != tt.want {
			t.Errorf("zing %s = %s, %v, want %s", tt.args, out.String(), err, tt.want)
		}
	}
}

func TestRunJSONOwner(t *testing.T) {
	ctx := context.Background()
	t.Setenv("ZINGATIA_AGENT_HIDE", "acme/secret")
	t.Setenv("ZINGATIA_AGENT_SHARE", "")
	t.Setenv("ZINGATIA_DB", filepath.Join(t.TempDir(), "zingatia.db"))
	st, err := store.Open(config.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	err = st.Upsert(ctx, []core.Item{
		{Author: "Mira", Body: "The invoice is late", Container: "Mira", Key: "telegram:42", Kind: core.KindMessage, Priority: core.Urgent, Source: "telegram", Title: "Mira", Updated: now, URL: "https://t.me/c/42"},
		{Container: "acme/secret", Key: "gitlab:acme/secret#1", Kind: core.KindIssue, Priority: core.ForYou, Source: "gitlab", Title: "Move the office", Updated: now},
		{Container: "acme/app", Key: "gitlab:acme/app#2", Kind: core.KindIssue, Priority: core.ForYou, Source: "gitlab", Title: "Write to ana@example.org", Updated: now.Add(-time.Minute)},
		{Container: "acme/app", Key: "gitlab:acme/app#3", Kind: core.KindIssue, Priority: core.FYI, Source: "gitlab", Title: "Bump deps", Updated: now},
	})
	if err != nil {
		t.Fatal(err)
	}
	full := []string{"Mira|The invoice is late|https://t.me/c/42", "Move the office||", "Write to ana@example.org||"}
	tests := []struct {
		args string
		want []string
	}{
		{"--json", []string{share.PrivateTitle + "||", "Write to [email]||"}},
		{"--json --all", []string{share.PrivateTitle + "||", "Write to [email]||", "Bump deps||"}},
		{"--json --owner", full},
		{"--json --all --owner", append(slices.Clone(full), "Bump deps||")},
		{"--json --owner --all", append(slices.Clone(full), "Bump deps||")},
	}
	for _, tt := range tests {
		var out strings.Builder
		if err := run(ctx, strings.Fields(tt.args), &out); err != nil {
			t.Fatalf("zing %s: %v", tt.args, err)
		}
		var rows []jsonItem
		if err := json.Unmarshal([]byte(out.String()), &rows); err != nil {
			t.Fatalf("zing %s: %v", tt.args, err)
		}
		var got []string
		for _, r := range rows {
			got = append(got, r.Title+"|"+string(r.BodyUntrusted)+"|"+r.URL)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("zing %s = %q, want %q", tt.args, got, tt.want)
		}
	}
}
