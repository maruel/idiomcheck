// Copyright 2026 Marc-Antoine Ruel. All Rights Reserved. Use of this
// source code is governed by the Apache v2 license that can be found in the
// LICENSE file.

// Rule testgoroutine: FailNow and SkipNow calls off the test goroutine.

package idiomcheck

import (
	"fmt"
	"go/ast"
	"go/types"
	"reflect"
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/edge"
	"golang.org/x/tools/go/ast/inspector"
)

// testGoroutineAnalyzer computes the testgoroutine diagnostics of a package.
// It is separate from [Analyzer] because facts make a driver run the analyzer
// on every dependency: only this rule needs them, so only it pays for that.
// Drivers report the diagnostics of the requested analyzers only, so its
// result carries them to [Analyzer].
var testGoroutineAnalyzer = &analysis.Analyzer{
	Name:       "idiomcheck_testgoroutine",
	Doc:        "finds FailNow and SkipNow calls, direct or through helpers, that run off the test goroutine",
	URL:        "https://github.com/maruel/idiomcheck",
	Requires:   []*analysis.Analyzer{inspect.Analyzer},
	FactTypes:  []analysis.Fact{new(fatalFact), new(asyncFact), new(serveFact)},
	ResultType: reflect.TypeFor[[]analysis.Diagnostic](),
	Run:        runTestGoroutine,
}

// fatalFact marks a fatal helper: a function that calls a fatal method on a
// testing parameter, or passes it to another fatal helper, on the goroutine
// it runs on.
type fatalFact struct {
	// Params are the indices of those parameters.
	Params []int
}

// AFact implements [analysis.Fact].
func (*fatalFact) AFact() {}

func (f *fatalFact) String() string { return fmt.Sprintf("fatal%v", f.Params) }

func (f *fatalFact) params() []int { return f.Params }

// asyncFact marks a function that runs function-typed parameters on another
// goroutine: it calls them in a goroutine or an HTTP handler, or passes them
// to another such function.
type asyncFact struct {
	// Params are the indices of those parameters.
	Params []int
}

// AFact implements [analysis.Fact].
func (*asyncFact) AFact() {}

func (f *asyncFact) String() string { return fmt.Sprintf("async%v", f.Params) }

func (f *asyncFact) params() []int { return f.Params }

// serveFact marks a function that serves HTTP handler parameters on the
// calling goroutine: it calls their ServeHTTP method or calls them, or passes
// them to another such function, a middleware or a mux it serves.
type serveFact struct {
	// Params are the indices of those parameters.
	Params []int
}

// AFact implements [analysis.Fact].
func (*serveFact) AFact() {}

func (f *serveFact) String() string { return fmt.Sprintf("serve%v", f.Params) }

func (f *serveFact) params() []int { return f.Params }

// paramsFact is a fact listing parameter indices.
type paramsFact interface {
	analysis.Fact
	params() []int
}

// fatalMethods are the methods of package testing that end the calling
// goroutine with runtime.Goexit. Off the test goroutine, that leaves the
// test running until it times out.
var fatalMethods = []string{"FailNow", "Fatal", "Fatalf", "Skip", "SkipNow", "Skipf"}

// testGoroutines finds fatal calls in async regions.
//
// An async region is code that runs on another goroutine than the one
// creating it: the call of a go statement, and the body of a function
// literal that runs elsewhere. A literal runs elsewhere when it is the
// function or an argument of a go statement, an argument for an asyncFact
// parameter, or a value converted to http.HandlerFunc. A literal bound once
// to a local variable counts through the variable's uses. The standard
// library and golang.org/x/sync get their facts like any package:
// sync.WaitGroup.Go, errgroup.Group.Go and TryGo, testing.T.Run,
// testing.B.RunParallel and http.ServeMux.HandleFunc are inferred.
//
// A handler is not async when its value is served on the goroutine that
// creates it: see [testGoroutines.served]. A literal passed to a testing
// Cleanup method runs on the test goroutine.
//
// A testing value in a region is captured when it is declared outside the
// region, or is a parameter of a go statement's literal, whose arguments come
// from the launching goroutine. A variable declared in the region, like the t
// of t.Run or synctest.Test, holds its own testing value.
type testGoroutines struct {
	c *checker
	// fatal, async and serve hold the facts of the package's functions.
	fatal map[*types.Func][]int
	async map[*types.Func][]int
	serve map[*types.Func][]int
	// uses maps each variable to the cursors of its uses.
	uses map[*types.Var][]inspector.Cursor
	// lits maps the variables defined as a function literal to it.
	lits map[*types.Var]*ast.FuncLit
	// asyncLits holds the literals that run on another goroutine, mapped to
	// whether a go statement launches them with arguments from the launching
	// goroutine.
	asyncLits map[*ast.FuncLit]bool
	// decls are the package's function declarations with a body.
	decls []funcDecl
	// diags are the diagnostics found.
	diags []analysis.Diagnostic
}

// collect indexes the function declarations, the variable uses and the
// variables defined as a function literal.
func (g *testGoroutines) collect() {
	info := g.c.pass.TypesInfo
	for _, file := range g.c.all {
		for cur := range file.Preorder((*ast.FuncDecl)(nil), (*ast.AssignStmt)(nil), (*ast.ValueSpec)(nil), (*ast.Ident)(nil)) {
			switch n := cur.Node().(type) {
			case *ast.Ident:
				if v, ok := info.Uses[n].(*types.Var); ok {
					g.uses[v] = append(g.uses[v], cur)
				}
			case *ast.FuncDecl:
				fn, ok := info.Defs[n.Name].(*types.Func)
				if !ok || n.Body == nil {
					continue
				}
				d := funcDecl{fn: fn, cur: cur, params: map[*types.Var]int{}}
				params := fn.Signature().Params()
				for i := range params.Len() {
					d.params[params.At(i)] = i
				}
				g.decls = append(g.decls, d)
			case *ast.AssignStmt:
				if len(n.Lhs) == len(n.Rhs) {
					for i, lhs := range n.Lhs {
						if id, ok := lhs.(*ast.Ident); ok {
							g.bind(info.Defs[id], n.Rhs[i])
						}
					}
				}
			case *ast.ValueSpec:
				if len(n.Names) == len(n.Values) {
					for i, id := range n.Names {
						g.bind(info.Defs[id], n.Values[i])
					}
				}
			}
		}
	}
}

// bind records obj as defined by e when e is a function literal.
func (g *testGoroutines) bind(obj types.Object, e ast.Expr) {
	v, ok := obj.(*types.Var)
	if lit, isLit := ast.Unparen(e).(*ast.FuncLit); ok && isLit {
		g.lits[v] = lit
	}
}

// markAsyncLits records the function literals that run on another goroutine
// under the current facts.
func (g *testGoroutines) markAsyncLits() {
	info := g.c.pass.TypesInfo
	for _, file := range g.c.all {
		for cur := range file.Preorder((*ast.FuncLit)(nil), (*ast.Ident)(nil)) {
			lit, ok := cur.Node().(*ast.FuncLit)
			if !ok {
				id, _ := cur.Node().(*ast.Ident)
				v, isVar := info.Uses[id].(*types.Var)
				if lit, ok = g.lits[v]; !isVar || !ok {
					continue
				}
			}
			if launched, ok := g.asyncUse(cur); ok {
				g.asyncLits[lit] = g.asyncLits[lit] || launched
			}
		}
	}
}

// inferServe returns the sorted indices of the handler parameters of d that
// it serves on the calling goroutine.
func (g *testGoroutines) inferServe(d funcDecl) []int {
	var out []int
	for v, i := range d.params {
		if isHandler(v.Type()) && g.isServedVar(v) {
			out = append(out, i)
		}
	}
	return compact(out)
}

// inferAsync returns the sorted indices of the function-typed parameters of d,
// a variadic one of functions included, that run on another goroutine: called
// in an async region, or used where a function literal would be one.
func (g *testGoroutines) inferAsync(d funcDecl) []int {
	var out []int
	for v, i := range d.params {
		t := v.Type()
		if s, ok := t.(*types.Slice); ok && d.fn.Signature().Variadic() && i == len(d.params)-1 {
			t = s.Elem()
		}
		if _, ok := t.Underlying().(*types.Signature); !ok {
			continue
		}
		for _, cur := range g.uses[v] {
			_, async := g.asyncUse(cur)
			if !async && cur.ParentEdgeKind() == edge.CallExpr_Fun {
				_, kind := g.runs(cur.Parent())
				async = kind >= runAsync
			}
			if async {
				out = append(out, i)
				break
			}
		}
	}
	return compact(out)
}

// inferFatal returns the sorted indices of the testing parameters of d that
// receive a fatal call, directly or through a fatal helper, on the goroutine
// calling d: outside its async regions and Cleanup literals.
func (g *testGoroutines) inferFatal(d funcDecl) []int {
	var out []int
	for v, i := range d.params {
		if testingParam(v.Type()) == "" {
			continue
		}
		for _, cur := range g.uses[v] {
			if call, ok := g.fatalUse(cur); ok {
				if _, kind := g.runs(call); kind == runHere {
					out = append(out, i)
					break
				}
			}
		}
	}
	return compact(out)
}

// fatalUse returns the call when the expression at cur is the receiver of a
// fatal method call or the argument of a fatal helper for a fatal parameter.
func (g *testGoroutines) fatalUse(cur inspector.Cursor) (inspector.Cursor, bool) {
	cur = cur.UnparenEnclosing()
	switch k, i := cur.ParentEdge(); k {
	case edge.SelectorExpr_X:
		sel := cur.Parent()
		if sel.ParentEdgeKind() != edge.CallExpr_Fun {
			return inspector.Cursor{}, false
		}
		call := sel.Parent()
		n, _ := call.Node().(*ast.CallExpr)
		_, name := g.fatalMethod(n)
		return call, name != ""
	case edge.CallExpr_Args:
		call := cur.Parent()
		n, _ := call.Node().(*ast.CallExpr)
		return call, slices.Contains(g.fatalParams(n), i)
	default:
		return inspector.Cursor{}, false
	}
}

// asyncUse reports whether the function value at cur runs on another
// goroutine, and whether a go statement launches it, which passes its
// arguments from the launching goroutine.
func (g *testGoroutines) asyncUse(cur inspector.Cursor) (launched, async bool) {
	info := g.c.pass.TypesInfo
	cur = cur.UnparenEnclosing()
	var target types.Type
	switch k, i := cur.ParentEdge(); k {
	case edge.CallExpr_Fun:
		if cur.Parent().ParentEdgeKind() == edge.GoStmt_Call {
			return true, true
		}
	case edge.CallExpr_Args:
		call, _ := cur.Parent().Node().(*ast.CallExpr)
		if tv := info.Types[call.Fun]; tv.IsType() {
			return false, isHTTP(tv.Type, "HandlerFunc") && !g.isServed(cur.Parent())
		}
		if cur.Parent().ParentEdgeKind() == edge.GoStmt_Call {
			return false, true
		}
		if slices.Contains(g.asyncParams(call), i) {
			// A mux served on this goroutine runs its handlers here.
			e, _ := cur.Node().(ast.Expr)
			return false, !isHandler(info.TypeOf(e)) || !g.isServed(cur)
		}
		target = paramType(info.TypeOf(call.Fun), call, i)
	case edge.AssignStmt_Rhs:
		if a, _ := cur.Parent().Node().(*ast.AssignStmt); len(a.Lhs) == len(a.Rhs) {
			target = info.TypeOf(a.Lhs[i])
		}
	case edge.ValueSpec_Values:
		if s, _ := cur.Parent().Node().(*ast.ValueSpec); s.Type != nil {
			target = info.TypeOf(s.Type)
		}
	case edge.KeyValueExpr_Value:
		kv, _ := cur.Parent().Node().(*ast.KeyValueExpr)
		if id, ok := kv.Key.(*ast.Ident); ok {
			if v, ok := info.Uses[id].(*types.Var); ok && v.Kind() == types.FieldVar {
				target = v.Type()
			}
		}
	case edge.ReturnStmt_Results:
		for fn := range cur.Parent().Enclosing((*ast.FuncDecl)(nil), (*ast.FuncLit)(nil)) {
			if sig := g.signature(fn); sig != nil && sig.Results().Len() > i {
				target = sig.Results().At(i).Type()
			}
			break
		}
	default:
	}
	return false, target != nil && isHTTP(target, "HandlerFunc") && !g.isServed(cur)
}

// isServed reports whether the handler value at cur is served on the
// goroutine evaluating it; see [testGoroutines.served].
func (g *testGoroutines) isServed(cur inspector.Cursor) bool {
	return g.served(cur, map[*types.Var]struct{}{})
}

// isServedVar reports whether the handler variable v is served on the
// goroutine of the function declaring it; see [testGoroutines.served].
func (g *testGoroutines) isServedVar(v *types.Var) bool {
	return g.servedVar(v, map[*types.Var]struct{}{})
}

// served reports whether the handler value at cur is served on the goroutine
// evaluating it, seen holding the variables already followed. The value is
// served when its ServeHTTP method is called or it is called, outside a go
// statement, or when it is passed for a serveFact parameter. It flows into a
// field selection's operand, a conversion, a call returning a handler such as
// a middleware, a composite literal, its address, the variable it is
// assigned to, and the value variable of a range over it; a handler passed to
// a method, such as ServeMux.HandleFunc, flows into the receiver's variable.
// A variable is served when one of its uses is, in the function declaring it:
// a use in a function literal may run elsewhere. Anything else, such as
// httptest.NewServer or a return, serves it on another goroutine.
func (g *testGoroutines) served(cur inspector.Cursor, seen map[*types.Var]struct{}) bool {
	info := g.c.pass.TypesInfo
	cur = cur.UnparenEnclosing()
	p := cur.Parent()
	switch k, i := cur.ParentEdge(); k {
	case edge.SelectorExpr_X:
		sel, _ := p.Node().(*ast.SelectorExpr)
		s, ok := info.Selections[sel]
		switch {
		case !ok:
		case s.Kind() == types.FieldVal:
			return g.served(p, seen)
		case s.Kind() == types.MethodVal && s.Obj().Name() == "ServeHTTP":
			return p.ParentEdgeKind() == edge.CallExpr_Fun && p.Parent().ParentEdgeKind() != edge.GoStmt_Call
		}
	case edge.CallExpr_Fun:
		return p.ParentEdgeKind() != edge.GoStmt_Call
	case edge.CallExpr_Args:
		call, _ := p.Node().(*ast.CallExpr)
		if tv := info.Types[call.Fun]; tv.IsType() {
			return g.served(p, seen)
		}
		if fn := g.staticCallee(call); fn != nil && slices.Contains(g.params(fn, g.serve, new(serveFact)), i) {
			return true
		}
		if isHandler(info.TypeOf(call)) {
			return g.served(p, seen)
		}
		if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
			if s, ok := info.Selections[sel]; ok && s.Kind() == types.MethodVal {
				if v := rootVar(info, sel.X); v != nil {
					return g.servedVar(v, seen)
				}
			}
		}
	case edge.KeyValueExpr_Value:
		if p.ParentEdgeKind() == edge.CompositeLit_Elts {
			return g.served(p.Parent(), seen)
		}
	case edge.CompositeLit_Elts:
		return g.served(p, seen)
	case edge.UnaryExpr_X:
		return g.served(p, seen)
	case edge.AssignStmt_Rhs:
		if a, _ := p.Node().(*ast.AssignStmt); len(a.Lhs) == len(a.Rhs) {
			if v := rootVar(info, a.Lhs[i]); v != nil {
				return g.servedVar(v, seen)
			}
			if id, ok := a.Lhs[i].(*ast.Ident); ok {
				if v, ok := info.Defs[id].(*types.Var); ok {
					return g.servedVar(v, seen)
				}
			}
		}
	case edge.RangeStmt_X:
		r, _ := p.Node().(*ast.RangeStmt)
		if id, ok := r.Value.(*ast.Ident); ok {
			if v, ok := info.Defs[id].(*types.Var); ok {
				return g.servedVar(v, seen)
			}
		}
	case edge.ValueSpec_Values:
		if s, _ := p.Node().(*ast.ValueSpec); len(s.Names) == len(s.Values) {
			if v, ok := info.Defs[s.Names[i]].(*types.Var); ok {
				return g.servedVar(v, seen)
			}
		}
	default:
	}
	return false
}

// servedVar reports whether a use of v in the function declaring it serves
// it; see [testGoroutines.served].
func (g *testGoroutines) servedVar(v *types.Var, seen map[*types.Var]struct{}) bool {
	if _, ok := seen[v]; ok {
		return false
	}
	seen[v] = struct{}{}
	for _, cur := range g.uses[v] {
		for fn := range cur.Enclosing((*ast.FuncDecl)(nil), (*ast.FuncLit)(nil)) {
			if n := fn.Node(); v.Pos() >= n.Pos() && v.Pos() < n.End() && g.served(cur, seen) {
				return true
			}
			break
		}
	}
	return false
}

// signature returns the signature of the function declaration or literal at
// fn, or nil.
func (g *testGoroutines) signature(fn inspector.Cursor) *types.Signature {
	info := g.c.pass.TypesInfo
	var t types.Type
	if d, ok := fn.Node().(*ast.FuncDecl); ok {
		if obj := info.Defs[d.Name]; obj != nil {
			t = obj.Type()
		}
	} else {
		lit, _ := fn.Node().(*ast.FuncLit)
		t = info.TypeOf(lit)
	}
	sig, _ := t.(*types.Signature)
	return sig
}

// runKind tells where code runs relative to the function holding it.
type runKind int

const (
	// runHere is on the goroutine calling the function.
	runHere runKind = iota
	// runCleanup is in a literal passed to a testing Cleanup method, which
	// runs on the test goroutine.
	runCleanup
	// runAsync is on another goroutine.
	runAsync
	// runLaunched is on a goroutine that a go statement launches with
	// arguments from the launching goroutine.
	runLaunched
)

// runs returns where the call at cur, or code within it, runs: the innermost
// async region or Cleanup literal holding it, and its kind. The region of a
// go statement's call is the go statement; that of a literal's body is the
// literal.
func (g *testGoroutines) runs(cur inspector.Cursor) (inspector.Cursor, runKind) {
	child := cur
	for p := cur.Parent(); p.Node() != nil; child, p = p, p.Parent() {
		switch n := p.Node().(type) {
		case *ast.FuncLit:
			if p.ParentEdgeKind() == edge.CallExpr_Args {
				call, _ := p.Parent().Node().(*ast.CallExpr)
				if isFunc(g.c.callee(call), "testing", "Cleanup") {
					return p, runCleanup
				}
			}
			if launched, ok := g.asyncLits[n]; ok {
				if launched {
					return p, runLaunched
				}
				return p, runAsync
			}
		case *ast.GoStmt:
			// The arguments are evaluated on the launching goroutine.
			if child == cur {
				return p, runLaunched
			}
		case *ast.FuncDecl:
			return inspector.Cursor{}, runHere
		}
	}
	return inspector.Cursor{}, runHere
}

// captured reports whether the testing value v, used in the region at root,
// comes from outside it.
func captured(v *types.Var, root inspector.Cursor, kind runKind) bool {
	n := root.Node()
	if v.Pos() < n.Pos() || v.Pos() >= n.End() {
		return true
	}
	lit, ok := n.(*ast.FuncLit)
	return kind == runLaunched && ok && v.Pos() >= lit.Type.Params.Pos() && v.Pos() < lit.Type.Params.End()
}

// check reports the fatal calls on captured testing values in async regions
// of the non-generated files.
func (g *testGoroutines) check() {
	for _, file := range g.c.files {
		for cur := range file.Preorder((*ast.CallExpr)(nil)) {
			call, _ := cur.Node().(*ast.CallExpr)
			root, kind := g.runs(cur)
			if kind < runAsync {
				continue
			}
			if recv, name := g.fatalMethod(call); name != "" {
				v := rootVar(g.c.pass.TypesInfo, recv)
				if v != nil && captured(v, root, kind) && !g.vetReports(cur, recv) {
					x := types.ExprString(recv)
					g.report(call, fmt.Sprintf("%s.%s off the test goroutine exits only this goroutine and leaves the test hanging; report with %s.Error and return", x, name, x))
				}
				continue
			}
			for _, i := range g.fatalParams(call) {
				v := rootVar(g.c.pass.TypesInfo, call.Args[i])
				if v != nil && captured(v, root, kind) && !g.vetReportsGo(cur) {
					g.report(call, fmt.Sprintf("%s calls FailNow on %s off the test goroutine, which exits only this goroutine and leaves the test hanging; report with %s.Error and return",
						types.ExprString(call.Fun), types.ExprString(call.Args[i]), types.ExprString(call.Args[i])))
					break
				}
			}
		}
	}
}

// report records a diagnostic over call.
func (g *testGoroutines) report(call *ast.CallExpr, msg string) {
	g.diags = append(g.diags, diagnostic(ruleTestGoroutine, call.Pos(), call.End(), msg))
}

// vetReports reports whether go vet's testinggoroutine reports the fatal
// method call at cur on recv, so this rule leaves it alone: it is in the literal or
// the call of a go statement, with no t.Run literal in between, in a function
// declaration taking a *testing.T or *testing.B as spelled in the source.
func (g *testGoroutines) vetReports(cur inspector.Cursor, recv ast.Expr) bool {
	if _, ok := ast.Unparen(recv).(*ast.Ident); !ok {
		return false
	}
	child := cur
	for p := cur.Parent(); p.Node() != nil; child, p = p, p.Parent() {
		switch n := p.Node().(type) {
		case *ast.FuncLit:
			if p.ParentEdgeKind() == edge.CallExpr_Args && p.ParentEdgeIndex() == 1 {
				run, _ := p.Parent().Node().(*ast.CallExpr)
				if isFunc(g.c.callee(run), "testing", "Run") {
					return false
				}
			}
			if g.asyncLits[n] {
				return vetTestFunc(p)
			}
		case *ast.GoStmt:
			if child == cur {
				return vetTestFunc(p)
			}
		case *ast.FuncDecl:
			return false
		}
	}
	return false
}

// vetReportsGo reports whether go vet's testinggoroutine reports the fatal
// helper call at cur: it is the call of a go statement in a function
// declaration taking a *testing.T or *testing.B as spelled in the source, to
// a function of the package that calls a fatal method on a variable.
func (g *testGoroutines) vetReportsGo(cur inspector.Cursor) bool {
	if cur.ParentEdgeKind() != edge.GoStmt_Call || !vetTestFunc(cur) {
		return false
	}
	call, _ := cur.Node().(*ast.CallExpr)
	fn := g.c.callee(call)
	for _, d := range g.decls {
		if d.fn != fn {
			continue
		}
		for c := range d.cur.Preorder((*ast.CallExpr)(nil)) {
			call, _ := c.Node().(*ast.CallExpr)
			if recv, name := g.fatalMethod(call); name != "" {
				if _, ok := ast.Unparen(recv).(*ast.Ident); ok {
					return true
				}
			}
		}
	}
	return false
}

// vetTestFunc reports whether go vet's testinggoroutine inspects the code at
// cur: no function declaration encloses it, or the enclosing one has a
// parameter spelled *testing.T or *testing.B.
func vetTestFunc(cur inspector.Cursor) bool {
	for fc := range cur.Enclosing((*ast.FuncDecl)(nil)) {
		decl, _ := fc.Node().(*ast.FuncDecl)
		for _, field := range decl.Type.Params.List {
			star, ok := field.Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			sel, ok := star.X.(*ast.SelectorExpr)
			if !ok {
				continue
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "testing" && (sel.Sel.Name == "T" || sel.Sel.Name == "B") {
				return true
			}
		}
		return false
	}
	// vet visits every go statement outside function declarations, such as in
	// a package variable's function literal.
	return true
}

// fatalMethod returns the receiver and name of call when it calls a fatal
// method of package testing, or "" otherwise.
func (g *testGoroutines) fatalMethod(call *ast.CallExpr) (recv ast.Expr, name string) {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil, ""
	}
	s, ok := g.c.pass.TypesInfo.Selections[sel]
	if !ok || s.Kind() != types.MethodVal {
		return nil, ""
	}
	fn, _ := s.Obj().(*types.Func)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "testing" || !slices.Contains(fatalMethods, fn.Name()) {
		return nil, ""
	}
	return sel.X, fn.Name()
}

// fatalParams returns the argument indices of call that its callee's
// fatalFact marks.
func (g *testGoroutines) fatalParams(call *ast.CallExpr) []int {
	fn := g.staticCallee(call)
	if fn == nil {
		return nil
	}
	p := g.params(fn, g.fatal, new(fatalFact))
	// A variadic parameter never has a testing type.
	return slices.DeleteFunc(slices.Clone(p), func(i int) bool { return i >= len(call.Args) })
}

// asyncParams returns the argument indices of call that its callee's
// asyncFact marks, the arguments of a variadic parameter included.
func (g *testGoroutines) asyncParams(call *ast.CallExpr) []int {
	fn := g.staticCallee(call)
	if fn == nil {
		return nil
	}
	p := g.params(fn, g.async, new(asyncFact))
	if sig := fn.Signature(); sig.Variadic() && !call.Ellipsis.IsValid() && slices.Contains(p, sig.Params().Len()-1) {
		for i := sig.Params().Len(); i < len(call.Args); i++ {
			p = append(slices.Clip(p), i)
		}
	}
	return p
}

// staticCallee returns the generic origin of the function or method call
// calls, or nil for a dynamic call or a method expression, whose arguments
// are shifted by the receiver.
func (g *testGoroutines) staticCallee(call *ast.CallExpr) *types.Func {
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if s, ok := g.c.pass.TypesInfo.Selections[sel]; ok && s.Kind() == types.MethodExpr {
			return nil
		}
	}
	fn := g.c.callee(call)
	if fn == nil {
		return nil
	}
	return fn.Origin()
}

// params returns the parameter indices that fn's fact of the type of f
// marks: from local for a function of the package, else from the imported
// fact.
func (g *testGoroutines) params(fn *types.Func, local map[*types.Func][]int, f paramsFact) []int {
	if fn.Pkg() == g.c.pass.Pkg {
		return local[fn]
	}
	if g.c.pass.ImportObjectFact(fn, f) {
		return f.params()
	}
	return nil
}

// funcDecl is a function declaration with a body.
type funcDecl struct {
	fn  *types.Func
	cur inspector.Cursor
	// params maps each parameter to its index.
	params map[*types.Var]int
}

func runTestGoroutine(pass *analysis.Pass) (any, error) {
	g := &testGoroutines{
		c:         newChecker(pass),
		fatal:     map[*types.Func][]int{},
		async:     map[*types.Func][]int{},
		serve:     map[*types.Func][]int{},
		uses:      map[*types.Var][]inspector.Cursor{},
		lits:      map[*types.Var]*ast.FuncLit{},
		asyncLits: map[*ast.FuncLit]bool{},
	}
	g.collect()
	// Facts feed each other through the package's own functions; iterate to
	// a fixed point. Serve facts depend on nothing else, async regions on
	// serve facts, and fatal facts on async regions.
	for changed := true; changed; {
		changed = false
		for _, d := range g.decls {
			if p := g.inferServe(d); !slices.Equal(p, g.serve[d.fn]) {
				g.serve[d.fn] = p
				changed = true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		g.markAsyncLits()
		for _, d := range g.decls {
			if p := g.inferAsync(d); !slices.Equal(p, g.async[d.fn]) {
				g.async[d.fn] = p
				changed = true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, d := range g.decls {
			if p := g.inferFatal(d); !slices.Equal(p, g.fatal[d.fn]) {
				g.fatal[d.fn] = p
				changed = true
			}
		}
	}
	for _, d := range g.decls {
		if p := g.serve[d.fn]; len(p) != 0 {
			pass.ExportObjectFact(d.fn, &serveFact{Params: p})
		}
		if p := g.async[d.fn]; len(p) != 0 {
			pass.ExportObjectFact(d.fn, &asyncFact{Params: p})
		}
		if p := g.fatal[d.fn]; len(p) != 0 {
			pass.ExportObjectFact(d.fn, &fatalFact{Params: p})
		}
	}
	if slices.ContainsFunc(pass.Pkg.Imports(), func(p *types.Package) bool { return p.Path() == "testing" }) {
		g.check()
	}
	return g.diags, nil
}

// rootVar returns the variable at the root of a chain of field selections,
// dereferences and index expressions, or nil.
func rootVar(info *types.Info, e ast.Expr) *types.Var {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			v, _ := info.Uses[x].(*types.Var)
			return v
		case *ast.SelectorExpr:
			s, ok := info.Selections[x]
			if !ok {
				// A qualified identifier.
				v, _ := info.Uses[x.Sel].(*types.Var)
				return v
			}
			if s.Kind() != types.FieldVal {
				return nil
			}
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		default:
			return nil
		}
	}
}

// paramType returns the type of the parameter receiving argument i of call
// to a function of type fun, or nil.
func paramType(fun types.Type, call *ast.CallExpr, i int) types.Type {
	sig, ok := fun.Underlying().(*types.Signature)
	if !ok {
		return nil
	}
	n := sig.Params().Len()
	if !sig.Variadic() || i < n-1 {
		if i < n {
			return sig.Params().At(i).Type()
		}
		return nil
	}
	if call.Ellipsis.IsValid() {
		return nil
	}
	s, _ := sig.Params().At(n - 1).Type().(*types.Slice)
	return s.Elem()
}

// isHandler reports whether t is an HTTP handler: it has a ServeHTTP method,
// or is a function taking an http.ResponseWriter and an *http.Request.
func isHandler(t types.Type) bool {
	if t == nil {
		return false
	}
	if types.NewMethodSet(t).Lookup(nil, "ServeHTTP") != nil || types.NewMethodSet(types.NewPointer(t)).Lookup(nil, "ServeHTTP") != nil {
		return true
	}
	sig, ok := t.Underlying().(*types.Signature)
	if !ok || sig.Params().Len() != 2 {
		return false
	}
	req, ok := sig.Params().At(1).Type().(*types.Pointer)
	return ok && isHTTP(sig.Params().At(0).Type(), "ResponseWriter") && isHTTP(req.Elem(), "Request")
}

// isHTTP reports whether t is the named type name of package net/http.
func isHTTP(t types.Type, name string) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "net/http" && n.Obj().Name() == name
}

// compact sorts p and removes duplicates.
func compact(p []int) []int {
	slices.Sort(p)
	return slices.Compact(p)
}
