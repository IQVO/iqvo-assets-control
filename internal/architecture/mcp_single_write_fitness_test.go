package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"testing"
)

// ADR 0007 gives the MCP surface exactly ONE write, request_snapshot_refresh. These sensors narrow
// the read-only agent sensor to that one write and prove they go red on a second:
//   - agentWriteVerbAllowances holds exactly one selector, and the surface's sources select it once;
//   - a second write selector (another write use case, or the allowed verb on another receiver) is a
//     violation of the template sensor;
//   - cmd/mcp opens exactly one read-write pool (postgres.NewPool), and that pool feeds the import
//     queue only: every repository a read uses is over the READ ONLY pool.

const theOneWrite = "d.Refresh.RequestImportInitiatedBy"

func TestTheMCPSurfaceAllowsExactlyOneWrite(t *testing.T) {
	if len(agentWriteVerbAllowances) != 1 {
		t.Fatalf("agentWriteVerbAllowances = %v, want exactly %s (ADR 0007)", agentWriteVerbAllowances, theOneWrite)
	}
	if _, ok := agentWriteVerbAllowances[theOneWrite]; !ok {
		t.Fatalf("the one allowed write is %s, got %v", theOneWrite, agentWriteVerbAllowances)
	}
	uses := 0
	for _, s := range agentSurfaces {
		for _, dir := range []string{s.adapterDir, s.cmdDir} {
			for _, path := range agentSourcesUnder(t, dir) {
				uses += selectorUses(t, path, theOneWrite)
			}
		}
	}
	if uses != 1 {
		t.Fatalf("%s is selected %d times in the MCP surface, want exactly once (refresh.go)", theOneWrite, uses)
	}
}

func selectorUses(t *testing.T, path, expr string) int {
	t.Helper()
	src, err := os.ReadFile(path) //nolint:gosec // a source file of this repository
	if err != nil {
		t.Fatal(err)
	}
	f, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	ast.Inspect(f, func(node ast.Node) bool {
		if sel, ok := node.(*ast.SelectorExpr); ok && exprString(sel) == expr {
			n++
		}
		return true
	})
	return n
}

func exprString(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return exprString(x.X) + "." + x.Sel.Name
	}
	return ""
}

// A second write is red: another write use case beside the allowed one, or the allowed verb called on
// a value other than the Refresh seam.
func TestASecondMCPWriteGoesRed(t *testing.T) {
	head := "package mcp\n\nimport \"context\"\n\ntype Deps struct{ Refresh interface{ RequestImportInitiatedBy(context.Context) } }\n\n"
	ok := head + "func (d Deps) refresh(ctx context.Context) { d.Refresh.RequestImportInitiatedBy(ctx) }\n"
	got, err := agentSourceViolations(agentSurfaces[0], "refresh.go", ok)
	if err != nil || len(got) != 0 {
		t.Fatalf("the one write is refused: %v %v", got, err)
	}
	for name, src := range map[string]string{
		"a second write use case":       ok + "func (d Deps) more(ctx context.Context, svc interface{ PushBundle(context.Context) }) { svc.PushBundle(ctx) }\n",
		"the write on another receiver": ok + "func (d Deps) more(ctx context.Context, r interface{ RequestImportInitiatedBy(context.Context) }) { r.RequestImportInitiatedBy(ctx) }\n",
		"the unattributed request":      ok + "func (d Deps) more(ctx context.Context, r interface{ RequestImport(context.Context) }) { r.RequestImport(ctx) }\n",
	} {
		got, err := agentSourceViolations(agentSurfaces[0], "refresh.go", src)
		if err != nil || len(got) != 1 {
			t.Fatalf("%s: want exactly one violation, got %v %v", name, got, err)
		}
	}
}

// rwPoolViolations: the sources open postgres.NewPool exactly once, and the variable it is bound to
// is used only as the argument of postgres.NewImportQueue (and closed).
func rwPoolViolations(files map[string]string) []string {
	var opened int
	var out []string
	for name, src := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
		if err != nil {
			return []string{name + ": " + err.Error()}
		}
		for _, pool := range poolsOpened(f) {
			opened++
			out = append(out, poolMisuses(f, name, pool)...)
		}
	}
	if opened != 1 {
		out = append(out, "postgres.NewPool is called "+strconv.Itoa(opened)+" times in cmd/mcp, want exactly once (the import queue's pool)")
	}
	return out
}

// poolsOpened are the identifiers bound to a postgres.NewPool call.
func poolsOpened(f *ast.File) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 {
			return true
		}
		if call, ok := as.Rhs[0].(*ast.CallExpr); ok && exprString(call.Fun) == "postgres.NewPool" {
			if id, ok := as.Lhs[0].(*ast.Ident); ok {
				out = append(out, id.Name)
			}
		}
		return true
	})
	return out
}

// poolMisuses reports every use of pool other than postgres.NewImportQueue(pool) and pool.Close.
func poolMisuses(f *ast.File, name, pool string) []string {
	allowed := allowedPoolUses(f, pool)
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == pool && !allowed[id] {
			out = append(out, name+": the read-write pool "+pool+" is used outside postgres.NewImportQueue (every other statement of cmd/mcp is READ ONLY)")
		}
		return true
	})
	return out
}

// allowedPoolUses are the identifiers of pool's allowed uses: the import queue's argument, the
// receiver of Close, and the assignments that bind it.
func allowedPoolUses(f *ast.File, pool string) map[*ast.Ident]bool {
	allowed := map[*ast.Ident]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		for _, id := range allowedIdents(n, pool) {
			allowed[id] = true
		}
		return true
	})
	return allowed
}

func allowedIdents(n ast.Node, pool string) []*ast.Ident {
	var out []*ast.Ident
	switch x := n.(type) {
	case *ast.CallExpr:
		if id, ok := soleArg(x); ok && exprString(x.Fun) == "postgres.NewImportQueue" {
			out = append(out, id)
		}
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok && id.Name == pool && x.Sel.Name == "Close" {
			out = append(out, id)
		}
	case *ast.AssignStmt:
		for _, l := range x.Lhs {
			if id, ok := l.(*ast.Ident); ok {
				out = append(out, id)
			}
		}
	}
	return out
}

func soleArg(call *ast.CallExpr) (*ast.Ident, bool) {
	if len(call.Args) != 1 {
		return nil, false
	}
	id, ok := call.Args[0].(*ast.Ident)
	return id, ok
}

func cmdMCPSources(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, path := range agentSourcesUnder(t, agentSurfaces[0].cmdDir) {
		src, err := os.ReadFile(path) //nolint:gosec // a source file of this repository
		if err != nil {
			t.Fatal(err)
		}
		files[path] = string(src)
	}
	return files
}

func TestTheReadWritePoolFeedsOnlyTheImportQueue(t *testing.T) {
	for _, v := range rwPoolViolations(cmdMCPSources(t)) {
		t.Error(v)
	}
}

func TestTheReadWritePoolSensorBites(t *testing.T) {
	head := "package main\n\nfunc f() {\n\tpool, _ := postgres.NewPool(ctx, url)\n"
	good := head + "\tq := postgres.NewImportQueue(pool)\n\tdefer pool.Close()\n\t_ = q\n}\n"
	if got := rwPoolViolations(map[string]string{"a.go": good}); len(got) != 0 {
		t.Fatalf("the compliant wiring is refused: %v", got)
	}
	for name, src := range map[string]string{
		"the pool feeds a repository": head + "\trepo := postgres.NewSnapshots(pool)\n\t_ = repo\n}\n",
		"a second read-write pool":    good + "func g() {\n\tother, _ := postgres.NewPool(ctx, url)\n\t_ = postgres.NewImportQueue(other)\n}\n",
		"no read-write pool":          "package main\n\nfunc f() {}\n",
	} {
		if got := rwPoolViolations(map[string]string{"a.go": src}); len(got) == 0 {
			t.Fatalf("%s: the sensor passed", name)
		}
	}
}
