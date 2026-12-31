package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// Digest is the last digest that told the user something. Without one, At is zero.
type Digest struct {
	At     time.Time
	Keys   []string
	Opened bool
}

type lastDigest struct {
	At   time.Time `json:"at"`
	Keys []string  `json:"keys"`
}

func (s *Store) LastDigest(ctx context.Context) (Digest, error) {
	value, err := s.Cursor(ctx, lastDigestCursor)
	if err != nil || value == "" {
		return Digest{}, err
	}
	var last lastDigest
	if err := json.Unmarshal([]byte(value), &last); err != nil {
		return Digest{}, fmt.Errorf("store: last digest: %w", err)
	}
	opened, err := s.Cursor(ctx, openedDigestCursor)
	if err != nil {
		return Digest{}, err
	}
	return Digest{At: last.At, Keys: last.Keys, Opened: opened == formatTime(last.At)}, nil
}

// OpenDigest records that the user opened the digest of this time. A digest that came after it stays new.
func (s *Store) OpenDigest(ctx context.Context, at time.Time) error {
	return s.SetCursor(ctx, openedDigestCursor, formatTime(at))
}
