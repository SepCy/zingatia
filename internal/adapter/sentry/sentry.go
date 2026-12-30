package sentry

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core"
)

const (
	cursorLayout = "2006-01-02T15:04:05"
	// The first poll needs the latest event of each issue. A few requests at the same time make it short, and
	// stay far below the rate limits of Sentry.
	detailsAtOnce = 4
	// The first poll reads this far back, so a cache entry older than this is never used again.
	keep = 7 * 24 * time.Hour
)

var errNotFound = errors.New("not found")

// The codes that Sentry puts in a refusal when the user must do something in Sentry first.
var reasons = []string{"2fa-required", "member-disabled-over-limit", "primary-email-verification-required", "sso-required"}

// Poll runs in one goroutine at a time, and only that goroutine changes the cache, so the cache needs no lock.
type Source struct {
	baseURL     string
	cache       map[string]latest
	client      *http.Client
	environment string
	orgs        []string
	token       string
}

type issue struct {
	Count     string    `json:"count"`
	Culprit   string    `json:"culprit"`
	FirstSeen time.Time `json:"firstSeen"`
	ID        string    `json:"id"`
	LastSeen  time.Time `json:"lastSeen"`
	Level     string    `json:"level"`
	Metadata  struct {
		Value string `json:"value"`
	} `json:"metadata"`
	Permalink string `json:"permalink"`
	Project   struct {
		Slug string `json:"slug"`
	} `json:"project"`
	ShortID string `json:"shortId"`
	// Each point is a time and a count of events.
	Stats struct {
		Day [][2]int64 `json:"24h"`
	} `json:"stats"`
	Substatus string `json:"substatus"`
	Title     string `json:"title"`
	UserCount int    `json:"userCount"`
}

// latest holds what the latest event of an issue adds. Substatus is the state of the issue at that time.
type latest struct {
	Frame     string
	LastSeen  time.Time
	Release   string
	Substatus string
}

// The shape of Data depends on Type: some entries, such as spans, hold a list. So Data stays raw
// until topFrame knows that the entry holds a stack.
type event struct {
	Entries []struct {
		Data json.RawMessage `json:"data"`
		Type string          `json:"type"`
	} `json:"entries"`
	Tags []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	} `json:"tags"`
}

type stackData struct {
	Frames []frame `json:"frames"`
	Values []struct {
		Stacktrace *struct {
			Frames []frame `json:"frames"`
		} `json:"stacktrace"`
	} `json:"values"`
}

type frame struct {
	AbsPath  string `json:"absPath"`
	Filename string `json:"filename"`
	Function string `json:"function"`
	InApp    bool   `json:"inApp"`
	Line     int    `json:"lineNo"`
	Module   string `json:"module"`
}

// New reads one organization, or more with a comma between them.
func New(baseURL, orgs, token, environment string) *Source {
	return &Source{
		baseURL:     baseURL,
		cache:       map[string]latest{},
		client:      &http.Client{Timeout: 30 * time.Second},
		environment: environment,
		orgs:        strings.FieldsFunc(orgs, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }),
		token:       token,
	}
}

// Cursor makes the next poll read only the issues that Sentry saw after t.
func Cursor(t time.Time) string {
	return t.UTC().Format(cursorLayout)
}

func (s *Source) ID() string {
	return "sentry"
}

// Organizations gives the slugs that the login can read.
func (s *Source) Organizations(ctx context.Context) ([]string, error) {
	var found []struct {
		Slug string `json:"slug"`
	}
	if err := s.get(ctx, "/api/0/organizations/", &found); err != nil {
		return nil, err
	}
	var slugs []string
	for _, o := range found {
		slugs = append(slugs, o.Slug)
	}
	return slugs, nil
}

// Poll makes one request for the list of each organization, and one more for each issue that is new to this
// process or changed state. The cache keeps the result, so the next polls do not ask again for a known issue.
// An organization with an error does not hide the items of the others.
func (s *Source) Poll(ctx context.Context, cursor string) (adapter.Result, error) {
	next := Cursor(time.Now()) + " " + strings.Join(s.orgs, ",")
	var errs []error
	var items []core.Item
	for _, org := range s.orgs {
		issues, env, err := s.fetch(ctx, org, query(since(cursor, org)))
		if err != nil {
			if len(s.orgs) > 1 {
				err = fmt.Errorf("organization %s: %w", org, err)
			}
			errs = append(errs, err)
			continue
		}
		now := time.Now()
		details := s.details(ctx, org, issues)
		for i, is := range issues {
			items = append(items, toItem(is, details[i], org, env, now))
		}
	}
	s.prune(time.Now())
	if err := errors.Join(errs...); err != nil {
		return adapter.Result{Items: items, Next: cursor}, err
	}
	return adapter.Result{Items: items, Next: next}, nil
}

// UseLogin makes all requests with a client that sends the login itself, in place of a token.
func (s *Source) UseLogin(client *http.Client) {
	s.client, s.token = client, ""
}

func query(cursor string) string {
	if cursor == "" {
		return "is:unresolved lastSeen:-7d"
	}
	return "is:unresolved lastSeen:>" + cursor
}

// since gives no cursor for an organization that the last poll did not read, so its first poll reads the last days.
func since(cursor, org string) string {
	at, orgs, listed := strings.Cut(cursor, " ")
	if listed && !slices.Contains(strings.Split(orgs, ","), org) {
		return ""
	}
	return at
}

// fetch reads all environments when the organization does not have the one in the settings. It gives the
// environment that it used.
func (s *Source) fetch(ctx context.Context, org, q string) ([]issue, string, error) {
	path := "/api/0/organizations/" + url.PathEscape(org) + "/issues/?"
	var issues []issue
	env := s.environment
	err := s.get(ctx, path+params(q, env).Encode(), &issues)
	if env != "" && errors.Is(err, errNotFound) {
		env = ""
		err = s.get(ctx, path+params(q, env).Encode(), &issues)
	}
	if errors.Is(err, errNotFound) {
		err = fmt.Errorf("sentry: the organization %s: %w", org, errNotFound)
	}
	return issues, env, err
}

func params(q, environment string) url.Values {
	v := url.Values{"groupStatsPeriod": {"24h"}, "limit": {"100"}, "query": {q}, "sort": {"date"}}
	if environment != "" {
		v.Set("environment", environment)
	}
	return v
}

// details gives the latest event of each issue from the cache, or asks Sentry when the issue is new or its state
// changed: a regression can come from other code. The details are extra, so an error gives an issue without them,
// not a failed poll. They are not cached: the next poll asks again. After a 429, the poll asks for no more details.
// Only this goroutine changes the cache: the requests write only their own element of the result.
func (s *Source) details(ctx context.Context, org string, issues []issue) []latest {
	all := make([]latest, len(issues))
	fetched := make([]bool, len(issues))
	var missing []int
	for i, is := range issues {
		all[i] = latest{LastSeen: is.LastSeen, Substatus: is.Substatus}
		if l, ok := s.cache[is.ID]; ok && l.Substatus == is.Substatus {
			l.LastSeen = is.LastSeen
			all[i], fetched[i] = l, true
			continue
		}
		missing = append(missing, i)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	slots := make(chan struct{}, detailsAtOnce)
	var requests sync.WaitGroup
	for _, i := range missing {
		slots <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		requests.Go(func() {
			defer func() { <-slots }()
			ev, err := s.fetchLatest(ctx, org, issues[i].ID)
			var status *adapter.StatusError
			if errors.As(err, &status) && status.Code == http.StatusTooManyRequests {
				cancel()
			}
			if err != nil && !errors.Is(err, errNotFound) {
				if !errors.Is(err, context.Canceled) {
					slog.Warn("sentry did not give the latest event of an issue", "issue", issues[i].ShortID, "err", err)
				}
				return
			}
			all[i].Frame, all[i].Release, fetched[i] = topFrame(ev), tag(ev, "release"), true
		})
	}
	requests.Wait()
	for i, is := range issues {
		if fetched[i] {
			s.cache[is.ID] = all[i]
		}
	}
	return all
}

func (s *Source) fetchLatest(ctx context.Context, org, id string) (event, error) {
	var ev event
	err := s.get(ctx, "/api/0/organizations/"+url.PathEscape(org)+"/issues/"+url.PathEscape(id)+"/events/latest/", &ev)
	return ev, err
}

func (s *Source) get(ctx context.Context, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+path, nil)
	if err != nil {
		return err
	}
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("sentry: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return fmt.Errorf("sentry: %s: %w", path, errNotFound)
	case http.StatusOK:
	default:
		return &adapter.StatusError{Code: resp.StatusCode, Login: s.token == "", Reason: reason(resp.Body), Source: "sentry", Status: resp.Status}
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("sentry: decode: %w", err)
	}
	return nil
}

// reason reads a code such as {"detail": {"code": "sso-required"}}. A detail that is a text gives no code.
func reason(body io.Reader) string {
	var answer struct {
		Detail json.RawMessage `json:"detail"`
	}
	var detail struct {
		Code string `json:"code"`
	}
	if json.NewDecoder(io.LimitReader(body, 64<<10)).Decode(&answer) != nil || json.Unmarshal(answer.Detail, &detail) != nil {
		return ""
	}
	if slices.Contains(reasons, detail.Code) {
		return detail.Code
	}
	return ""
}

// topFrame gives the newest frame of the application code. Sentry puts the exception that the
// program raised last, and in each stack trace the newest call last.
func topFrame(ev event) string {
	var stacks [][]frame
	for _, e := range ev.Entries {
		if e.Type != "exception" && e.Type != "stacktrace" {
			continue
		}
		// A stack frame is a detail: data in an unknown shape gives no frame, not a failed poll.
		var data stackData
		if json.Unmarshal(e.Data, &data) != nil {
			continue
		}
		switch e.Type {
		case "exception":
			for _, v := range data.Values {
				if v.Stacktrace != nil {
					stacks = append(stacks, v.Stacktrace.Frames)
				}
			}
		case "stacktrace":
			stacks = append(stacks, data.Frames)
		}
	}
	for _, frames := range slices.Backward(stacks) {
		for _, f := range slices.Backward(frames) {
			if f.InApp {
				return describe(f)
			}
		}
	}
	return ""
}

func describe(f frame) string {
	text := cmp.Or(f.Filename, f.AbsPath, f.Module)
	if f.Line > 0 {
		text += ":" + strconv.Itoa(f.Line)
	}
	if f.Function != "" {
		text += " in " + f.Function
	}
	return text
}

func tag(ev event, key string) string {
	for _, t := range ev.Tags {
		if t.Key == key {
			return t.Value
		}
	}
	return ""
}

// More events of a known error are not news, so Changed is the first event. A regression is news:
// the rules make it urgent, and the store marks a priority that goes up as a change.
// Two organizations can have the same short ID, so the key has the organization too.
func toItem(is issue, l latest, org, env string, now time.Time) core.Item {
	return core.Item{
		Body:      body(is),
		Changed:   is.FirstSeen,
		Container: is.Project.Slug,
		Created:   is.FirstSeen,
		Facts:     facts(is, l, now),
		Key:       "sentry:" + org + "/" + is.ShortID,
		Kind:      core.KindError,
		Signals: core.Signals{
			Env:       env,
			FirstSeen: is.Substatus == "new",
			Regressed: is.Substatus == "regressed",
		},
		Source:  "sentry",
		Title:   is.Title,
		Updated: is.LastSeen,
		URL:     is.Permalink,
	}
}

// The title is often a cut message, so the body gives all of it.
func body(is issue) core.Untrusted {
	parts := slices.DeleteFunc([]string{is.Metadata.Value, is.Culprit}, func(s string) bool { return s == "" })
	return core.Untrusted(strings.Join(parts, "\n\n"))
}

// The facts are written at poll time, so a time says "today" for the day of the poll.
func facts(is issue, l latest, now time.Time) []core.Fact {
	all := []core.Fact{
		{Label: "Events", Value: events(is)},
		{Label: "Users", Value: users(is.UserCount)},
		{Label: "First seen", Value: stamp(is.FirstSeen, now)},
		{Label: "Last seen", Value: stamp(is.LastSeen, now)},
		{Label: "Level", Value: core.Untrusted(is.Level)},
		{Label: "Release", Value: core.Untrusted(l.Release)},
		{Label: "Where", Value: core.Untrusted(l.Frame)},
	}
	return slices.DeleteFunc(all, func(f core.Fact) bool { return f.Value == "" })
}

func events(is issue) core.Untrusted {
	if len(is.Stats.Day) == 0 {
		return core.Untrusted(is.Count)
	}
	var day int64
	for _, point := range is.Stats.Day {
		day += point[1]
	}
	return core.Untrusted(fmt.Sprintf("%s (%d in 24h)", is.Count, day))
}

func users(n int) core.Untrusted {
	if n == 0 {
		return ""
	}
	return core.Untrusted(strconv.Itoa(n))
}

// The same style as the Telegram messages: a time from today shows the time only. A day name is
// clear for the last 6 days; after that, the date replaces it.
func stamp(t, now time.Time) core.Untrusted {
	if t.IsZero() {
		return ""
	}
	t = t.In(now.Location())
	y, mo, d := now.Date()
	today := time.Date(y, mo, d, 0, 0, 0, 0, now.Location())
	switch {
	case !t.Before(today):
		return core.Untrusted(t.Format("15:04"))
	case !t.Before(today.AddDate(0, 0, -6)):
		return core.Untrusted(t.Format("Mon 15:04"))
	case t.Year() == now.Year():
		return core.Untrusted(t.Format("2 Jan 15:04"))
	default:
		return core.Untrusted(t.Format("2 Jan 2006 15:04"))
	}
}

// prune forgets the issues that the next polls cannot return.
func (s *Source) prune(now time.Time) {
	maps.DeleteFunc(s.cache, func(_ string, l latest) bool { return now.Sub(l.LastSeen) > keep })
}
