package logs

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// problems reads Go source and names every log call that breaks the rules: the message must be fixed
// text, each field name must be fixed and on the list, and nothing may go around the logger.
func problems(fset *token.FileSet, f *ast.File) []string {
	var out []string
	add := func(n ast.Node, why string) { out = append(out, fset.Position(n.Pos()).String()+": "+why) }

	for _, im := range f.Imports {
		if im.Path.Value == `"log"` {
			add(im, `import "log" goes around the logger`)
		}
	}
	// Where the message is among the arguments, for each logging method.
	message := map[string]int{
		"Debug": 0, "Info": 0, "Warn": 0, "Error": 0,
		"DebugContext": 1, "InfoContext": 1, "WarnContext": 1, "ErrorContext": 1,
		"Log": 2, "LogAttrs": 2, "With": -1,
	}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); ok && (id.Name == "print" || id.Name == "println") {
			add(call, id.Name+" goes around the logger")
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkg, _ := sel.X.(*ast.Ident)
		if pkg != nil && pkg.Name == "fmt" && strings.HasPrefix(sel.Sel.Name, "Print") {
			add(call, "fmt."+sel.Sel.Name+" goes around the logger")
		}
		if pkg != nil && pkg.Name == "slog" && message[sel.Sel.Name] >= 0 {
			if _, isLog := message[sel.Sel.Name]; isLog {
				add(call, "use the logger from logs.New, not slog's own")
			}
		}
		at, ok := message[sel.Sel.Name]
		if !ok || len(call.Args) == 0 || (pkg != nil && pkg.Name == "http") {
			return true // http.Error is an answer, not a log line; err.Error() has no arguments
		}
		if at >= 0 {
			if at >= len(call.Args) || !fixed(call.Args[at]) {
				add(call, "the message must be fixed text")
				return true
			}
		}
		for i := at + 1; i < len(call.Args); i += 2 {
			lit, ok := call.Args[i].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				add(call.Args[i], "a field name must be fixed text")
				break
			}
			if name, _ := strconv.Unquote(lit.Value); !slices.Contains(Fields, name) {
				add(lit, "field "+name+" is not in logs.Fields")
			}
		}
		return true
	})
	return out
}

func fixed(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Kind == token.STRING
}

func TestLogCallsFollowTheRules(t *testing.T) {
	files := 0
	err := filepath.WalkDir("../..", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "ui") {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || strings.HasSuffix(p, "logs/logs.go") {
			return nil
		}
		files++
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			return err
		}
		for _, x := range problems(fset, f) {
			t.Error(x)
		}
		return nil
	})
	if err != nil || files < 3 {
		t.Fatalf("read %d files, %v", files, err)
	}
}

func TestTheGuardItselfCatchesMistakes(t *testing.T) {
	for src, want := range map[string]int{
		`l.Info("saved", "bytes", len(body))`:               0,
		`http.Error(w, text, 500); _ = err.Error()`:         0,
		`l.Info("saved " + ref)`:                            1,
		`l.Info(fmt.Sprintf("saved %s", ref))`:              1,
		`l.Info("saved", "body", body)`:                     1,
		`l.Info("saved", key, body)`:                        1,
		`l.Log(ctx, level, "saved", "token", t)`:            1,
		`l.With("amount", a).Info("saved")`:                 1,
		`l.ErrorContext(ctx, msg)`:                          1,
		`fmt.Println(body)`:                                 1,
		`println(body)`:                                     1,
		`slog.Info("saved")`:                                1,
		`l.Info("a", "status", 1, "ms", 2, "name", person)`: 1,
	} {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "x.go", "package x\nfunc f() {\n"+src+"\n}", 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := problems(fset, f); len(got) != want {
			t.Errorf("%s: want %d problems, got %v", src, want, got)
		}
	}
}
