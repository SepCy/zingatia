package browser

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestOpen(t *testing.T) {
	const url = "https://example.com/issues/1"
	tests := []struct {
		name      string
		programs  []string
		installed []string
		runErr    error
		wantArgs  []string
		wantErr   string
	}{
		{"first program", []string{"xdg-open", "wslview"}, []string{"xdg-open", "wslview"}, nil, []string{"/bin/xdg-open", url}, ""},
		{"second program", []string{"xdg-open", "wslview"}, []string{"wslview"}, nil, []string{"/bin/wslview", url}, ""},
		{"none installed", []string{"xdg-open"}, nil, nil, nil, "Open this link yourself: " + url},
		{"unknown system", nil, []string{"xdg-open"}, nil, nil, "Open this link yourself: " + url},
		{"start fails", []string{"open"}, []string{"open"}, errors.New("no display"), []string{"/bin/open", url}, "Open this link yourself: " + url},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookPath := func(name string) (string, error) {
				if slices.Contains(tt.installed, name) {
					return "/bin/" + name, nil
				}
				return "", exec.ErrNotFound
			}
			var gotArgs []string
			run := func(cmd *exec.Cmd) error {
				gotArgs = cmd.Args
				return tt.runErr
			}
			err := open(context.Background(), url, tt.programs, lookPath, run)
			if !slices.Equal(gotArgs, tt.wantArgs) {
				t.Errorf("ran %q, want %q", gotArgs, tt.wantArgs)
			}
			switch {
			case tt.wantErr == "" && err != nil:
				t.Errorf("error %v, want none", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Errorf("error %v, want one with %q", err, tt.wantErr)
			}
		})
	}
}

func TestOpenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	run := func(*exec.Cmd) error {
		t.Error("Open started a program after the context ended")
		return nil
	}
	if err := open(ctx, "https://example.com", []string{"open"}, exec.LookPath, run); err == nil {
		t.Error("Open gave no error for an ended context")
	}
}
