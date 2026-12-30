package collect

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/sepcy/zingatia/internal/adapter"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/rules"
)

type SourceError struct {
	Err    error
	Source string
}

// Run polls all sources at the same time, so a slow source does not delay the items of another one.
// done, when it is not nil, runs for each source when its items are in the store. It can run in more goroutines at the same time.
func Run(ctx context.Context, st *store.Store, sources []adapter.Source, set rules.Set, done func(source string, err error)) error {
	chosen, err := st.Choices(ctx)
	if err != nil {
		return err
	}
	sources = slices.DeleteFunc(slices.Clone(sources), func(src adapter.Source) bool { return slices.Contains(chosen.Off, src.ID()) })
	// Each goroutine writes only its own element, so the errors need no lock and keep the poll order.
	errs := make([]error, len(sources))
	var polls sync.WaitGroup
	for i, src := range sources {
		polls.Go(func() {
			err := runOne(ctx, st, src, set)
			if err != nil {
				errs[i] = &SourceError{Err: err, Source: src.ID()}
			}
			if done != nil {
				done(src.ID(), err)
			}
		})
	}
	polls.Wait()
	// A rule can read the age of an item, so an item that no poll returned can change priority too.
	if chosen, err = st.Choices(ctx); err != nil {
		errs = append(errs, err)
	} else if err := st.Reprioritize(ctx, chosen.Rules(set).Prioritize); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Failed gives the sources that an error from Run names, in poll order.
func Failed(err error) []string {
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return nil
	}
	var failed []string
	for _, e := range joined.Unwrap() {
		var se *SourceError
		if errors.As(e, &se) {
			failed = append(failed, se.Source)
		}
	}
	return failed
}

func (e *SourceError) Error() string {
	return fmt.Sprintf("%s: %v", e.Source, e.Err)
}

func (e *SourceError) Unwrap() error {
	return e.Err
}

func runOne(ctx context.Context, st *store.Store, src adapter.Source, set rules.Set) error {
	cursor, err := st.Cursor(ctx, src.ID())
	if err != nil {
		return err
	}
	res, err := src.Poll(ctx, cursor)
	// A poll can take minutes, and the user can change a rule in that time.
	chosen, choicesErr := st.Choices(ctx)
	if choicesErr != nil {
		return errors.Join(err, choicesErr)
	}
	chosen.Rules(set).Apply(res.Items)
	if err != nil {
		// A source can read a part of its items. The cursor stays, so the next poll reads the missing part.
		return errors.Join(err, st.Upsert(ctx, res.Items))
	}
	if err := save(ctx, st, src.ID(), res); err != nil {
		return err
	}
	return st.SetCursor(ctx, src.ID(), res.Next)
}

func save(ctx context.Context, st *store.Store, source string, res adapter.Result) error {
	if res.Complete {
		return st.Replace(ctx, source, res.Items)
	}
	return st.Upsert(ctx, res.Items)
}
