package sentry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core"
)

const issuesJSON = `[
  {
    "culprit": "exportProject(export.ts)",
    "firstSeen": "2026-12-01T09:00:00Z",
    "lastSeen": "2026-12-17T09:10:00Z",
    "permalink": "https://sentry.example/issues/1/",
    "project": {"slug": "board"},
    "shortId": "SHOP-2AF",
    "substatus": "regressed",
    "title": "TypeError: Cannot read properties of undefined"
  }
]`

func TestPoll(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/events/latest/") {
			http.NotFound(w, r)
			return
		}
		got = r
		w.Write([]byte(issuesJSON))
	}))
	defer srv.Close()

	res, err := New(srv.URL, "acme", "secret", "production").Poll(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}

	if got.URL.Path != "/api/0/organizations/acme/issues/" {
		t.Errorf("path = %q", got.URL.Path)
	}
	if h := got.Header.Get("Authorization"); h != "Bearer secret" {
		t.Errorf("authorization = %q", h)
	}
	if q := got.URL.Query().Get("query"); q != "is:unresolved lastSeen:-7d" {
		t.Errorf("query = %q", q)
	}
	if e := got.URL.Query().Get("environment"); e != "production" {
		t.Errorf("environment = %q", e)
	}
	if res.Complete {
		t.Error("a poll with a cursor is not the complete set")
	}
	if res.Next == "" {
		t.Error("next cursor is empty")
	}
	if len(res.Items) != 1 {
		t.Fatalf("got %d items, want 1", len(res.Items))
	}
	it := res.Items[0]
	if it.Key != "sentry:acme/SHOP-2AF" || it.Container != "board" || it.Kind != core.KindError {
		t.Errorf("item = %+v", it)
	}
	if !it.Signals.Regressed || it.Signals.Env != "production" {
		t.Errorf("signals = %+v", it.Signals)
	}
	firstSeen := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	lastSeen := time.Date(2026, 12, 17, 9, 10, 0, 0, time.UTC)
	if !it.Changed.Equal(firstSeen) || !it.Updated.Equal(lastSeen) {
		t.Errorf("changed = %v, updated = %v, want first seen and last seen", it.Changed, it.Updated)
	}
}

func TestPollError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer srv.Close()

	res, err := New(srv.URL, "acme", "bad", "").Poll(context.Background(), "2026-12-17T08:00:00")
	if err == nil {
		t.Fatal("want an error")
	}
	if res.Next != "2026-12-17T08:00:00" {
		t.Errorf("cursor moved on error: %q", res.Next)
	}
}

// Sentry puts a code in the body of some refusals. zing keeps a known code only, and never the rest of the body.
func TestPollRefusal(t *testing.T) {
	tests := []struct {
		name, body, token string
		want              adapter.StatusError
	}{
		{"single sign-on", `{"detail":{"code":"sso-required","message":"Must login via SSO","extra":{"loginUrl":"https://x"}}}`, "",
			adapter.StatusError{Code: 401, Login: true, Reason: "sso-required", Source: "sentry", Status: "401 Unauthorized"}},
		{"two-factor", `{"detail":{"code":"2fa-required","message":"m"}}`, "tok",
			adapter.StatusError{Code: 401, Reason: "2fa-required", Source: "sentry", Status: "401 Unauthorized"}},
		{"unknown code", `{"detail":{"code":"\u001b[2Jsomething-new"}}`, "",
			adapter.StatusError{Code: 401, Login: true, Source: "sentry", Status: "401 Unauthorized"}},
		{"plain detail", `{"detail":"Invalid token"}`, "tok",
			adapter.StatusError{Code: 401, Source: "sentry", Status: "401 Unauthorized"}},
		{"no JSON", "nope", "",
			adapter.StatusError{Code: 401, Login: true, Source: "sentry", Status: "401 Unauthorized"}},
	}
	for _, tt := range tests {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(tt.body))
		}))
		src := New(srv.URL, "acme", tt.token, "")
		if tt.token == "" {
			src.UseLogin(srv.Client())
		}
		_, err := src.Poll(context.Background(), "")
		srv.Close()
		var got *adapter.StatusError
		if !errors.As(err, &got) || *got != tt.want {
			t.Errorf("%s: got %#v, want %#v", tt.name, got, tt.want)
		}
	}
}

func TestQuery(t *testing.T) {
	tests := []struct {
		cursor string
		want   string
	}{
		{"", "is:unresolved lastSeen:-7d"},
		{"2026-12-17T08:00:00", "is:unresolved lastSeen:>2026-12-17T08:00:00"},
	}
	for _, tt := range tests {
		if got := query(tt.cursor); got != tt.want {
			t.Errorf("query(%q) = %q, want %q", tt.cursor, got, tt.want)
		}
	}
}

func TestPollFacts(t *testing.T) {
	issues := readFile(t, "testdata/issues.json")
	latest := readFile(t, "testdata/latest.json")
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/api/0/organizations/acme/issues/4507311/events/latest/" {
			w.Write(latest)
			return
		}
		if p := r.URL.Query().Get("groupStatsPeriod"); p != "24h" {
			t.Errorf("groupStatsPeriod = %q", p)
		}
		w.Write(issues)
	}))
	defer srv.Close()

	res, err := New(srv.URL, "acme", "secret", "").Poll(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}

	if len(paths) != 2 {
		t.Errorf("requests = %v, want the list and the latest event", paths)
	}
	it := res.Items[0]
	if want := core.Untrusted("Cannot read properties of undefined (reading 'rows')\n\nexportProject(src/export)"); it.Body != want {
		t.Errorf("body = %q, want %q", it.Body, want)
	}
	want := []core.Fact{
		{Label: "Events", Value: "140 (12 in 24h)"},
		{Label: "Users", Value: "23"},
		{Label: "First seen", Value: stamp(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), time.Now())},
		{Label: "Last seen", Value: stamp(time.Date(2026, 12, 17, 9, 10, 0, 0, time.UTC), time.Now())},
		{Label: "Level", Value: "error"},
		{Label: "Release", Value: "board@2.4.1"},
		{Label: "Where", Value: "/src/export.ts:42 in exportProject"},
	}
	if !reflect.DeepEqual(it.Facts, want) {
		t.Errorf("facts = %v, want %v", it.Facts, want)
	}
}

func TestPollCache(t *testing.T) {
	tests := []struct {
		name      string
		substatus []string
		want      int
	}{
		{"known issue", []string{"ongoing", "ongoing", "ongoing"}, 1},
		{"regression", []string{"ongoing", "regressed", "regressed"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			substatus, events := "", 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/events/latest/") {
					events++
					w.Write([]byte(`{"entries": [], "tags": []}`))
					return
				}
				last := time.Now().UTC().Format(time.RFC3339)
				w.Write([]byte(`[{"id": "1", "shortId": "A-1", "substatus": "` + substatus + `", "lastSeen": "` + last + `"}]`))
			}))
			defer srv.Close()
			src := New(srv.URL, "acme", "secret", "")
			for _, substatus = range tt.substatus {
				if _, err := src.Poll(context.Background(), ""); err != nil {
					t.Fatal(err)
				}
			}
			if events != tt.want {
				t.Errorf("got %d event requests, want %d", events, tt.want)
			}
		})
	}
}

func TestPollEventError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/events/latest/") {
			http.Error(w, "slow down", http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(issuesJSON))
	}))
	defer srv.Close()

	src := New(srv.URL, "acme", "secret", "")
	res, err := src.Poll(context.Background(), "2026-12-17T08:00:00")
	if err != nil {
		t.Fatalf("a missing event detail failed the poll: %v", err)
	}
	if len(res.Items) == 0 {
		t.Fatal("want the issues without the event details")
	}
	if res.Next == "2026-12-17T08:00:00" {
		t.Error("the cursor did not move")
	}
	if len(src.cache) != 0 {
		t.Errorf("cache = %v, want no entry, so the next change asks again", src.cache)
	}
}

// manyIssues gives n issues that are new to the cache, so each one needs its latest event.
func manyIssues(n int) []byte {
	var list []string
	for i := range n {
		list = append(list, fmt.Sprintf(`{"id": "%d", "shortId": "A-%d", "lastSeen": "%s"}`, i, i, time.Now().UTC().Format(time.RFC3339)))
	}
	return []byte("[" + strings.Join(list, ",") + "]")
}

// The details of the first poll come a few at a time, not one after the other, so the first poll is short.
func TestPollDetailsAtTheSameTime(t *testing.T) {
	var mu sync.Mutex
	inside, most := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/events/latest/") {
			w.Write(manyIssues(12))
			return
		}
		mu.Lock()
		inside++
		most = max(most, inside)
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		inside--
		mu.Unlock()
		w.Write([]byte(`{"entries": [], "tags": [{"key": "release", "value": "r1"}]}`))
	}))
	defer srv.Close()
	src := New(srv.URL, "acme", "secret", "")
	res, err := src.Poll(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if most < 2 || most > detailsAtOnce {
		t.Errorf("at most %d event requests ran at the same time, want 2 to %d", most, detailsAtOnce)
	}
	if len(res.Items) != 12 || len(src.cache) != 12 {
		t.Errorf("got %d items and %d cache entries, want 12", len(res.Items), len(src.cache))
	}
	for _, it := range res.Items {
		if !slices.Contains(it.Facts, core.Fact{Label: "Release", Value: "r1"}) {
			t.Errorf("%s has no release: %v", it.Key, it.Facts)
		}
	}
}

// After Sentry asks zing to wait, the poll asks for no more details. The next poll asks again.
func TestPollDetailsStopAtTooManyRequests(t *testing.T) {
	var mu sync.Mutex
	events := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/events/latest/") {
			w.Write(manyIssues(30))
			return
		}
		mu.Lock()
		events++
		mu.Unlock()
		http.Error(w, "slow down", http.StatusTooManyRequests)
	}))
	defer srv.Close()
	res, err := New(srv.URL, "acme", "secret", "").Poll(context.Background(), "")
	if err != nil || len(res.Items) != 30 {
		t.Fatalf("got %d items, %v", len(res.Items), err)
	}
	if events > detailsAtOnce {
		t.Errorf("got %d event requests after the first 429, want %d at most", events, detailsAtOnce)
	}
}

func TestTopFrame(t *testing.T) {
	const lib = `{"filename": "lib.js", "function": "call", "lineNo": 1, "inApp": false}`
	tests := []struct {
		name    string
		entries string
		want    string
	}{
		{"no stack", `[]`, ""},
		{"only library code", `[{"type": "stacktrace", "data": {"frames": [` + lib + `]}}]`, ""},
		{
			"newest application frame",
			`[{"type": "stacktrace", "data": {"frames": [
				{"filename": "a.py", "function": "main", "lineNo": 3, "inApp": true},
				{"filename": "b.py", "function": "load", "lineNo": 9, "inApp": true},
				` + lib + `]}}]`,
			"b.py:9 in load",
		},
		{
			"last exception",
			`[{"type": "exception", "data": {"values": [
				{"stacktrace": {"frames": [{"filename": "cause.py", "function": "read", "lineNo": 1, "inApp": true}]}},
				{"stacktrace": null},
				{"stacktrace": {"frames": [{"filename": "raised.py", "function": "write", "lineNo": 2, "inApp": true}]}}]}}]`,
			"raised.py:2 in write",
		},
		{
			"breadcrumbs are not a stack",
			`[{"type": "breadcrumbs", "data": {"values": [{"message": "click"}]}}]`,
			"",
		},
		{"no line or function", `[{"type": "stacktrace", "data": {"frames": [{"module": "app.jobs", "inApp": true}]}}]`, "app.jobs"},
		{
			"an entry whose data is a list",
			`[{"type": "spans", "data": [{"op": "db"}]},
			{"type": "exception", "data": {"values": [{"stacktrace": {"frames": [{"filename": "app.ts", "function": "run", "lineNo": 4, "inApp": true}]}}]}}]`,
			"app.ts:4 in run",
		},
		{"a stack whose data has another shape", `[{"type": "stacktrace", "data": "broken"}]`, ""},
	}
	for _, tt := range tests {
		var ev event
		if err := json.Unmarshal([]byte(`{"entries": `+tt.entries+`}`), &ev); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := topFrame(ev); got != tt.want {
			t.Errorf("%s: topFrame = %q, want %q", tt.name, got, tt.want)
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

func TestPrune(t *testing.T) {
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	src := New("", "acme", "secret", "")
	src.cache = map[string]latest{
		"old":    {LastSeen: now.Add(-keep - time.Minute)},
		"recent": {LastSeen: now.Add(-time.Hour)},
	}
	src.prune(now)
	if _, ok := src.cache["old"]; ok || len(src.cache) != 1 {
		t.Errorf("cache after prune = %v, want only recent", src.cache)
	}
}

func TestStamp(t *testing.T) {
	zone := time.FixedZone("EAT", 3*60*60)
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, zone)
	tests := []struct {
		t    time.Time
		want core.Untrusted
	}{
		{time.Time{}, ""},
		{time.Date(2026, 12, 18, 6, 5, 0, 0, time.UTC), "09:05"},
		{time.Date(2026, 12, 17, 20, 30, 0, 0, time.UTC), "Thu 23:30"},
		{time.Date(2026, 12, 12, 9, 0, 0, 0, zone), "Sat 09:00"},
		{time.Date(2026, 12, 11, 9, 0, 0, 0, zone), "11 Dec 09:00"},
		{time.Date(2025, 12, 31, 9, 0, 0, 0, zone), "31 Dec 2025 09:00"},
	}
	for _, tt := range tests {
		if got := stamp(tt.t, now); got != tt.want {
			t.Errorf("stamp(%v) = %q, want %q", tt.t, got, tt.want)
		}
	}
}

func TestUseLogin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.URL.Path != "/api/0/organizations/" {
			t.Errorf("headers = %v", r.Header)
		}
		w.Write([]byte(`[{"slug":"acme"}]`))
	}))
	defer srv.Close()
	src := New(srv.URL, "", "old", "")
	src.UseLogin(srv.Client())
	if got, err := src.Organizations(context.Background()); err != nil || strings.Join(got, " ") != "acme" {
		t.Errorf("Organizations() = %q, %v", got, err)
	}
}

// The organization "new" has no environment production, and "locked" refuses the login.
func TestPollOrganizations(t *testing.T) {
	tests := []struct {
		name, orgs, cursor string
		keys               []string
		queries            []string
		wantErr            string
	}{
		{name: "two organizations", orgs: "acme, new", cursor: "2026-12-17T08:00:00 acme",
			keys:    []string{"sentry:acme/WEB-1 production", "sentry:new/WEB-1 "},
			queries: []string{"acme is:unresolved lastSeen:>2026-12-17T08:00:00", "new is:unresolved lastSeen:-7d"}},
		{name: "one refuses", orgs: "locked,acme", cursor: "2026-12-17T08:00:00",
			keys:    []string{"sentry:acme/WEB-1 production"},
			queries: []string{"acme is:unresolved lastSeen:>2026-12-17T08:00:00"},
			wantErr: "organization locked: sentry: 403 Forbidden"},
		{name: "one does not exist", orgs: "nope", wantErr: "sentry: the organization nope: not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var queries []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				parts := strings.Split(r.URL.Path, "/")
				org, q := parts[4], r.URL.Query()
				switch {
				case org == "locked":
					w.WriteHeader(http.StatusForbidden)
				case strings.HasSuffix(r.URL.Path, "/events/latest/"), org == "nope", org == "new" && q.Has("environment"):
					w.WriteHeader(http.StatusNotFound)
				default:
					queries = append(queries, org+" "+q.Get("query"))
					w.Write([]byte(`[{"id":"` + org + `","shortId":"WEB-1"}]`))
				}
			}))
			defer srv.Close()

			res, err := New(srv.URL, tt.orgs, "secret", "production").Poll(context.Background(), tt.cursor)
			if got := errText(err); got != tt.wantErr {
				t.Errorf("error = %q, want %q", got, tt.wantErr)
			}
			if err != nil && res.Next != tt.cursor {
				t.Errorf("cursor moved on error: %q", res.Next)
			}
			if err == nil && !strings.HasSuffix(res.Next, " acme,new") {
				t.Errorf("next cursor = %q, want the organizations", res.Next)
			}
			var keys []string
			for _, it := range res.Items {
				keys = append(keys, it.Key+" "+it.Signals.Env)
			}
			if !reflect.DeepEqual(keys, tt.keys) || !reflect.DeepEqual(queries, tt.queries) {
				t.Errorf("keys = %q, queries = %q, want %q and %q", keys, queries, tt.keys, tt.queries)
			}
		})
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
