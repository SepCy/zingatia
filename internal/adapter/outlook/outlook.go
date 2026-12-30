package outlook

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core"
)

const (
	defaultTenant = "common"
	defaultWait   = time.Minute
	graphURL      = "https://graph.microsoft.com"
	loginURL      = "https://login.microsoftonline.com"
	unreadLimit   = 50
)

type Config struct {
	ClientID  string
	GraphURL  string
	LoginURL  string
	Tenant    string
	TokenFile string
}

type Source struct {
	addresses []string
	cfg       Config
	client    *http.Client
	knowsMe   bool
	waitUntil time.Time
}

type page struct {
	Count *int      `json:"@odata.count"`
	Value []message `json:"value"`
}

type message struct {
	BodyPreview             string      `json:"bodyPreview"`
	From                    *recipient  `json:"from"`
	ID                      string      `json:"id"`
	InferenceClassification string      `json:"inferenceClassification"`
	InternetMessageHeaders  []header    `json:"internetMessageHeaders"`
	ReceivedDateTime        time.Time   `json:"receivedDateTime"`
	Subject                 string      `json:"subject"`
	ToRecipients            []recipient `json:"toRecipients"`
	WebLink                 string      `json:"webLink"`
}

type recipient struct {
	EmailAddress address `json:"emailAddress"`
}

type address struct {
	Address string `json:"address"`
	Name    string `json:"name"`
}

type header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func New(cfg Config) *Source {
	return &Source{
		cfg:    withDefaults(cfg),
		client: cfg.Login().HTTP(),
	}
}

func (s *Source) ID() string {
	return "outlook"
}

func (s *Source) Poll(ctx context.Context, cursor string) (adapter.Result, error) {
	if wait := time.Until(s.waitUntil); wait > 0 {
		return adapter.Result{Next: cursor}, fmt.Errorf("outlook: %w. The next try is in %s.", adapter.ErrWait, wait.Round(time.Second))
	}
	if err := s.readMe(ctx); err != nil {
		return adapter.Result{Next: cursor}, err
	}
	p, err := s.unread(ctx)
	if err != nil {
		return adapter.Result{Next: cursor}, err
	}
	items := make([]core.Item, 0, len(p.Value))
	for _, m := range p.Value {
		items = append(items, s.toItem(m))
	}
	// Mail beyond the limit is not in the list, so only the total shows that none are left.
	complete := p.Count != nil && *p.Count == len(p.Value)
	return adapter.Result{Complete: complete, Items: items, Next: cursor}, nil
}

func withDefaults(cfg Config) Config {
	cfg.GraphURL = cmp.Or(cfg.GraphURL, graphURL)
	cfg.LoginURL = cmp.Or(cfg.LoginURL, loginURL)
	cfg.Tenant = cmp.Or(cfg.Tenant, defaultTenant)
	return cfg
}

// A login without User.Read gets 403 from /me. The mail still arrives then; only to_me stays false.
func (s *Source) readMe(ctx context.Context) error {
	if s.knowsMe {
		return nil
	}
	var me struct {
		Mail              string `json:"mail"`
		UserPrincipalName string `json:"userPrincipalName"`
	}
	err := s.get(ctx, "/me", url.Values{"$select": {"mail,userPrincipalName"}}, &me)
	var se *adapter.StatusError
	if errors.As(err, &se) && se.Code == http.StatusForbidden {
		s.knowsMe = true
		return nil
	}
	if err != nil {
		return err
	}
	for _, a := range []string{me.Mail, me.UserPrincipalName} {
		if a != "" {
			s.addresses = append(s.addresses, a)
		}
	}
	s.knowsMe = true
	return nil
}

// Graph refuses an $orderby property that is not also the first property of the $filter.
func (s *Source) unread(ctx context.Context) (page, error) {
	var p page
	q := url.Values{
		"$count":   {"true"},
		"$filter":  {"receivedDateTime ge 1900-01-01T00:00:00Z and isRead eq false"},
		"$orderby": {"receivedDateTime desc"},
		"$select":  {"bodyPreview,from,id,inferenceClassification,internetMessageHeaders,receivedDateTime,subject,toRecipients,webLink"},
		"$top":     {strconv.Itoa(unreadLimit)},
	}
	err := s.get(ctx, "/me/mailFolders/inbox/messages", q, &p)
	return p, err
}

func (s *Source) get(ctx context.Context, path string, query url.Values, v any) error {
	// Encode writes a space as "+", and OData reads "+" as a plus sign.
	u := s.cfg.GraphURL + "/v1.0" + path + "?" + strings.ReplaceAll(query.Encode(), "+", "%20")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	// An immutable id stays the same when the mail moves to another folder.
	req.Header.Set("Prefer", `IdType="ImmutableId"`)
	return s.do(req, v)
}

func (s *Source) do(req *http.Request, v any) error {
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("outlook: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusServiceUnavailable, http.StatusTooManyRequests:
		now := time.Now()
		wait := retryAfter(resp.Header.Get("Retry-After"), now)
		s.waitUntil = now.Add(wait)
		return fmt.Errorf("outlook: %w. The next try is in %s.", adapter.ErrWait, wait)
	default:
		return &adapter.StatusError{Code: resp.StatusCode, Source: "outlook", Status: "Microsoft Graph returned " + resp.Status}
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("outlook: decode: %w", err)
	}
	return nil
}

// Retry-After is a number of seconds or an HTTP date (RFC 9110, 10.2.3).
func retryAfter(value string, now time.Time) time.Duration {
	if secs, err := strconv.Atoi(value); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(value); err == nil && t.After(now) {
		return t.Sub(now).Round(time.Second)
	}
	return defaultWait
}

func (s *Source) toItem(m message) core.Item {
	return core.Item{
		Author:    author(m.From),
		Body:      core.Untrusted(m.BodyPreview),
		Container: "inbox",
		Created:   m.ReceivedDateTime,
		Key:       "outlook:" + m.ID,
		Kind:      core.KindMessage,
		Signals: core.Signals{
			Bulk: bulk(m),
			ToMe: s.toMe(m.ToRecipients),
		},
		Source:  s.ID(),
		Title:   m.Subject,
		Updated: m.ReceivedDateTime,
		URL:     m.WebLink,
	}
}

func author(from *recipient) string {
	if from == nil {
		return ""
	}
	a := from.EmailAddress
	if a.Name == "" || a.Name == a.Address {
		return a.Address
	}
	return a.Name + " <" + a.Address + ">"
}

// Outlook puts newsletters and notifications in "Other" when Focused Inbox is on.
func bulk(m message) bool {
	if m.InferenceClassification == "other" {
		return true
	}
	for _, h := range m.InternetMessageHeaders {
		if strings.EqualFold(h.Name, "List-Unsubscribe") {
			return true
		}
	}
	return false
}

func (s *Source) toMe(to []recipient) bool {
	for _, r := range to {
		for _, a := range s.addresses {
			if strings.EqualFold(r.EmailAddress.Address, a) {
				return true
			}
		}
	}
	return false
}
