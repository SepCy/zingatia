// Package oauth logs in with a code that the user types in a browser (RFC 8628), and it keeps the login fresh.
package oauth

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sepcy/zingatia/internal/filelock"
	"golang.org/x/oauth2"
)

const (
	// A token that ends during a request is no use.
	margin  = time.Minute
	timeout = 30 * time.Second
)

// ErrLogin means that only a new login helps.
var ErrLogin = errors.New("the service does not accept the login")

// refused holds the refresh token that a service refused, by login file, so that the next poll does not send it again.
var refused sync.Map

// Client is a public client: it has an ID and no secret.
type Client struct {
	DeviceURL string
	ID        string
	Scopes    []string
	Source    string
	TokenFile string
	TokenURL  string
}

// saved is the content of a login file. A refresh token belongs to the client that got it, so the file keeps its ID.
type saved struct {
	oauth2.Token
	ClientID string `json:"client_id,omitempty"`
}

// Code is what the user types on the page. Page can already have the code in it.
type Code struct {
	Page   string
	Text   string
	device *oauth2.DeviceAuthResponse
}

// Draft gives a client that keeps a new login apart until Keep.
func (c Client) Draft() Client {
	c.TokenFile += ".new"
	return c
}

// Drop removes the files of a draft that Keep did not take.
func (c Client) Drop() {
	os.Remove(c.TokenFile)
	os.Remove(c.TokenFile + ".lock")
}

// Finish waits until the user allows the access, then it saves the login.
func (c Client) Finish(ctx context.Context, code Code) error {
	tok, err := c.config().DeviceAccessToken(withTimeout(ctx), code.device)
	var refused *oauth2.RetrieveError
	switch {
	case errors.As(err, &refused) && refused.ErrorCode == "access_denied":
		return fmt.Errorf("%s: you did not allow the access.", c.Source)
	case errors.As(err, &refused) && refused.ErrorCode == "expired_token", errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%s: the code is too old.", c.Source)
	case err != nil:
		return fmt.Errorf("%s: the login did not finish: %w", c.Source, reason(err))
	}
	if err := os.MkdirAll(filepath.Dir(c.TokenFile), 0o700); err != nil {
		return fmt.Errorf("%s: %w", c.Source, err)
	}
	unlock, err := filelock.Lock(c.TokenFile + ".lock")
	if err != nil {
		return fmt.Errorf("%s: %w", c.Source, err)
	}
	defer unlock()
	return c.write(tok, c.ID)
}

// HTTP gives a client that sends the login with each request.
func (c Client) HTTP() *http.Client {
	return &http.Client{CheckRedirect: sameHost, Timeout: timeout, Transport: transport{c}}
}

// Keep makes the login of the draft the login of c. The lock stops zingd from writing an old refresh in its place.
func (c Client) Keep(draft Client) error {
	unlock, err := filelock.Lock(c.TokenFile + ".lock")
	if err != nil {
		return fmt.Errorf("%s: %w", c.Source, err)
	}
	defer unlock()
	if err := os.Rename(draft.TokenFile, c.TokenFile); err != nil {
		return fmt.Errorf("%s: %w", c.Source, err)
	}
	return nil
}

// Start asks the service for a code.
func (c Client) Start(ctx context.Context) (Code, error) {
	device, err := c.config().DeviceAuth(withTimeout(ctx))
	if err != nil {
		return Code{}, fmt.Errorf("%s: the service did not start the login: %w", c.Source, reason(err))
	}
	// GitHub gives an error with the status 200, and then these fields are empty.
	if device.DeviceCode == "" || device.VerificationURI == "" {
		return Code{}, fmt.Errorf("%s: the service did not start the login. Make sure that the app allows the device flow.", c.Source)
	}
	code := Code{Page: device.VerificationURI, Text: device.UserCode, device: device}
	if device.VerificationURIComplete != "" {
		code.Page = device.VerificationURIComplete
	}
	return code, nil
}

func (c Client) config() *oauth2.Config {
	return c.as(c.ID)
}

func (c Client) as(id string) *oauth2.Config {
	return &oauth2.Config{
		ClientID: id,
		Endpoint: oauth2.Endpoint{AuthStyle: oauth2.AuthStyleInParams, DeviceAuthURL: c.DeviceURL, TokenURL: c.TokenURL},
		Scopes:   c.Scopes,
	}
}

func withTimeout(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, &http.Client{Timeout: timeout})
}

// reason keeps the body of an answer out of the text, because it can hold a token.
func reason(err error) error {
	var refused *oauth2.RetrieveError
	if !errors.As(err, &refused) {
		return err
	}
	if refused.ErrorCode != "" {
		return errors.New(refused.ErrorCode)
	}
	return errors.New(refused.Response.Status)
}

// The file holds a refresh token. os.CreateTemp gives mode 0600, and a reader never sees a partial file.
func (c Client) write(tok *oauth2.Token, id string) error {
	tmp, err := os.CreateTemp(filepath.Dir(c.TokenFile), filepath.Base(c.TokenFile)+".tmp*")
	if err != nil {
		return fmt.Errorf("%s: %w", c.Source, err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := json.NewEncoder(tmp).Encode(saved{ClientID: id, Token: *tok}); err != nil {
		return fmt.Errorf("%s: %w", c.Source, err)
	}
	// The service made the old refresh token invalid, so the new one must be on the disk before the rename.
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("%s: %w", c.Source, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("%s: %w", c.Source, err)
	}
	return os.Rename(tmp.Name(), c.TokenFile)
}

// The transport adds the token to each request, so a redirect must not take it to a different host.
func sameHost(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("the service sent too many redirects")
	}
	if req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
		return fmt.Errorf("the service sent the request to a different address: %s", req.URL.Host)
	}
	return nil
}

type transport struct {
	client Client
}

// RoundTrip tries one more time after a 401, because a service can end a token early.
func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	tok, err := t.client.token(req.Context(), "")
	if err != nil {
		return nil, err
	}
	resp, err := send(req, tok)
	if err != nil || resp.StatusCode != http.StatusUnauthorized || tok.RefreshToken == "" || (req.Body != nil && req.GetBody == nil) {
		return resp, err
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
	if tok, err = t.client.token(req.Context(), tok.AccessToken); err != nil {
		return nil, err
	}
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, err
		}
		req = req.Clone(req.Context())
		req.Body = body
	}
	return send(req, tok)
}

// A RoundTripper must not change the request of the caller.
func send(req *http.Request, tok *oauth2.Token) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	return http.DefaultTransport.RoundTrip(req)
}

// token gives an access token that works, and not the refused one. A service can accept a refresh token one time only,
// so zing and zingd take turns, and the second one finds the new token in the file.
func (c Client) token(ctx context.Context, refusedAccess string) (*oauth2.Token, error) {
	file, err := c.read()
	if err != nil || fresh(&file.Token, refusedAccess) {
		return tokenOf(file), err
	}
	unlock, err := filelock.Lock(c.TokenFile + ".lock")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.Source, err)
	}
	defer unlock()
	file, err = c.read()
	if err != nil || fresh(&file.Token, refusedAccess) {
		return tokenOf(file), err
	}
	if dead, ok := refused.Load(c.TokenFile); ok && dead == file.RefreshToken {
		return nil, c.loginError()
	}
	id := cmp.Or(file.ClientID, c.ID)
	// When the caller stops in the middle of a refresh, the new token must still arrive in the file.
	tok, err := c.as(id).TokenSource(withTimeout(context.WithoutCancel(ctx)), &oauth2.Token{RefreshToken: file.RefreshToken}).Token()
	var answer *oauth2.RetrieveError
	if errors.As(err, &answer) && answer.ErrorCode != "" && answer.Response.StatusCode < http.StatusInternalServerError {
		refused.Store(c.TokenFile, file.RefreshToken)
		return nil, c.loginError()
	}
	if err != nil {
		return nil, fmt.Errorf("%s: the refresh of the login failed: %w", c.Source, reason(err))
	}
	return tok, c.write(tok, id)
}

func (c Client) loginError() error {
	return fmt.Errorf("%s: %w. Run zing add %s to log in again.", c.Source, ErrLogin, c.Source)
}

func tokenOf(file *saved) *oauth2.Token {
	if file == nil {
		return nil
	}
	return &file.Token
}

func (c Client) read() (*saved, error) {
	data, err := os.ReadFile(c.TokenFile)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.Source, err)
	}
	var file saved
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: the login file is not valid. Run zing add %s to log in again.", c.Source, c.Source)
	}
	return &file, nil
}

func fresh(tok *oauth2.Token, refused string) bool {
	if tok.AccessToken == "" || tok.AccessToken == refused {
		return false
	}
	return tok.Expiry.IsZero() || time.Until(tok.Expiry) > margin
}
