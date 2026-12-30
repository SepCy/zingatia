package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"

	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/service"
)

var errServiceUse = errors.New("zing service needs one command. Use install, status or uninstall. Add --yes to skip the question.")

func manageService(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	rest := slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--yes" })
	if len(rest) != 1 {
		return errServiceUse
	}
	m, err := service.New(runtime.GOOS, in, out)
	if err != nil {
		return err
	}
	m.Yes = len(rest) < len(args)
	switch rest[0] {
	case "install":
		if len(config.Sources()) == 0 {
			fmt.Fprintln(out, "zingd has no source yet. Run zing init to add one.")
		}
		return m.Install(ctx)
	case "status":
		return m.Status(ctx)
	case "uninstall":
		return m.Uninstall(ctx)
	}
	return errServiceUse
}
