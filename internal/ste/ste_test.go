package ste

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Calls whose string arguments a person reads.
var userFacing = map[string]bool{
	"errors.New":   true,
	"fmt.Errorf":   true,
	"fmt.Fprintf":  true,
	"fmt.Fprintln": true,
	"fmt.Printf":   true,
	"fmt.Println":  true,
	"slog.Error":   true,
	"slog.Info":    true,
	"slog.Warn":    true,
}

var verb = regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z%]`)

func TestCheck(t *testing.T) {
	tests := []struct {
		text string
		want int
	}{
		{"Nothing needs you.", 0},
		{"Put the token in the .env file. Then start zingd.", 0},
		{"The token was rejected by Sentry.", 1},
		{"Please ensure that the token is valid.", 1},
		{strings.Repeat("word ", MaxWords+1) + ".", 1},
		{"2 items need you.\n" + strings.Repeat("- "+strings.Repeat("word ", 12)+"\n", 2), 0},
		{strings.Repeat("word ", 12) + "\n" + strings.Repeat("word ", 12), 1},
	}
	for _, tt := range tests {
		if got := Check(tt.text); len(got) != tt.want {
			t.Errorf("Check(%q) = %v, want %d problems", tt.text, got, tt.want)
		}
	}
}

func TestMessagesInCode(t *testing.T) {
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != "../.." && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		checkFile(t, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkFile(t *testing.T, path string) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || !userFacing[callName(call)] {
			return true
		}
		for _, arg := range call.Args {
			lit, ok := arg.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				continue
			}
			text, _ := strconv.Unquote(lit.Value)
			for _, p := range Check(verb.ReplaceAllString(text, "x")) {
				t.Errorf("%s: %s: %q", fset.Position(lit.Pos()), p.Reason, p.Sentence)
			}
		}
		return true
	})
}

func callName(call *ast.CallExpr) string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}
	return pkg.Name + "." + sel.Sel.Name
}
