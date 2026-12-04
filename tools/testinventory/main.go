// testinventory reports executable cases and HTTP operations for plan validation.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Case struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Source   string `json:"source"`
	Line     int    `json:"line"`
	Requests int    `json:"requests"`
	Subtests int    `json:"subtests"`
	Loops    int    `json:"loops"`
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	pattern := regexp.MustCompile(`^Test((?:U|I|S)[0-9]{3})[A-Z]`)
	out := []Case{}
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fs := token.NewFileSet()
		f, e := parser.ParseFile(fs, path, nil, 0)
		if e != nil {
			return e
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			m := pattern.FindStringSubmatch(fn.Name.Name)
			if m == nil {
				return fmt.Errorf("test without a case ID: %s", fn.Name.Name)
			}
			relative, _ := filepath.Rel(root, path)
			c := Case{ID: m[1], Name: fn.Name.Name, Source: filepath.ToSlash(relative), Line: fs.Position(fn.Pos()).Line}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.ForStmt, *ast.RangeStmt:
					c.Loops++
				case *ast.CallExpr:
					if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
						switch sel.Sel.Name {
						case "req", "ServeHTTP":
							c.Requests++
						case "Run":
							c.Subtests++
						}
					}
				}
				return true
			})
			out = append(out, c)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err = json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}
