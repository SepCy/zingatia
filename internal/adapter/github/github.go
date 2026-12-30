package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core"
)

const (
	// The docs do not say if Last-Modified changes when the user reads a thread. A full read finds it.
	fullEvery = 15 * time.Minute
	// The newest threads come first. An older one than these 500 does not need the user now.
	maxPages = 10
)

type Source struct {
	apiURL    string
	client    *http.Client
	now       func() time.Time
	token     string
	waitUntil time.Time
}

// position is the cursor. Modified is the Last-Modified text of GitHub, which goes back unchanged.
type position struct {
	Full     time.Time `json:"full"`
	Modified string    `json:"modified"`
	NotUntil time.Time `json:"not_until"`
}

type page struct {
	modified  string
	more      bool
	threads   []notification
	unchanged bool
	wait      time.Duration
}

type notification struct {
	ID         string `json:"id"`
	Reason     string `json:"reason"`
	Repository struct {
		FullName string `json:"full_name"`
		URL      string `json:"html_url"`
	} `json:"repository"`
	Subject struct {
		CommentURL string `json:"latest_comment_url"`
		Title      string `json:"title"`
		Type       string `json:"type"`
		URL        string `json:"url"`
	} `json:"subject"`
	Updated time.Time `json:"updated_at"`
}

func New(baseURL, token string) *Source {
	return &Source{
		apiURL: apiURL(baseURL),
		client: &http.Client{Timeout: 30 * time.Second},
		now:    time.Now,
		token:  token,
	}
}

func (s *Source) ID() string {
	return "github"
}

// Poll asks only for changes most of the time. An answer without a change is not an empty list, so
// its result is not complete and the store keeps the open items.
func (s *Source) Poll(ctx context.Context, cursor string) (adapter.Result, error) {
	now := s.now()
	if wait := s.waitUntil.Sub(now); wait > 0 {
		return adapter.Result{Next: cursor}, waitError(wait)
	}
	pos := decode(cursor)
	if now.Before(pos.NotUntil) {
		return adapter.Result{Next: cursor}, nil
	}
	if now.Sub(pos.Full) >= fullEvery {
		pos = position{Full: now}
	}
	first, err := s.fetchPage(ctx, 1, pos.Modified)
	if err != nil {
		return adapter.Result{Next: cursor}, err
	}
	pos.NotUntil = now.Add(first.wait)
	if first.unchanged {
		return adapter.Result{Next: pos.encode()}, nil
	}
	pos.Modified = first.modified
	threads, err := s.fetchRest(ctx, first)
	if err != nil {
		return adapter.Result{Next: cursor}, err
	}
	items := make([]core.Item, 0, len(threads))
	for _, n := range threads {
		items = append(items, s.toItem(n))
	}
	return adapter.Result{Complete: true, Items: items, Next: pos.encode()}, nil
}

// UseLogin makes all requests with a client that sends the login itself, in place of a token.
func (s *Source) UseLogin(client *http.Client) {
	s.client, s.token = client, ""
}

// WriteScopes gives the scopes of the token that Zingatia does not need. GitHub has no read-only
// scope for this: notifications is the smallest one, and it can also mark a thread as read.
func (s *Source) WriteScopes(ctx context.Context) ([]string, error) {
	resp, err := s.get(ctx, "/user", "")
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	scopes := strings.FieldsFunc(resp.Header.Get("X-OAuth-Scopes"), func(r rune) bool { return r == ',' || r == ' ' })
	return slices.DeleteFunc(scopes, readOnly), nil
}

// A cursor that Zingatia cannot read gives a full poll.
func decode(cursor string) position {
	var pos position
	if err := json.Unmarshal([]byte(cursor), &pos); err != nil {
		return position{}
	}
	return pos
}

func (p position) encode() string {
	b, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	return string(b)
}

func (s *Source) fetchRest(ctx context.Context, first page) ([]notification, error) {
	all := first.threads
	more := first.more
	for number := 2; more && number <= maxPages; number++ {
		p, err := s.fetchPage(ctx, number, "")
		if err != nil {
			return nil, err
		}
		all = append(all, p.threads...)
		more = p.more
	}
	return all, nil
}

func (s *Source) fetchPage(ctx context.Context, number int, since string) (page, error) {
	params := url.Values{"page": {strconv.Itoa(number)}, "per_page": {"50"}}
	resp, err := s.get(ctx, "/notifications?"+params.Encode(), since)
	if err != nil {
		return page{}, err
	}
	defer resp.Body.Close()
	p := page{
		modified:  resp.Header.Get("Last-Modified"),
		more:      strings.Contains(resp.Header.Get("Link"), `rel="next"`),
		unchanged: resp.StatusCode == http.StatusNotModified,
		wait:      seconds(resp.Header, "X-Poll-Interval"),
	}
	if p.unchanged {
		return p, nil
	}
	if err := json.NewDecoder(resp.Body).Decode(&p.threads); err != nil {
		return page{}, fmt.Errorf("github: decode: %w", err)
	}
	return p, nil
}

// The caller closes the body.
func (s *Source) get(ctx context.Context, route, since string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.apiURL+route, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if since != "" {
		req.Header.Set("If-Modified-Since", since)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github: %w", err)
	}
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotModified {
		return resp, nil
	}
	resp.Body.Close()
	// GitHub also uses 403 for too many requests, and then only this header tells it from a wrong token.
	if wait := seconds(resp.Header, "Retry-After"); wait > 0 {
		s.waitUntil = s.now().Add(wait)
		return nil, waitError(wait)
	}
	return nil, &adapter.StatusError{Code: resp.StatusCode, Login: s.token == "", Source: "github", Status: resp.Status}
}

func waitError(wait time.Duration) error {
	return fmt.Errorf("github: %w. The next try is in %s.", adapter.ErrWait, wait.Round(time.Second))
}

// seconds is zero when the header is missing or is not a number.
func seconds(h http.Header, name string) time.Duration {
	n, err := strconv.Atoi(h.Get(name))
	if err != nil {
		return 0
	}
	return time.Duration(n) * time.Second
}

func (s *Source) toItem(n notification) core.Item {
	return core.Item{
		Container: n.Repository.FullName,
		Created:   n.Updated,
		Facts: []core.Fact{
			{Label: "Reason", Value: core.Untrusted(reason(n.Reason))},
			{Label: "Type", Value: core.Untrusted(kind(n.Subject.Type))},
		},
		Key:     key(n),
		Kind:    core.KindIssue,
		Signals: signals(n.Reason),
		Source:  s.ID(),
		Title:   n.Subject.Title,
		Updated: n.Updated,
		URL:     link(n),
	}
}

func reason(r string) string {
	switch r {
	case "approval_requested":
		return "your approval is necessary"
	case "assign":
		return "assigned to you"
	case "author":
		return "you started it"
	case "ci_activity":
		return "a workflow run ended"
	case "comment":
		return "you commented"
	case "manual":
		return "you follow the thread"
	case "mention":
		return "you are mentioned"
	case "review_requested":
		return "your review is requested"
	case "security_alert":
		return "a security alert"
	case "state_change":
		return "you changed the state"
	case "subscribed":
		return "you watch the repository"
	case "team_mention":
		return "your team is mentioned"
	default:
		return strings.ReplaceAll(r, "_", " ")
	}
}

func kind(t string) string {
	switch t {
	case "CheckSuite":
		return "workflow run"
	case "PullRequest":
		return "pull request"
	default:
		return strings.ToLower(t)
	}
}

// Issues and pull requests share one list of numbers. Other subjects have no number.
func key(n notification) string {
	if number := number(n); number != "" {
		return fmt.Sprintf("github:%s#%s", n.Repository.FullName, number)
	}
	return "github:thread:" + n.ID
}

func number(n notification) string {
	last := lastPart(n.Subject.URL)
	if t := n.Subject.Type; t != "Issue" && t != "PullRequest" {
		return ""
	}
	if _, err := strconv.Atoi(last); err != nil {
		return ""
	}
	return last
}

func lastPart(address string) string {
	if address == "" {
		return ""
	}
	return path.Base(address)
}

func signals(reason string) core.Signals {
	var sig core.Signals
	switch reason {
	case "approval_requested", "review_requested":
		sig.ReviewRequested = true
	case "assign":
		sig.AssignedToMe = true
	case "mention":
		sig.MentionsMe = true
	}
	return sig
}

// The API gives the addresses of its own objects, not of the pages. A request for each object
// would give the page, but a private repository needs the scope repo for that, which can write.
func link(n notification) string {
	web := n.Repository.URL
	switch n.Subject.Type {
	case "CheckSuite":
		return web + "/actions"
	case "Commit":
		return web + "/commit/" + lastPart(n.Subject.URL)
	case "Discussion":
		return web + "/discussions"
	case "Issue":
		return numbered(n, web+"/issues/")
	case "PullRequest":
		return numbered(n, web+"/pull/")
	case "Release":
		return web + "/releases"
	default:
		return web
	}
}

func numbered(n notification, folder string) string {
	number := number(n)
	if number == "" {
		return n.Repository.URL
	}
	if strings.Contains(n.Subject.CommentURL, "/issues/comments/") {
		return folder + number + "#issuecomment-" + lastPart(n.Subject.CommentURL)
	}
	return folder + number
}

func apiURL(web string) string {
	if web == "https://github.com" {
		return "https://api.github.com"
	}
	return web + "/api/v3"
}

func readOnly(scope string) bool {
	return scope == "notifications" || scope == "user:email" || strings.HasPrefix(scope, "read:")
}
