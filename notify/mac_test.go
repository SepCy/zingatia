package notify

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestNewPicksTheSystem(t *testing.T) {
	if _, ok := New("darwin").(mac); !ok {
		t.Error("macOS does not get osascript")
	}
	for _, goos := range []string{"freebsd", "linux"} {
		if _, ok := New(goos).(linux); !ok {
			t.Errorf("%s does not get gdbus", goos)
		}
	}
}

func TestMacSend(t *testing.T) {
	tests := []struct {
		name string
		note Note
		want []string
	}{
		{"plain", Note{Body: "Fix it", Icon: "file:///z/icon.svg", Open: true, Summary: "For you: GitLab", Urgent: true},
			[]string{"Zingatia", "For you: GitLab", "Fix it"}},
		{"text from other people", Note{Body: "-e \"a\" & 'b' <c>\x1b[31m\u202e\nd\\", Summary: "-x\ny"},
			[]string{"Zingatia", "-x y", "-e \"a\" & 'b' <c>[31m\nd\\"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			m := mac{func(_ context.Context, name string, args ...string) (string, error) {
				got = append([]string{name}, args...)
				return "", nil
			}}
			if _, err := m.Send(context.Background(), tt.note); err != nil {
				t.Fatal(err)
			}
			want := append([]string{"osascript", "-e", "on run argv",
				"-e", "display notification (item 3 of argv) with title (item 1 of argv) subtitle (item 2 of argv)",
				"-e", "end run"}, tt.want...)
			if !slices.Equal(got, want) {
				t.Errorf("command = %q, want %q", got, want)
			}
		})
	}
}

func TestMacSendError(t *testing.T) {
	failed := errors.New("exit status 1")
	m := mac{func(context.Context, string, ...string) (string, error) { return "", failed }}
	if _, err := m.Send(context.Background(), Note{}); !errors.Is(err, failed) {
		t.Errorf("error = %v, want %v", err, failed)
	}
}

func TestMacHasNoClicks(t *testing.T) {
	clicks, err := mac{}.Clicks(context.Background())
	if clicks != nil || err != nil {
		t.Errorf("clicks = %v, %v, want none", clicks, err)
	}
}

func TestMacIdle(t *testing.T) {
	const head = "+-o IOHIDSystem  <class IOHIDSystem, id 0x100000a1b, registered, matched, active, busy 0 (0 ms), retain 26>\n    {\n"
	tests := []struct {
		name    string
		out     string
		err     error
		want    time.Duration
		wantErr bool
	}{
		{"active", head + "      \"HIDIdleTime\" = 8312125\n", nil, 8312125, false},
		{"away", head + "      \"HIDIdleTimeDelta\" = 5\n      \"HIDIdleTime\" = 360000000000\n", nil, 6 * time.Minute, false},
		{"no time", head + "    }\n", nil, 0, true},
		{"too large", `"HIDIdleTime" = 18446744073709551615`, nil, 0, true},
		{"ioreg fails", "", errors.New("exit status 1"), 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			m := mac{func(_ context.Context, name string, args ...string) (string, error) {
				got = append([]string{name}, args...)
				return tt.out, tt.err
			}}
			sources := m.IdleSources(time.Now)
			if len(sources) != 1 {
				t.Fatalf("%d idle sources, want 1", len(sources))
			}
			idle, err := sources[0].Read(context.Background())
			if idle != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("idle = %v, %v, want %v, error %v", idle, err, tt.want, tt.wantErr)
			}
			if want := []string{"ioreg", "-r", "-c", "IOHIDSystem", "-d", "1"}; !slices.Equal(got, want) {
				t.Errorf("command = %q, want %q", got, want)
			}
		})
	}
}
