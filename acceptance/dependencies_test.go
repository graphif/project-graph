package acceptance_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestTransitiveImports(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "-tags", "mygo_nowebview", "-f", "{{.ImportPath}}", "./internal/...")
	cmd.Dir = ".."
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("dependency traversal failed: %v %s", err, data)
	}
	for _, path := range strings.Fields(string(data)) {
		local, ok := strings.CutPrefix(path, "github.com/graphif/project-graph/")
		if !ok {
			continue
		}
		root, _, _ := strings.Cut(local, "/")
		switch root {
		case "builtin", "extensions", "services", "cmd":
			t.Errorf("core transitively imports %s", local)
		}
	}
}

func TestCoreBoundaries(t *testing.T) {
	root := filepath.Join("..", "internal")
	imports := map[string][]string{}
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		scope, err := filepath.Rel(root, filepath.Dir(name))
		if err != nil {
			return err
		}
		if scope == "testserver" {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Imports {
			path, err := strconv.Unquote(decl.Path.Value)
			if err != nil {
				return err
			}
			if path == "os" || path == "io/ioutil" || strings.HasSuffix(path, "/sys/windows") {
				t.Errorf("%s accesses files outside providers via %s", name, path)
			}
			if strings.HasPrefix(path, "github.com/graphif/project-graph/") {
				imports[scope] = append(imports[scope], path)
			}
			if scope == "graph" && strings.Contains(path, "egoist/mygo") {
				t.Error(name, path)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			op, ok := n.(*ast.BinaryExpr)
			if !ok || op.Op != token.EQL && op.Op != token.NEQ {
				return true
			}
			for _, expr := range []ast.Expr{op.X, op.Y} {
				if str, ok := expr.(*ast.BasicLit); ok && str.Kind == token.STRING {
					val, _ := strconv.Unquote(str.Value)
					if strings.HasPrefix(val, "prg:node.") || strings.HasPrefix(val, "prg:edge.") || val == "file" || val == "sftp" || val == "draft" {
						t.Errorf("%s hardcodes %s", name, val)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for scope, paths := range imports {
		for _, path := range paths {
			if strings.Contains(path, "/builtin/") || strings.Contains(path, "/extensions/") || strings.Contains(path, "/services/") {
				t.Errorf("%s depends on %s", scope, path)
			}
		}
	}
}
