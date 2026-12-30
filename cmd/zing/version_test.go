package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestBuiltVersion(t *testing.T) {
	revision := []debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef"}}
	tests := []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{"no build info", nil, "devel"},
		{"go install", &debug.BuildInfo{Main: debug.Module{Version: "v0.1.0"}}, "v0.1.0"},
		{"go build in a repo", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Settings: revision}, "devel-0123456789ab"},
		{"go run", &debug.BuildInfo{}, "devel"},
	}
	for _, tt := range tests {
		if got := builtVersion(tt.info); got != tt.want {
			t.Errorf("%s: builtVersion = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestVersionNeedsNoStore(t *testing.T) {
	db := filepath.Join(t.TempDir(), "zingatia.db")
	t.Setenv("ZINGATIA_DB", db)
	version = "0.1.0"
	defer func() { version = "" }()
	for _, command := range []string{"--version", "version"} {
		var out strings.Builder
		if err := run(context.Background(), []string{command}, &out); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(out.String(), "zing 0.1.0 ") {
			t.Errorf("zing %s = %q", command, out.String())
		}
	}
	if _, err := os.Stat(db); err == nil {
		t.Error("zing version made a database")
	}
}
