package report

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"
	"unicode"
)

func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// Every Chinese sentence the report can produce has an English version.
func TestEveryReportSentenceHasEnglish(t *testing.T) {
	fset := token.NewFileSet()
	for _, f := range []string{"report.go", "rows.go"} {
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := ""
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				name = fn.Name
			case *ast.SelectorExpr:
				name = fn.Sel.Name
			}
			arg := 0
			switch name {
			case "say", "tr":
			case "add":
				arg = 1
			default:
				return true
			}
			if len(call.Args) <= arg {
				return true
			}
			if lit, ok := call.Args[arg].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				s, _ := strconv.Unquote(lit.Value)
				if hasCJK(s) && enText[s] == "" {
					t.Errorf("%s: no English for %q", fset.Position(lit.Pos()), s)
				}
			}
			return true
		})
	}
	for _, s := range verdictText {
		if enText[s] == "" {
			t.Errorf("verdict %q has no English", s)
		}
	}
	for _, s := range dimLabel {
		if enText[s] == "" {
			t.Errorf("dimension %q has no English", s)
		}
	}
	for k := range labels {
		if labelEn(k) == k {
			t.Errorf("label %s has no English", k)
		}
	}
}
