package gitlab

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core"
)

const (
	// The largest page that GitLab gives.
	fullPage = 100
	// A preview shows the start of a description. The page has the rest.
	maxBody = 1500
	// GitLab limits the complexity of one GraphQL query, so a query asks for a few merge requests only.
	mergeRequestsPerQuery = 10
)

// The fields of a merge request that the to-dos endpoint does not give.
const mergeRequestFields = `fragment f on MergeRequest {
	approved
	approvedBy { nodes { username } }
	diffStatsSummary { additions deletions fileCount }
	headPipeline { status }
}`

// Poll runs in one goroutine at a time, so the cache needs no lock.
type Source struct {
	baseURL    string
	cache      map[string]details
	client     *http.Client
	prioritize func(core.Item) core.Priority
	token      string
}

// details holds what GitLab gave for a merge request. MR is nil when the token cannot read it.
type details struct {
	MR      *mergeRequest
	Updated time.Time
}

type todo struct {
	Action string `json:"action_name"`
	Author struct {
		Username string `json:"username"`
	} `json:"author"`
	Body    string    `json:"body"`
	Created time.Time `json:"created_at"`
	ID      int       `json:"id"`
	Project struct {
		Path string `json:"path_with_namespace"`
	} `json:"project"`
	Target     target    `json:"target"`
	TargetType string    `json:"target_type"`
	TargetURL  string    `json:"target_url"`
	Updated    time.Time `json:"updated_at"`
}

// The issue or merge request of a to-do. Some fields belong to one type only.
type target struct {
	Assignees   []user   `json:"assignees"`
	Conflicts   bool     `json:"has_conflicts"`
	Description string   `json:"description"`
	Draft       bool     `json:"draft"`
	DueDate     string   `json:"due_date"`
	IID         int      `json:"iid"`
	Labels      []string `json:"labels"`
	Milestone   struct {
		Title string `json:"title"`
	} `json:"milestone"`
	Notes        int       `json:"user_notes_count"`
	SourceBranch string    `json:"source_branch"`
	State        string    `json:"state"`
	TargetBranch string    `json:"target_branch"`
	Title        string    `json:"title"`
	Updated      time.Time `json:"updated_at"`
}

type user struct {
	Username string `json:"username"`
}

type mergeRequest struct {
	Approved   bool `json:"approved"`
	ApprovedBy struct {
		Nodes []user `json:"nodes"`
	} `json:"approvedBy"`
	Diff *struct {
		Additions int `json:"additions"`
		Deletions int `json:"deletions"`
		Files     int `json:"fileCount"`
	} `json:"diffStatsSummary"`
	Pipeline *struct {
		Status string `json:"status"`
	} `json:"headPipeline"`
}

// New needs the rules, because Poll asks for fresh details of the items that are urgent or for the user.
func New(baseURL, token string, prioritize func(core.Item) core.Priority) *Source {
	return &Source{
		baseURL:    baseURL,
		cache:      map[string]details{},
		client:     &http.Client{Timeout: 30 * time.Second},
		prioritize: prioritize,
		token:      token,
	}
}

// Check reads one to-do. A poll also reads the details of all merge requests, which can need more than a minute.
func (s *Source) Check(ctx context.Context) error {
	_, _, err := s.fetchPage(ctx, "1", 1)
	return err
}

func (s *Source) ID() string {
	return "gitlab"
}

// The pending list is small and always current, so the cursor does not move. The to-dos give
// most details. A GraphQL request for each 10 merge requests adds the pipeline, the approvals and
// the size of the change, but only for those that stale names. Only an error from the to-dos
// stops the poll.
func (s *Source) Poll(ctx context.Context, cursor string) (adapter.Result, error) {
	todos, err := s.fetchAll(ctx)
	if err != nil {
		return adapter.Result{Next: cursor}, err
	}
	groups := group(todos)
	s.prune(groups)
	// The details only add facts, so after an error the items keep the last known details.
	if err := s.fetchMergeRequests(ctx, s.stale(groups)); err != nil {
		slog.Warn("gitlab did not get the details of the merge requests", "err", err)
	}
	items := make([]core.Item, 0, len(groups))
	for _, g := range groups {
		items = append(items, s.toItem(g, s.cache[key(g[0])].MR))
	}
	return adapter.Result{Complete: true, Items: items, Next: cursor}, nil
}

// UseLogin makes all requests with a client that sends the login itself, in place of a token.
func (s *Source) UseLogin(client *http.Client) {
	s.client, s.token = client, ""
}

// WriteScopes gives the scopes of the token that can do more than read. Zingatia only needs read_api.
func (s *Source) WriteScopes(ctx context.Context) ([]string, error) {
	path := "/api/v4/personal_access_tokens/self"
	if s.token == "" {
		path = "/oauth/token/info"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	// Both addresses give scopes. The one of a login also gives the newer name scope.
	var token struct {
		Scope  []string `json:"scope"`
		Scopes []string `json:"scopes"`
	}
	if _, err := s.do(req, &token); err != nil {
		return nil, err
	}
	if len(token.Scope) > 0 {
		token.Scopes = token.Scope
	}
	return slices.DeleteFunc(token.Scopes, readOnly), nil
}

// A scope that Zingatia does not know counts as a write scope: a warning too many does no harm.
func readOnly(scope string) bool {
	switch scope {
	case "email", "openid", "profile":
		return true
	}
	return strings.HasPrefix(scope, "read_")
}

func (s *Source) fetchAll(ctx context.Context) ([]todo, error) {
	var all []todo
	for page := "1"; page != ""; {
		todos, next, err := s.fetchPage(ctx, page, fullPage)
		if err != nil {
			return nil, err
		}
		all = append(all, todos...)
		page = next
	}
	return all, nil
}

func (s *Source) fetchPage(ctx context.Context, page string, size int) ([]todo, string, error) {
	params := url.Values{"page": {page}, "per_page": {strconv.Itoa(size)}, "state": {"pending"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/api/v4/todos?"+params.Encode(), nil)
	if err != nil {
		return nil, "", err
	}
	var todos []todo
	header, err := s.do(req, &todos)
	if err != nil {
		return nil, "", err
	}
	return todos, header.Get("X-Next-Page"), nil
}

// One target can have several to-dos. group puts them together, the newest first: it describes the item.
func group(todos []todo) [][]todo {
	var groups [][]todo
	index := map[string]int{}
	for _, td := range todos {
		k := key(td)
		i, seen := index[k]
		if !seen {
			i = len(groups)
			index[k] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], td)
	}
	for _, g := range groups {
		slices.SortStableFunc(g, func(a, b todo) int { return b.Updated.Compare(a.Updated) })
	}
	return groups
}

// prune keeps the cache as small as the list of to-dos.
func (s *Source) prune(groups [][]todo) {
	open := map[string]bool{}
	for _, g := range groups {
		open[key(g[0])] = true
	}
	maps.DeleteFunc(s.cache, func(k string, _ details) bool { return !open[k] })
}

// stale gives the merge requests that are new or changed. A pipeline that ends does not move
// updated_at in GitLab, so it also gives those that are urgent or for the user.
func (s *Source) stale(groups [][]todo) []todo {
	var mrs []todo
	for _, g := range groups {
		td := g[0]
		if td.TargetType != "MergeRequest" {
			continue
		}
		d, known := s.cache[key(td)]
		if !known || !d.Updated.Equal(td.Target.Updated) || s.prioritize(s.toItem(g, d.MR)) != core.FYI {
			mrs = append(mrs, td)
		}
	}
	return mrs
}

// fetchMergeRequests puts the details in the cache. After an error, the cache has the details
// that came before the error, and the next poll asks for the others again.
func (s *Source) fetchMergeRequests(ctx context.Context, mrs []todo) error {
	for chunk := range slices.Chunk(mrs, mergeRequestsPerQuery) {
		if err := s.query(ctx, chunk); err != nil {
			return err
		}
	}
	return nil
}

// query asks for each merge request under an alias, m0, m1 and so on. Variables carry the paths,
// so a path never needs escaping in the query text.
func (s *Source) query(ctx context.Context, todos []todo) error {
	var q strings.Builder
	vars := map[string]string{}
	var params []string
	for i, td := range todos {
		params = append(params, fmt.Sprintf("$p%d: ID!, $i%d: String!", i, i))
		fmt.Fprintf(&q, "m%d: project(fullPath: $p%d) { mergeRequest(iid: $i%d) { ...f } }\n", i, i, i)
		vars[fmt.Sprintf("p%d", i)] = td.Project.Path
		vars[fmt.Sprintf("i%d", i)] = strconv.Itoa(td.Target.IID)
	}
	body, err := json.Marshal(map[string]any{
		"query":     "query(" + strings.Join(params, ", ") + ") {\n" + q.String() + "}\n" + mergeRequestFields,
		"variables": vars,
	})
	if err != nil {
		return err
	}
	var resp struct {
		Data   map[string]*struct{ MergeRequest *mergeRequest }
		Errors []struct{ Message string }
	}
	if err := s.post(ctx, body, &resp); err != nil {
		return err
	}
	if len(resp.Errors) > 0 {
		return fmt.Errorf("gitlab: graphql: %s", resp.Errors[0].Message)
	}
	for i, td := range todos {
		// A project that the token cannot read gives null. The item then has fewer facts.
		d := details{Updated: td.Target.Updated}
		if p := resp.Data[fmt.Sprintf("m%d", i)]; p != nil {
			d.MR = p.MergeRequest
		}
		s.cache[key(td)] = d
	}
	return nil
}

func (s *Source) post(ctx context.Context, body []byte, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/api/graphql", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	_, err = s.do(req, v)
	return err
}

func (s *Source) do(req *http.Request, v any) (http.Header, error) {
	if s.token != "" {
		req.Header.Set("PRIVATE-TOKEN", s.token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gitlab: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &adapter.StatusError{Code: resp.StatusCode, Login: s.token == "", Source: "gitlab", Status: resp.Status}
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return nil, fmt.Errorf("gitlab: decode: %w", err)
	}
	return resp.Header, nil
}

func (s *Source) toItem(todos []todo, mr *mergeRequest) core.Item {
	newest := todos[0]
	it := core.Item{
		Author:    newest.Author.Username,
		Body:      body(newest),
		Container: newest.Project.Path,
		Created:   newest.Created,
		Facts:     facts(todos, mr),
		Key:       key(newest),
		Kind:      core.KindIssue,
		Source:    s.ID(),
		Title:     cmp.Or(newest.Target.Title, newest.Body),
		Updated:   newest.Updated,
		URL:       newest.TargetURL,
	}
	for _, td := range todos {
		if td.Created.Before(it.Created) {
			it.Created = td.Created
		}
		it.Signals = merge(it.Signals, signals(td.Action))
	}
	return it
}

// Other targets have no project number, so the to-do ID keeps each one visible.
func key(td todo) string {
	switch td.TargetType {
	case "Issue", "WorkItem":
		return fmt.Sprintf("gitlab:%s#%d", td.Project.Path, td.Target.IID)
	case "MergeRequest":
		return fmt.Sprintf("gitlab:%s!%d", td.Project.Path, td.Target.IID)
	default:
		return fmt.Sprintf("gitlab:todo:%d", td.ID)
	}
}

// The body of a to-do is the comment that made it, or else the title again. Without a title, the body is the title.
func body(td todo) core.Untrusted {
	var parts []string
	if td.Target.Title != "" && td.Body != td.Target.Title {
		parts = append(parts, td.Body)
	}
	parts = append(parts, td.Target.Description)
	text := strings.TrimSpace(strings.Join(slices.DeleteFunc(parts, isBlank), "\n\n"))
	return core.Untrusted(cut(text, maxBody))
}

func isBlank(s string) bool {
	return strings.TrimSpace(s) == ""
}

// cut keeps at most n characters and stops at a space when one is near the end.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	head := string([]rune(s)[:n])
	if i := strings.LastIndexAny(head, " \n"); i > len(head)*3/4 {
		head = head[:i]
	}
	return strings.TrimSpace(head) + " …"
}

// mr is nil when GitLab gave no details: then the item has fewer facts.
func facts(todos []todo, mr *mergeRequest) []core.Fact {
	t := todos[0].Target
	var all []core.Fact
	if todos[0].TargetType == "MergeRequest" {
		all = []core.Fact{
			{Label: "Reason", Value: reasons(todos)},
			{Label: "State", Value: mergeState(t)},
			{Label: "Pipeline", Value: pipeline(mr)},
			{Label: "Approvals", Value: approvals(mr)},
			{Label: "Changes", Value: changes(mr)},
			{Label: "Comments", Value: count(t.Notes)},
			{Label: "Branch", Value: branch(t)},
		}
	} else {
		all = []core.Fact{
			{Label: "Reason", Value: reasons(todos)},
			{Label: "State", Value: state(t.State)},
			{Label: "Labels", Value: core.Untrusted(strings.Join(t.Labels, ", "))},
			{Label: "Milestone", Value: core.Untrusted(t.Milestone.Title)},
			{Label: "Assignees", Value: usernames(t.Assignees)},
			{Label: "Due date", Value: core.Untrusted(t.DueDate)},
			{Label: "Comments", Value: count(t.Notes)},
		}
	}
	return slices.DeleteFunc(all, func(f core.Fact) bool { return f.Value == "" })
}

// reasons says why each to-do exists, without repeats.
func reasons(todos []todo) core.Untrusted {
	var all []string
	for _, td := range todos {
		if r := reason(td.Action); !slices.Contains(all, r) {
			all = append(all, r)
		}
	}
	return core.Untrusted(strings.Join(all, ", "))
}

func reason(action string) string {
	switch action {
	case "approval_required":
		return "your approval is necessary"
	case "assigned":
		return "assigned to you"
	case "build_failed":
		return "the pipeline failed"
	case "directly_addressed":
		return "addressed to you"
	case "marked":
		return "you added a to-do"
	case "member_access_requested":
		return "a user asks for access"
	case "mentioned":
		return "you are mentioned"
	case "merge_train_removed":
		return "removed from the merge train"
	case "review_requested":
		return "your review is requested"
	case "review_submitted":
		return "a review is submitted"
	case "unmergeable":
		return "the merge is not possible"
	default:
		return strings.ReplaceAll(action, "_", " ")
	}
}

func mergeState(t target) core.Untrusted {
	parts := []string{string(state(t.State))}
	if t.Draft {
		parts = append(parts, "draft")
	}
	if t.Conflicts {
		parts = append(parts, "has conflicts")
	}
	return core.Untrusted(strings.Join(parts, ", "))
}

func state(s string) core.Untrusted {
	if s == "opened" {
		return "open"
	}
	return core.Untrusted(s)
}

func pipeline(mr *mergeRequest) core.Untrusted {
	if mr == nil || mr.Pipeline == nil {
		return ""
	}
	return core.Untrusted(strings.ReplaceAll(strings.ToLower(mr.Pipeline.Status), "_", " "))
}

// approved is true when the merge request has all the approvals that its rules need.
func approvals(mr *mergeRequest) core.Untrusted {
	if mr == nil {
		return ""
	}
	by := mr.ApprovedBy.Nodes
	switch {
	case len(by) == 0 && mr.Approved:
		return "not necessary"
	case len(by) == 0:
		return "none"
	case mr.Approved:
		return core.Untrusted(fmt.Sprintf("%d (%s)", len(by), usernames(by)))
	default:
		return core.Untrusted(fmt.Sprintf("%d (%s), more necessary", len(by), usernames(by)))
	}
}

func changes(mr *mergeRequest) core.Untrusted {
	if mr == nil || mr.Diff == nil {
		return ""
	}
	files := "files"
	if mr.Diff.Files == 1 {
		files = "file"
	}
	return core.Untrusted(fmt.Sprintf("+%d -%d in %d %s", mr.Diff.Additions, mr.Diff.Deletions, mr.Diff.Files, files))
}

func branch(t target) core.Untrusted {
	if t.SourceBranch == "" {
		return ""
	}
	return core.Untrusted(t.SourceBranch + " → " + t.TargetBranch)
}

func count(n int) core.Untrusted {
	if n == 0 {
		return ""
	}
	return core.Untrusted(strconv.Itoa(n))
}

func usernames(users []user) core.Untrusted {
	names := make([]string, 0, len(users))
	for _, u := range users {
		names = append(names, u.Username)
	}
	return core.Untrusted(strings.Join(names, ", "))
}

func signals(action string) core.Signals {
	var sig core.Signals
	switch action {
	case "approval_required", "review_requested":
		sig.ReviewRequested = true
	case "assigned":
		sig.AssignedToMe = true
	case "directly_addressed", "mentioned":
		sig.MentionsMe = true
	}
	return sig
}

func merge(a, b core.Signals) core.Signals {
	a.AssignedToMe = a.AssignedToMe || b.AssignedToMe
	a.MentionsMe = a.MentionsMe || b.MentionsMe
	a.ReviewRequested = a.ReviewRequested || b.ReviewRequested
	return a
}
