package notify

import (
	"context"
	"time"
)

// Desktop shows the notifications of one system and reads its idle time.
type Desktop interface {
	// Clicks gives a nil channel when the system cannot report a click.
	Clicks(ctx context.Context) (<-chan uint32, error)
	IdleSources(now func() time.Time) []Idle
	Send(ctx context.Context, n Note) (uint32, error)
}

type linux struct{}

// New gives the desktop for a value of runtime.GOOS. Other Unix desktops also have gdbus.
func New(goos string) Desktop {
	if goos == "darwin" {
		return mac{command}
	}
	return linux{}
}

func (linux) Clicks(ctx context.Context) (<-chan uint32, error) {
	return Clicks(ctx)
}

func (linux) IdleSources(now func() time.Time) []Idle {
	return IdleSources(Gdbus, now)
}

func (linux) Send(ctx context.Context, n Note) (uint32, error) {
	return Send(ctx, Gdbus, n)
}
