package main

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestManageServiceUse(t *testing.T) {
	for _, args := range [][]string{nil, {"--yes"}, {"start"}, {"install", "zingd"}} {
		err := manageService(context.Background(), args, strings.NewReader(""), io.Discard)
		if err != errServiceUse {
			t.Errorf("zing service %q gives %v", args, err)
		}
	}
}
