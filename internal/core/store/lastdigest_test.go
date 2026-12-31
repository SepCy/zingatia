package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
)

func TestLastDigest(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "z.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	noon := time.Date(2026, 12, 30, 12, 0, 4, 123456789, time.UTC)
	five := noon.Add(5 * time.Hour)
	check := func(step string, at time.Time, opened bool, keys ...string) {
		t.Helper()
		got, err := st.LastDigest(ctx)
		if err != nil || !got.At.Equal(at) || got.Opened != opened || !slices.Equal(got.Keys, keys) {
			t.Errorf("%s: LastDigest() = %+v, %v", step, got, err)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check("no digest", time.Time{}, false)
	must(st.MarkDigested(ctx, []core.Item{{Key: "b"}, {Key: "a"}}, noon))
	check("new", noon, false, "b", "a")
	must(st.OpenDigest(ctx, noon))
	check("opened", noon, true, "b", "a")
	must(st.MarkDigested(ctx, []core.Item{{Key: "c"}}, five))
	check("the next one", five, false, "c")
	must(st.OpenDigest(ctx, noon))
	check("a page that is late opens the old one", five, false, "c")
}
