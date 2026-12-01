package boot

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

var limitReadOnlyChecks = map[string]string{ //nolint:gochecknoglobals // Immutable manifest; not runtime state.
	"org/limits.go:CreateAllowed":           "a read for the console's hidden or disabled control; it saves nothing, so it needs no lock",
	"project/limits.go:CreateAllowed":       "a read for the console's disabled reason; it saves nothing, so it needs no lock",
	"role/limits.go:CreateAllowed":          "a read for the console's disabled reason; it saves nothing, so it needs no lock",
	"invite/limits.go:seatRefusal":          "runs under checkSeats' lock, or for SendAllowed's read that saves nothing",
	"spreadsheet/limits.go:registerAllowed": "a read before any Google call; saveNew checks again under the lock",
	"sheet/limits.go:PublishAllowed":        "a read before any Google call; saveNew checks again under the lock",
	"credential/limits.go:allowed":          "a read for the console's disabled reason; saveNew checks again under the lock",
}

var limitedCreates = []string{ //nolint:gochecknoglobals // Immutable manifest; not runtime state.
	"org/service.go:createWithSlug",
	"invite/send.go:Execute",
	"invite/accept.go:Execute",
	"user/onboard.go:acceptInvite",
	"project/service.go:createInUnitOfWork",
	"role/service.go:Create",
	"spreadsheet/service.go:Register",
	"spreadsheet/provision.go:create",
	"sheet/service.go:create",
	"apikey/service.go:saveMinted",
	"credential/service.go:UploadServiceAccount",
	"credential/connect.go:Complete",
	"webhook/service.go:Create",
}

type parsedFunc struct {
	key  string
	decl *ast.FuncDecl
}

// TestLimitsGuard_EveryCreateChecks scans internal/. SECURITY: every create path reaches a limit check, and every check follows a Lock in the same function or goes through limits.Guard, so two concurrent creates cannot both pass.
func TestLimitsGuard_EveryCreateChecks(t *testing.T) {
	fset := token.NewFileSet()
	byPkg := map[string]map[string][]*ast.FuncDecl{}
	var funcs []parsedFunc
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("..", path)
		if d.IsDir() && (rel == "limits" || rel == "testutil") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		pkg := filepath.ToSlash(filepath.Dir(rel))
		if byPkg[pkg] == nil {
			byPkg[pkg] = map[string][]*ast.FuncDecl{}
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			byPkg[pkg][fn.Name.Name] = append(byPkg[pkg][fn.Name.Name], fn)
			funcs = append(funcs, parsedFunc{key: filepath.ToSlash(rel) + ":" + fn.Name.Name, decl: fn})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	checks, used := 0, map[string]bool{}
	for _, f := range funcs {
		checkAt, lockAt := callPositions(f.decl.Body)
		if checkAt == token.NoPos {
			continue
		}
		checks++
		if _, ok := limitReadOnlyChecks[f.key]; ok {
			used[f.key] = true
			continue
		}
		if lockAt == token.NoPos || lockAt > checkAt {
			t.Errorf("%s: %s checks a limit without a Lock before it; the check races a concurrent create", fset.Position(checkAt), f.key)
		}
	}
	if checks == 0 {
		t.Fatal("no limit check found; the guard would pass vacuously")
	}
	for key := range limitReadOnlyChecks {
		if !used[key] {
			t.Errorf("limitReadOnlyChecks lists %q but it checks no limit any more; remove the entry", key)
		}
	}

	index := map[string]*ast.FuncDecl{}
	for _, f := range funcs {
		index[f.key] = f.decl
	}
	for _, key := range limitedCreates {
		fn, ok := index[key]
		if !ok {
			t.Errorf("limitedCreates lists %q, which no longer exists; point it at the create path", key)
			continue
		}
		pkg := filepath.ToSlash(filepath.Dir(strings.SplitN(key, ":", 2)[0]))
		if !reachesLimit(fn, byPkg[pkg]) {
			t.Errorf("%s persists a counted row but reaches no limit check (limits.Guard or a Lock then Check)", key)
		}
	}
}

func reachesLimit(start *ast.FuncDecl, pkg map[string][]*ast.FuncDecl) bool {
	seen := map[*ast.FuncDecl]bool{}
	queue := []*ast.FuncDecl{start}
	for len(queue) > 0 {
		fn := queue[0]
		queue = queue[1:]
		if seen[fn] {
			continue
		}
		seen[fn] = true
		found := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if pkgIdent, ok := x.X.(*ast.Ident); ok && pkgIdent.Name == "limits" && x.Sel.Name == "Guard" {
					found = true
				}
				queue = append(queue, pkg[x.Sel.Name]...)
			case *ast.Ident:
				queue = append(queue, pkg[x.Name]...)
			}
			return !found
		})
		if found {
			return true
		}
		if checkAt, lockAt := callPositions(fn.Body); checkAt != token.NoPos && lockAt != token.NoPos && lockAt < checkAt {
			return true
		}
	}
	return false
}

func callPositions(body *ast.BlockStmt) (checkAt, lockAt token.Pos) { //nolint:nonamedreturns // two positions of one type read cleaner named
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch {
		case sel.Sel.Name == "Check" && len(call.Args) >= 2 && isLimitsKey(call.Args[1]):
			if checkAt == token.NoPos {
				checkAt = call.Pos()
			}
		case sel.Sel.Name == "Lock" && lockAt == token.NoPos:
			lockAt = call.Pos()
		}
		return true
	})
	return checkAt, lockAt
}

func isLimitsKey(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "limits"
}
