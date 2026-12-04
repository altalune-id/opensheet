package boot

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sessionPkg = "altalune.id/opensheet/internal/platform/session"

// SECURITY: the system principal holds every scope-admitted permission of its org, so only the stdio entry may mint it and only the packages that resolve it may name its source.
func TestSourceSystem_OnlyInAllowedFiles(t *testing.T) {
	root := filepath.Join("..", "..")
	allowedDirs := []string{
		filepath.Join(root, "internal", "platform", "session"),
		filepath.Join(root, "internal", "platform", "authz"),
		filepath.Join(root, "internal", "platform", "audit"),
	}
	allowedFile := filepath.Join(root, "internal", "boot", "mcp_stdio.go")
	checkedConversion := filepath.Join(root, "internal", "cli", "prerun.go")
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "node_modules" || name == "vendor" || (strings.HasPrefix(name, ".") && path != root) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || path == allowedFile || slices.Contains(allowedDirs, filepath.Dir(path)) {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		if callsPkgFunc(f, importName(f, sessionPkg), "System", "SourceSystem") {
			t.Errorf("%s names session.System or session.SourceSystem; only the stdio entry and the session, authz and audit packages may", path)
		}
		if path != checkedConversion && convertsToSource(f, importName(f, sessionPkg)) {
			t.Errorf("%s converts a string to session.Source; a source read from input could name the system principal, so only %s may, behind its allowlist", path, checkedConversion)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func convertsToSource(f *ast.File, pkg string) bool {
	if pkg == "" {
		return false
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return !found
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Source" {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg {
				found = true
			}
		}
		return !found
	})
	return found
}

func importName(f *ast.File, path string) string {
	for _, imp := range f.Imports {
		if strings.Trim(imp.Path.Value, `"`) != path {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return path[strings.LastIndex(path, "/")+1:]
	}
	return ""
}

func callsPkgFunc(node ast.Node, pkg string, funcs ...string) bool {
	if pkg == "" {
		return false
	}
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return !found
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg && slices.Contains(funcs, sel.Sel.Name) {
			found = true
		}
		return !found
	})
	return found
}
