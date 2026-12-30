package gitlab

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/core"
)

const firstPageJSON = `[
  {
    "action_name": "review_requested",
    "author": {"username": "amina"},
    "body": "Add the export button",
    "created_at": "2026-12-16T09:00:00.000Z",
    "id": 3,
    "project": {"path_with_namespace": "acme/web/board"},
    "target": {"iid": 12, "title": "Export button"},
    "target_type": "MergeRequest",
    "target_url": "https://gitlab.example/acme/web/board/-/merge_requests/12",
    "updated_at": "2026-12-17T09:00:00.000Z"
  }
]`

const secondPageJSON = `[
  {
    "action_name": "mentioned",
    "author": {"username": "juma"},
    "body": "Can you look at this?",
    "created_at": "2026-12-15T09:00:00.000Z",
    "id": 2,
    "project": {"path_with_namespace": "acme/web/board"},
    "target": {"iid": 12, "title": "Export button"},
    "target_type": "MergeRequest",
    "target_url": "https://gitlab.example/acme/web/board/-/merge_requests/12#note_1",
    "updated_at": "2026-12-15T10:00:00.000Z"
  },
  {
    "action_name": "assigned",
    "author": {"username": "juma"},
    "body": "Login fails",
    "created_at": "2026-12-14T09:00:00.000Z",
    "id": 1,
    "project": {"path_with_namespace": "acme/api"},
    "target": {"iid": 7, "title": "Login fails"},
    "target_type": "Issue",
    "target_url": "https://gitlab.example/acme/api/-/issues/7",
    "updated_at": "2026-12-14T10:00:00.000Z"
  }
]`

func TestPoll(t *testing.T) {
	var got []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/graphql" {
			w.Write([]byte(`{"data": {}}`))
			return
		}
		got = append(got, r)
		if r.URL.Query().Get("page") == "2" {
			w.Write([]byte(secondPageJSON))
			return
		}
		w.Header().Set("X-Next-Page", "2")
		w.Write([]byte(firstPageJSON))
	}))
	defer srv.Close()

	res, err := New(srv.URL, "secret", allFYI).Poll(context.Background(), "old")
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 2 {
		t.Fatalf("got %d requests, want 2", len(got))
	}
	for _, r := range got {
		if r.URL.Path != "/api/v4/todos" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if h := r.Header.Get("PRIVATE-TOKEN"); h != "secret" {
			t.Errorf("token = %q", h)
		}
		if q := r.URL.Query(); q.Get("state") != "pending" || q.Get("per_page") != "100" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
	}
	if !res.Complete {
		t.Error("all pending to-dos are the complete set")
	}
	if res.Next != "old" {
		t.Errorf("next cursor = %q, want it unchanged", res.Next)
	}
	items := res.Items
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	want := core.Item{
		Author:    "amina",
		Body:      "Add the export button",
		Container: "acme/web/board",
		Created:   time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC),
		Facts:     []core.Fact{{Label: "Reason", Value: "your review is requested, you are mentioned"}},
		Key:       "gitlab:acme/web/board!12",
		Kind:      core.KindIssue,
		Signals:   core.Signals{MentionsMe: true, ReviewRequested: true},
		Source:    "gitlab",
		Title:     "Export button",
		Updated:   time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC),
		URL:       "https://gitlab.example/acme/web/board/-/merge_requests/12",
	}
	if !reflect.DeepEqual(items[0], want) {
		t.Errorf("item = %+v, want %+v", items[0], want)
	}
	if items[1].Key != "gitlab:acme/api#7" || !items[1].Signals.AssignedToMe {
		t.Errorf("item = %+v", items[1])
	}
}

func TestPollError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer srv.Close()

	res, err := New(srv.URL, "bad", allFYI).Poll(context.Background(), "old")
	if err == nil {
		t.Fatal("want an error")
	}
	if res.Complete || res.Next != "old" {
		t.Errorf("result on error = %+v", res)
	}
}

func TestKey(t *testing.T) {
	tests := []struct {
		targetType string
		want       string
	}{
		{"Commit", "gitlab:todo:9"},
		{"Epic", "gitlab:todo:9"},
		{"Issue", "gitlab:acme/api#7"},
		{"MergeRequest", "gitlab:acme/api!7"},
		{"WorkItem", "gitlab:acme/api#7"},
	}
	for _, tt := range tests {
		td := todo{ID: 9, TargetType: tt.targetType}
		td.Project.Path = "acme/api"
		td.Target.IID = 7
		if got := key(td); got != tt.want {
			t.Errorf("key(%q) = %q, want %q", tt.targetType, got, tt.want)
		}
	}
}

func TestSignals(t *testing.T) {
	tests := []struct {
		action string
		want   core.Signals
	}{
		{"approval_required", core.Signals{ReviewRequested: true}},
		{"assigned", core.Signals{AssignedToMe: true}},
		{"build_failed", core.Signals{}},
		{"directly_addressed", core.Signals{MentionsMe: true}},
		{"marked", core.Signals{}},
		{"mentioned", core.Signals{MentionsMe: true}},
		{"review_requested", core.Signals{ReviewRequested: true}},
	}
	for _, tt := range tests {
		if got := signals(tt.action); got != tt.want {
			t.Errorf("signals(%q) = %+v, want %+v", tt.action, got, tt.want)
		}
	}
}

func TestPollFacts(t *testing.T) {
	todos := readFile(t, "testdata/todos.json")
	details := readFile(t, "testdata/graphql.json")
	var queries []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/graphql" {
			w.Write(todos)
			return
		}
		var q map[string]any
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		queries = append(queries, q)
		w.Write(details)
	}))
	defer srv.Close()

	res, err := New(srv.URL, "secret", allFYI).Poll(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}

	if len(queries) != 1 {
		t.Fatalf("got %d GraphQL requests, want 1", len(queries))
	}
	vars := map[string]any{"i0": "12", "p0": "acme/web/board"}
	if !reflect.DeepEqual(queries[0]["variables"], vars) {
		t.Errorf("variables = %v, want %v", queries[0]["variables"], vars)
	}
	tests := []struct {
		key   string
		body  core.Untrusted
		facts []core.Fact
	}{
		{
			key:  "gitlab:acme/web/board!12",
			body: "Adds an export button to the board.\n\nCloses #7.",
			facts: []core.Fact{
				{Label: "Reason", Value: "your review is requested, you are mentioned"},
				{Label: "State", Value: "open, draft, has conflicts"},
				{Label: "Pipeline", Value: "failed"},
				{Label: "Approvals", Value: "1 (mira), more necessary"},
				{Label: "Changes", Value: "+120 -30 in 4 files"},
				{Label: "Comments", Value: "3"},
				{Label: "Branch", Value: "export-button → main"},
			},
		},
		{
			key:  "gitlab:acme/api#7",
			body: "Since the last release, the login page shows an error 500.",
			facts: []core.Fact{
				{Label: "Reason", Value: "assigned to you"},
				{Label: "State", Value: "open"},
				{Label: "Labels", Value: "bug, P1"},
				{Label: "Milestone", Value: "v2.4"},
				{Label: "Assignees", Value: "me, juma"},
				{Label: "Due date", Value: "2026-12-20"},
			},
		},
	}
	if len(res.Items) != len(tests) {
		t.Fatalf("got %d items, want %d", len(res.Items), len(tests))
	}
	for i, tt := range tests {
		it := res.Items[i]
		if it.Key != tt.key || it.Body != tt.body {
			t.Errorf("item %d = %q with body %q, want %q with body %q", i, it.Key, it.Body, tt.key, tt.body)
		}
		if !reflect.DeepEqual(it.Facts, tt.facts) {
			t.Errorf("facts of %s = %v, want %v", tt.key, it.Facts, tt.facts)
		}
	}
}

func TestPollGraphQLError(t *testing.T) {
	todos := readFile(t, "testdata/todos.json")
	tests := []struct {
		name    string
		graphql func(w http.ResponseWriter)
	}{
		{"error in the answer", func(w http.ResponseWriter) {
			w.Write([]byte(`{"errors": [{"message": "Field 'approved' doesn't exist"}]}`))
		}},
		{"error status", func(w http.ResponseWriter) {
			http.Error(w, "slow down", http.StatusTooManyRequests)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/graphql" {
					tt.graphql(w)
					return
				}
				w.Write(todos)
			}))
			defer srv.Close()

			res, err := New(srv.URL, "secret", allFYI).Poll(context.Background(), "")
			if err != nil {
				t.Fatalf("a GraphQL error stopped the poll: %v", err)
			}
			if len(res.Items) != 2 || !res.Complete {
				t.Fatalf("result = %+v, want the 2 items as the complete set", res)
			}
			var labels []string
			for _, f := range res.Items[0].Facts {
				labels = append(labels, f.Label)
			}
			if want := []string{"Reason", "State", "Comments", "Branch"}; !reflect.DeepEqual(labels, want) {
				t.Errorf("facts = %v, want %v", labels, want)
			}
		})
	}
}

func TestPollAsksAgain(t *testing.T) {
	first := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		priority core.Priority
		updated  time.Time
		want     int
	}{
		{"no change", core.FYI, first, 1},
		{"the merge request changed", core.FYI, first.Add(time.Minute), 2},
		{"for you", core.ForYou, first, 2},
		{"urgent", core.Urgent, first, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeGitLab(t, 1)
			f.updated = first
			src := New(f.URL, "secret", func(core.Item) core.Priority { return tt.priority })
			poll(t, src)
			f.updated = tt.updated
			f.status = "SUCCESS"
			got := fact(poll(t, src)[0], "Pipeline")

			if f.queries != tt.want {
				t.Errorf("two polls made %d GraphQL requests, want %d", f.queries, tt.want)
			}
			want := core.Untrusted("running")
			if tt.want == 2 {
				want = "success"
			}
			if got != want {
				t.Errorf("pipeline = %q, want %q", got, want)
			}
		})
	}
}

func TestPollAsksOnceForAMissingMergeRequest(t *testing.T) {
	f := newFakeGitLab(t, 1)
	f.hidden = true
	src := New(f.URL, "secret", allFYI)
	poll(t, src)
	poll(t, src)
	if f.queries != 1 {
		t.Errorf("got %d GraphQL requests, want 1", f.queries)
	}
}

func TestPollKeepsDetailsAfterAnError(t *testing.T) {
	f := newFakeGitLab(t, 1)
	src := New(f.URL, "secret", allFYI)
	poll(t, src)
	f.updated = f.updated.Add(time.Minute)
	f.broken = true
	if got := fact(poll(t, src)[0], "Pipeline"); got != "running" {
		t.Errorf("pipeline after an error = %q, want the last known one", got)
	}
	f.broken = false
	f.status = "FAILED"
	if got := fact(poll(t, src)[0], "Pipeline"); got != "failed" {
		t.Errorf("pipeline after the error = %q, want failed", got)
	}
}

func TestPollForgetsClosedToDos(t *testing.T) {
	f := newFakeGitLab(t, 2)
	src := New(f.URL, "secret", allFYI)
	poll(t, src)
	f.count = 1
	poll(t, src)
	if len(src.cache) != 1 {
		t.Errorf("the cache has %d merge requests, want 1", len(src.cache))
	}
}

func TestQueryChunks(t *testing.T) {
	tests := []struct {
		mergeRequests int
		want          int
	}{
		{0, 0},
		{1, 1},
		{10, 1},
		{11, 2},
	}
	for _, tt := range tests {
		f := newFakeGitLab(t, tt.mergeRequests)
		poll(t, New(f.URL, "secret", allFYI))
		if f.queries != tt.want {
			t.Errorf("%d merge requests made %d requests, want %d", tt.mergeRequests, f.queries, tt.want)
		}
	}
}

// fakeGitLab has count merge requests with one to-do each. A test changes its fields between two polls.
type fakeGitLab struct {
	*httptest.Server
	broken  bool
	count   int
	hidden  bool
	queries int
	status  string
	updated time.Time
}

func newFakeGitLab(t *testing.T, count int) *fakeGitLab {
	f := &fakeGitLab{count: count, status: "RUNNING", updated: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
	f.Server = httptest.NewServer(http.HandlerFunc(f.answer))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeGitLab) answer(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/graphql" {
		todos := []map[string]any{}
		for i := range f.count {
			todos = append(todos, map[string]any{
				"id":          i,
				"project":     map[string]any{"path_with_namespace": "acme/web"},
				"target":      map[string]any{"iid": i, "updated_at": f.updated},
				"target_type": "MergeRequest",
			})
		}
		json.NewEncoder(w).Encode(todos)
		return
	}
	f.queries++
	if f.broken {
		http.Error(w, "slow down", http.StatusTooManyRequests)
		return
	}
	data := map[string]any{}
	for i := range f.count {
		data["m"+strconv.Itoa(i)] = map[string]any{"mergeRequest": map[string]any{"headPipeline": map[string]any{"status": f.status}}}
		if f.hidden {
			data["m"+strconv.Itoa(i)] = nil
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func allFYI(core.Item) core.Priority {
	return core.FYI
}

func poll(t *testing.T, src *Source) []core.Item {
	t.Helper()
	res, err := src.Poll(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	return res.Items
}

func fact(it core.Item, label string) core.Untrusted {
	for _, f := range it.Facts {
		if f.Label == label {
			return f.Value
		}
	}
	return ""
}

func TestBody(t *testing.T) {
	long := strings.Repeat("word ", 400)
	tests := []struct {
		name string
		todo todo
		want core.Untrusted
	}{
		{"title only", todo{Body: "Login fails", Target: target{Title: "Login fails"}}, ""},
		{"description", todo{Body: "Login fails", Target: target{Description: "Error 500", Title: "Login fails"}}, "Error 500"},
		{"comment and description", todo{Body: "Look here", Target: target{Description: "Error 500", Title: "Login fails"}}, "Look here\n\nError 500"},
		{"no title", todo{Body: "Fix typo"}, ""},
		{"long", todo{Target: target{Description: long, Title: "x"}}, core.Untrusted(strings.TrimSpace(long[:1500]) + " …")},
	}
	for _, tt := range tests {
		if got := body(tt.todo); got != tt.want {
			t.Errorf("%s: body = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestCut(t *testing.T) {
	tests := []struct {
		s    string
		n    int
		want string
	}{
		{"short", 10, "short"},
		{"one two three four", 14, "one two three …"},
		{"onetwothreefour", 8, "onetwoth …"},
		{"émoji ünïcode ok", 6, "émoji …"},
	}
	for _, tt := range tests {
		if got := cut(tt.s, tt.n); got != tt.want {
			t.Errorf("cut(%q, %d) = %q, want %q", tt.s, tt.n, got, tt.want)
		}
	}
}

func TestApprovals(t *testing.T) {
	two := &mergeRequest{Approved: true}
	two.ApprovedBy.Nodes = []user{{"amina"}, {"juma"}}
	tests := []struct {
		name string
		mr   *mergeRequest
		want core.Untrusted
	}{
		{"no details", nil, ""},
		{"none", &mergeRequest{}, "none"},
		{"no rule", &mergeRequest{Approved: true}, "not necessary"},
		{"enough", two, "2 (amina, juma)"},
	}
	for _, tt := range tests {
		if got := approvals(tt.mr); got != tt.want {
			t.Errorf("%s: approvals = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWriteScopes(t *testing.T) {
	tests := []struct {
		name, body string
		status     int
		want       []string
		wantErr    bool
	}{
		{"read only", `{"scopes":["read_api","read_user","profile"]}`, http.StatusOK, nil, false},
		{"write", `{"scopes":["api","read_user","write_repository"]}`, http.StatusOK, []string{"api", "write_repository"}, false},
		{"old GitLab", `{}`, http.StatusNotFound, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/v4/personal_access_tokens/self" {
					t.Errorf("request = %s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tt.status)
				w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			got, err := New(srv.URL, "t", allFYI).WriteScopes(context.Background())
			if strings.Join(got, " ") != strings.Join(tt.want, " ") || (err != nil) != tt.wantErr {
				t.Errorf("got %v, %v, want %v", got, err, tt.want)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+" "+r.URL.Query().Get("per_page"))
		if r.Header.Get("PRIVATE-TOKEN") != "good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-Next-Page", "2")
		w.Write([]byte(firstPageJSON))
	}))
	defer srv.Close()
	if err := New(srv.URL, "good", allFYI).Check(context.Background()); err != nil {
		t.Errorf("Check() = %v", err)
	}
	if err := New(srv.URL, "bad", allFYI).Check(context.Background()); err == nil {
		t.Error("Check() accepts a wrong token")
	}
	want := []string{"/api/v4/todos 1", "/api/v4/todos 1"}
	if !reflect.DeepEqual(asked, want) {
		t.Errorf("requests = %q, want %q", asked, want)
	}
}

func TestUseLogin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "" || r.URL.Path != "/oauth/token/info" {
			t.Errorf("headers = %v", r.Header)
		}
		w.Write([]byte(`{"scope":["api"],"scopes":["api"]}`))
	}))
	defer srv.Close()
	src := New(srv.URL, "old", allFYI)
	src.UseLogin(srv.Client())
	if got, err := src.WriteScopes(context.Background()); err != nil || strings.Join(got, " ") != "api" {
		t.Errorf("WriteScopes() = %q, %v", got, err)
	}
}
