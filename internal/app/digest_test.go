package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
)

func TestShowDigest(t *testing.T) {
	items := []core.Item{
		{Container: "design", Key: "s1", Priority: core.FYI, Source: "slack"},
		{Container: "acme/site", Key: "g1", Priority: core.FYI, Source: "github"},
		{Container: "design", Key: "s2", Priority: core.FYI, Source: "slack"},
		{Container: "design", Key: "hot", Priority: core.Urgent, Source: "slack"},
		{Container: "design", Key: "older", Priority: core.FYI, Source: "slack"},
	}
	last := store.Digest{At: noon.Add(4 * time.Second), Keys: []string{"s2", "gone", "g1", "hot", "s1"}}
	groups := []DigestGroup{{Keys: []string{"s2", "s1"}, Name: "Slack design"}, {Keys: []string{"g1"}, Name: "GitHub acme/site"}}
	opened := last
	opened.Opened = true
	tests := []struct {
		name string
		last store.Digest
		now  time.Time
		want Digest
	}{
		{"today", last, noon.Add(time.Hour), Digest{At: "12:00", Groups: groups, ID: "2026-12-28T12:00:04Z", New: true}},
		{"the next day", last, noon.Add(20 * time.Hour), Digest{At: "Monday, 12:00", Groups: groups, ID: "2026-12-28T12:00:04Z", New: true}},
		{"opened", opened, noon.Add(time.Hour), Digest{At: "12:00", Groups: groups, ID: "2026-12-28T12:00:04Z"}},
		{"nothing is left", store.Digest{At: noon, Keys: []string{"gone"}}, noon, Digest{Groups: []DigestGroup{}}},
		{"no digest yet", store.Digest{}, noon, Digest{Groups: []DigestGroup{}}},
	}
	for _, tt := range tests {
		if got := showDigest(tt.last, items, tt.now); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: showDigest() = %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
