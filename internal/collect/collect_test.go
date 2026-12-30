package collect

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/choices"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/rules"
)

type fakeSource struct {
	err    error
	id     string
	result adapter.Result
}

func (f *fakeSource) ID() string {
	return cmp.Or(f.id, "fake")
}

func (f *fakeSource) Poll(context.Context, string) (adapter.Result, error) {
	return f.result, f.err
}

func TestFailed(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sources := []adapter.Source{
		&fakeSource{err: errors.New("401 Unauthorized"), id: "gitlab"},
		&fakeSource{id: "jmap"},
		&fakeSource{err: errors.New("timeout"), id: "sentry"},
	}
	err = Run(context.Background(), st, sources, rules.Default(), nil)
	if got := Failed(err); !slices.Equal(got, []string{"gitlab", "sentry"}) {
		t.Errorf("Failed = %v, want [gitlab sentry]", got)
	}
	if want := "gitlab: 401 Unauthorized\nsentry: timeout"; err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
	if got := Failed(nil); got != nil {
		t.Errorf("Failed(nil) = %v, want nil", got)
	}
}

func TestRunClosesDroppedItems(t *testing.T) {
	tests := []struct {
		name     string
		complete bool
		want     int
	}{
		{"complete set", true, 0},
		{"partial set", false, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			src := &fakeSource{result: adapter.Result{Items: []core.Item{{Key: "fake:1", Source: "fake"}}}}
			if err := Run(ctx, st, []adapter.Source{src}, rules.Default(), nil); err != nil {
				t.Fatal(err)
			}

			src.result = adapter.Result{Complete: tt.complete}
			if err := Run(ctx, st, []adapter.Source{src}, rules.Default(), nil); err != nil {
				t.Fatal(err)
			}

			items, err := st.List(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != tt.want {
				t.Errorf("got %d open items, want %d", len(items), tt.want)
			}
		})
	}
}

// meetingSource waits for the other source, so two of them end only when both polls run at the same time.
type meetingSource struct {
	fakeSource
	arrived, other chan struct{}
}

func (m *meetingSource) Poll(ctx context.Context, cursor string) (adapter.Result, error) {
	close(m.arrived)
	select {
	case <-m.other:
		return m.fakeSource.Poll(ctx, cursor)
	case <-time.After(5 * time.Second):
		return adapter.Result{}, errors.New("the other source did not start")
	}
}

func TestRunPollsAtTheSameTime(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a, b := make(chan struct{}), make(chan struct{})
	sources := []adapter.Source{
		&meetingSource{fakeSource{id: "a", result: adapter.Result{Complete: true, Items: []core.Item{{Key: "a:1", Source: "a"}}}}, a, b},
		&meetingSource{fakeSource{id: "b", result: adapter.Result{Complete: true, Items: []core.Item{{Key: "b:1", Source: "b"}}}}, b, a},
	}
	if err := Run(context.Background(), st, sources, rules.Default(), nil); err != nil {
		t.Fatal(err)
	}
	items, err := st.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Errorf("got %d items, want one of each source", len(items))
	}
}

func TestRunKeepsItemsNextToAnError(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	src := &fakeSource{err: errors.New("one part fails"), result: adapter.Result{Items: []core.Item{{Key: "fake:1", Source: "fake"}}, Next: "later"}}
	if err := Run(ctx, st, []adapter.Source{src}, rules.Default(), nil); err == nil {
		t.Error("want the error of the source")
	}
	if _, err := st.Find(ctx, "fake:1"); err != nil {
		t.Errorf("the item is not in the store: %v", err)
	}
	if cursor, err := st.Cursor(ctx, "fake"); err != nil || cursor != "" {
		t.Errorf("cursor = %q, %v, want no move", cursor, err)
	}
}

// done runs for each source after its items are in the store, so a reader of the store sees them.
func TestRunReportsEachSource(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	broken := errors.New("broken")
	sources := []adapter.Source{
		&fakeSource{id: "a", result: adapter.Result{Items: []core.Item{{Key: "a:1", Source: "a"}}}},
		&fakeSource{id: "b", err: broken},
	}
	var mu sync.Mutex
	got := map[string]error{}
	err = Run(context.Background(), st, sources, rules.Default(), func(source string, err error) {
		mu.Lock()
		defer mu.Unlock()
		got[source] = err
		if items, _ := st.List(context.Background()); source == "a" && len(items) != 1 {
			t.Errorf("done for a runs before the items are saved: %d items", len(items))
		}
	})
	if !errors.Is(err, broken) {
		t.Errorf("Run() = %v", err)
	}
	if len(got) != 2 || got["a"] != nil || !errors.Is(got["b"], broken) {
		t.Errorf("done got %v", got)
	}
}

func TestRunUsesTheChoices(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "zingatia.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	item := func(source string) adapter.Result {
		return adapter.Result{Complete: true, Items: []core.Item{{Key: source + ":1", Kind: core.KindError, Source: source, Updated: time.Now()}}}
	}
	err = st.EditChoices(ctx, rules.Default(), func(c *choices.Choices) error {
		c.Off = []string{"slack"}
		c.Own = []choices.Rule{{Priority: core.Urgent, What: choices.Error}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sources := []adapter.Source{&fakeSource{err: errors.New("this source is off"), id: "slack"}, &fakeSource{id: "sentry", result: item("sentry")}}
	if err := Run(ctx, st, sources, rules.Default(), nil); err != nil {
		t.Error(err)
	}
	it, err := st.Find(ctx, "sentry:1")
	if err != nil || it.Priority != core.Urgent {
		t.Errorf("item = %+v, %v", it, err)
	}
}
