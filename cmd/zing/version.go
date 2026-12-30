package main

import (
	"cmp"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
)

// make release sets version with the linker flag -X main.version.
var version string

func printVersion(out io.Writer) error {
	info, _ := debug.ReadBuildInfo()
	_, err := fmt.Fprintf(out, "zing %s %s/%s %s\n", cmp.Or(version, builtVersion(info)), runtime.GOOS, runtime.GOARCH, runtime.Version())
	return err
}

// builtVersion reads what go install or go build wrote in the program.
func builtVersion(info *debug.BuildInfo) string {
	if info == nil {
		return "devel"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return "devel-" + s.Value[:min(len(s.Value), 12)]
		}
	}
	return "devel"
}
