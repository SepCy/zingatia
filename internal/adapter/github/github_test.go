package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/rules"
)

const modified = "Thu, 17 Dec 2026 09:00:00 GMT"

func thread(id, reason, kind, title, url, updated string) string {
	return fmt.Sprintf(`{
		"id": %q,
		"reason": %q,
		"repository": {"full_name": "acme/shop", "html_url": "https://github.example/acme/shop"},
		"subject": {"latest_comment_url": null, "title": %q, "type": %q, "url": %s},
		"unread": true,
		"updated_at": %q
	}`, id, reason, title, kind, url, updated)
}

// The lanes are what the owner sees, so this test goes from the answer of GitHub to the priority.
func TestLanes(t *testing.T) {
	updated := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	issue := `"https://api.github.example/repos/acme/shop/issues/7"`
	pull := `"https://api.github.example/repos/acme/shop/pulls/8"`
	tests := []struct {
		reason, kind, url string
		signals           core.Signals
		want              core.Priority
	}{
		{"approval_requested", "CheckSuite", "null", core.Signals{ReviewRequested: true}, core.ForYou},
		{"assign", "Issue", issue, core.Signals{AssignedToMe: true}, core.ForYou},
		{"author", "Issue", issue, core.Signals{}, core.FYI},
		{"mention", "Issue", issue, core.Signals{MentionsMe: true}, core.ForYou},
		{"review_requested", "PullRequest", pull, core.Signals{ReviewRequested: true}, core.ForYou},
		{"subscribed", "Issue", issue, core.Signals{}, core.FYI},
		{"team_mention", "Issue", issue, core.Signals{}, core.FYI},
	}
	for _, tt := range tests {
		t.Run(tt.reason, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte("[" + thread("1", tt.reason, tt.kind, "Receipts", tt.url, updated) + "]"))
			}))
			defer srv.Close()
			res, err := New(srv.URL, "secret").Poll(context.Background(), "")
			if err != nil || len(res.Items) != 1 {
				t.Fatalf("Poll = %+v, %v", res, err)
			}
			rules.Default().Apply(res.Items)
			if it := res.Items[0]; it.Signals != tt.signals || it.Priority != tt.want {
				t.Errorf("signals = %+v, priority = %q, want %+v and %q", it.Signals, it.Priority, tt.signals, tt.want)
			}
		})
	}
}

func TestPollReadsEachPage(t *testing.T) {
	var got []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r)
		w.Header().Set("Last-Modified", modified)
		if r.URL.Query().Get("page") == "2" {
			w.Write([]byte("[" + thread("2", "subscribed", "Release", "v2", "null", "2026-12-16T09:00:00Z") + "]"))
			return
		}
		w.Header().Set("Link", `<https://elsewhere.example/notifications?page=2>; rel="next", <https://elsewhere.example/notifications?page=2>; rel="last"`)
		w.Write([]byte("[" + thread("1", "review_requested", "PullRequest", "Add a retry", `"https://api.github.example/repos/acme/shop/pulls/8"`, "2026-12-17T09:00:00Z") + "]"))
	}))
	defer srv.Close()

	res, err := New(srv.URL, "secret").Poll(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d requests, want 2", len(got))
	}
	for _, r := range got {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v3/notifications" || r.URL.Query().Get("per_page") != "50" {
			t.Errorf("request = %s %s", r.Method, r.URL)
		}
		if h := r.Header.Get("Authorization"); h != "Bearer secret" {
			t.Errorf("authorization = %q", h)
		}
		if h := r.Header.Get("If-Modified-Since"); h != "" {
			t.Errorf("a first poll asks only for changes since %q", h)
		}
	}
	if !res.Complete || len(res.Items) != 2 {
		t.Fatalf("result = %+v, want 2 items as the complete set", res)
	}
	at := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	want := core.Item{
		Container: "acme/shop",
		Created:   at,
		Facts:     []core.Fact{{Label: "Reason", Value: "your review is requested"}, {Label: "Type", Value: "pull request"}},
		Key:       "github:acme/shop#8",
		Kind:      core.KindIssue,
		Signals:   core.Signals{ReviewRequested: true},
		Source:    "github",
		Title:     "Add a retry",
		Updated:   at,
		URL:       "https://github.example/acme/shop/pull/8",
	}
	if !reflect.DeepEqual(res.Items[0], want) {
		t.Errorf("item = %+v, want %+v", res.Items[0], want)
	}
}

// fakeGitHub has no change after the first answer, and asks for one request each wait seconds.
func fakeGitHub(t *testing.T, wait string) (*Source, *[]string) {
	t.Helper()
	var since []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		since = append(since, r.Header.Get("If-Modified-Since"))
		w.Header().Set("X-Poll-Interval", wait)
		if r.Header.Get("If-Modified-Since") == modified {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Last-Modified", modified)
		w.Write([]byte("[]"))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "secret"), &since
}

func TestPollWithoutChanges(t *testing.T) {
	s, since := fakeGitHub(t, "60")
	start := time.Now()
	now := start
	s.now = func() time.Time { return now }
	ctx := context.Background()
	res, err := s.Poll(ctx, "")
	if err != nil || !res.Complete {
		t.Fatalf("first poll = %+v, %v", res, err)
	}

	steps := []struct {
		name     string
		after    time.Duration
		requests int
		since    string
		complete bool
	}{
		{"too early for GitHub", 59 * time.Second, 1, "", false},
		{"nothing is new", 61 * time.Second, 2, modified, false},
		{"too early after a 304", 100 * time.Second, 2, modified, false},
		{"a full read finds the threads that you read", 16 * time.Minute, 3, "", true},
	}
	for _, st := range steps {
		now = start.Add(st.after)
		if res, err = s.Poll(ctx, res.Next); err != nil {
			t.Fatalf("%s: %v", st.name, err)
		}
		if len(*since) != st.requests || (*since)[len(*since)-1] != st.since {
			t.Errorf("%s: the requests have If-Modified-Since %q, want %d requests and the last with %q", st.name, *since, st.requests, st.since)
		}
		// An answer without items must never be the complete set: the store would close every item.
		if res.Complete != st.complete || len(res.Items) != 0 {
			t.Errorf("%s: result = %+v, want complete %v", st.name, res, st.complete)
		}
	}
}

func TestPollErrors(t *testing.T) {
	tests := []struct {
		name   string
		header map[string]string
		status int
		body   string
		again  int
	}{
		{"wrong token", nil, http.StatusUnauthorized, "", 2},
		{"rate limit", map[string]string{"Retry-After": "60"}, http.StatusForbidden, "", 1},
		{"not JSON", nil, http.StatusOK, "<html>", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				for k, v := range tt.header {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tt.status)
				w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			s := New(srv.URL, "secret")
			for range 2 {
				res, err := s.Poll(context.Background(), "old")
				if err == nil || res.Complete || res.Next != "old" {
					t.Fatalf("Poll = %+v, %v, want an error and the cursor unchanged", res, err)
				}
				if strings.Contains(err.Error(), "secret") {
					t.Errorf("the error shows the token: %v", err)
				}
				var status *adapter.StatusError
				if tt.status == http.StatusUnauthorized && (!errors.As(err, &status) || status.Code != tt.status) {
					t.Errorf("error = %v, want the status %d", err, tt.status)
				}
				if wait := tt.header != nil; adapter.Waits(err) != wait {
					t.Errorf("Waits(%v) = %v, want %v", err, !wait, wait)
				}
			}
			if requests != tt.again {
				t.Errorf("2 polls made %d requests, want %d", requests, tt.again)
			}
		})
	}
}

func TestLinks(t *testing.T) {
	const api = "https://api.github.example/repos/acme/shop/"
	const web = "https://github.example/acme/shop"
	tests := []struct {
		kind, url, comment string
		key, link          string
	}{
		{"Issue", api + "issues/7", "", "github:acme/shop#7", web + "/issues/7"},
		{"Issue", api + "issues/7", api + "issues/7", "github:acme/shop#7", web + "/issues/7"},
		{"Issue", api + "issues/7", api + "issues/comments/99", "github:acme/shop#7", web + "/issues/7#issuecomment-99"},
		{"PullRequest", api + "pulls/8", api + "issues/comments/99", "github:acme/shop#8", web + "/pull/8#issuecomment-99"},
		{"Commit", api + "commits/abc", "", "github:thread:1", web + "/commit/abc"},
		{"CheckSuite", "", "", "github:thread:1", web + "/actions"},
		{"Discussion", "", "", "github:thread:1", web + "/discussions"},
		{"Release", api + "releases/5", "", "github:thread:1", web + "/releases"},
		{"Issue", "", "", "github:thread:1", web},
		{"SomethingNew", api + "things/7", "", "github:thread:1", web},
	}
	for _, tt := range tests {
		var n notification
		n.ID = "1"
		n.Repository.FullName, n.Repository.URL = "acme/shop", web
		n.Subject.CommentURL, n.Subject.Type, n.Subject.URL = tt.comment, tt.kind, tt.url
		if key, link := key(n), link(n); key != tt.key || link != tt.link {
			t.Errorf("%s %s: got %q and %q, want %q and %q", tt.kind, tt.url, key, link, tt.key, tt.link)
		}
	}
}

func TestAPIURL(t *testing.T) {
	tests := []struct{ web, want string }{
		{"https://github.com", "https://api.github.com"},
		{"https://git.acme.example", "https://git.acme.example/api/v3"},
	}
	for _, tt := range tests {
		if got := New(tt.web, "t").apiURL; got != tt.want {
			t.Errorf("the API of %s is %q, want %q", tt.web, got, tt.want)
		}
	}
}

func TestWriteScopes(t *testing.T) {
	tests := []struct{ scopes, want string }{
		{"notifications", ""},
		{"notifications, read:org, user:email", ""},
		{"gist, notifications, repo", "gist repo"},
		{"", ""},
	}
	for _, tt := range tests {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf("method = %s", r.Method)
			}
			w.Header().Set("X-OAuth-Scopes", tt.scopes)
			w.Write([]byte("{}"))
		}))
		got, err := New(srv.URL, "t").WriteScopes(context.Background())
		srv.Close()
		if err != nil || strings.Join(got, " ") != tt.want {
			t.Errorf("WriteScopes with %q = %v, %v, want %q", tt.scopes, got, err, tt.want)
		}
	}
}

func TestUseLogin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("headers = %v", r.Header)
		}
		w.Header().Set("X-OAuth-Scopes", "notifications")
	}))
	defer srv.Close()
	src := New(srv.URL, "old")
	src.UseLogin(srv.Client())
	if got, err := src.WriteScopes(context.Background()); err != nil || len(got) != 0 {
		t.Errorf("WriteScopes() = %q, %v", got, err)
	}
}
