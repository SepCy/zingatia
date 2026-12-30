package adapter

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/sepcy/zingatia/internal/core"
)

// ErrWait says that a service wants fewer requests. The login is good, and a later poll works without a change.
var ErrWait = errors.New("the service asks to wait")

type Source interface {
	ID() string
	Poll(ctx context.Context, cursor string) (Result, error)
}

type Result struct {
	// True only when Items is all that the source has now: the store closes its other open items.
	Complete bool
	Items    []core.Item
	Next     string
}

// StatusError is an answer that is not a success, so a caller can give the advice for its code.
type StatusError struct {
	Code int
	// Login is true when the request used a browser login and not a token, so the advice does not talk about a token.
	Login bool
	// Reason is a known code from the body of the answer. The rest of the body is never kept: other people wrote it.
	Reason string
	Source string
	Status string
}

// Waits tells if a poll failed only because the service wants fewer requests.
func Waits(err error) bool {
	var status *StatusError
	return errors.Is(err, ErrWait) || errors.As(err, &status) && status.Code == http.StatusTooManyRequests
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: %s", e.Source, e.Status)
}
