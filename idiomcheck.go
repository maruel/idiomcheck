// Copyright 2026 Marc-Antoine Ruel. All Rights Reserved. Use of this
// source code is governed by the Apache v2 license that can be found in the
// LICENSE file.

// Analyzer: rule list, testhelper, testdefer, testsleep, testslog, methodtest, consttype checks

// Package idiomcheck reports Go code that breaks mandatory Go idioms:
//
//   - testhelper: a call to Helper from package testing, since its stack
//     capture slows tests. A standalone call carries a fix deleting it.
//   - boolset: a map[K]bool variable, field, parameter or result whose every
//     stored value is the constant true; it is a set and must be a
//     map[K]struct{}.
//   - testdefer: a defer statement in a _test.go file directly in a test
//     body, or in a helper taking a testing parameter when it releases
//     something shared with the test; t.Cleanup also waits for parallel
//     subtests. A deferred recover handler is accepted, as is an unlock of a
//     mutex that the same function locks.
//   - testsleep: a time.Sleep call in a _test.go file outside the function
//     literal passed to synctest.Test.
//   - methodtest: a top-level TestFooBar or BenchmarkFooBar where Foo is a
//     type with method Bar, which belongs in TestFoo as t.Run("Bar", ...).
//   - consttype: a const declaration written with a type conversion on the
//     right-hand side (const Foo = Bar("foo")) instead of an explicit type on
//     the left-hand side (const Foo Bar = "foo").
//   - testslog: a slog.Default call in a _test.go file outside Example
//     functions and TestMain; route test logs through t.Output() instead.
//   - testgoroutine: a Fatal, FailNow or Skip call, direct or through a
//     helper, on a testing value captured by code that runs on another
//     goroutine, such as a WaitGroup.Go function or an HTTP handler; there it
//     exits only that goroutine and the test hangs.
//   - testfile: a test file not named foo_test.go in package foo, or
//     foo_external_test.go in package foo_test, after an existing foo.go; a
//     file whose tests cannot move, such as a build-constrained one, is
//     accepted.
//
// Each diagnostic message starts with its rule name, which is also its
// category.
package idiomcheck

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/edge"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"
)

// Analyzer reports every idiomcheck rule.
var Analyzer = &analysis.Analyzer{
	Name:     "idiomcheck",
	Doc:      "reports t.Helper calls, map[K]bool sets, defer, unbubbled time.Sleep and slog.Default in tests, top-level tests of a method, conversion-typed consts, t.Fatal off the test goroutine, and test files without a source file",
	URL:      "https://github.com/maruel/idiomcheck",
	Requires: []*analysis.Analyzer{inspect.Analyzer, testGoroutineAnalyzer},
	Run:      run,
}

// Rule names prefix each diagnostic message and set its category.
const (
	ruleBoolSet       = "boolset"
	ruleConstType     = "consttype"
	ruleMethodTest    = "methodtest"
	ruleTestDefer     = "testdefer"
	ruleTestFile      = "testfile"
	ruleTestGoroutine = "testgoroutine"
	ruleTestHelper    = "testhelper"
	ruleTestSleep     = "testsleep"
	ruleTestSlog      = "testslog"
)

// testPrefixes maps the testing type of a test function's parameter to the
// name prefix go test requires.
var testPrefixes = map[string]string{"B": "Benchmark", "F": "Fuzz", "T": "Test"}

// checker holds the state of one analysis pass.
type checker struct {
	pass *analysis.Pass
	// all are the cursors of every file; generated code still writes maps.
	all []inspector.Cursor
	// files are the cursors of the non-generated files, the ones reported on.
	files []inspector.Cursor
	// generated holds the generated files.
	generated map[*token.File]struct{}
}

// newChecker returns the checker of pass, its files sorted out.
func newChecker(pass *analysis.Pass) *checker {
	insp, _ := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	c := &checker{pass: pass, generated: map[*token.File]struct{}{}}
	for cur := range insp.Root().Children() {
		f, ok := cur.Node().(*ast.File)
		if !ok {
			continue
		}
		c.all = append(c.all, cur)
		if ast.IsGenerated(f) {
			c.generated[pass.Fset.File(f.Pos())] = struct{}{}
		} else {
			c.files = append(c.files, cur)
		}
	}
	return c
}

// report emits a diagnostic for rule over node.
func (c *checker) report(rule string, node ast.Node, msg string, fixes ...analysis.SuggestedFix) {
	c.reportAt(rule, node.Pos(), node.End(), msg, fixes...)
}

// reportAt emits a diagnostic for rule over [pos, end).
func (c *checker) reportAt(rule string, pos, end token.Pos, msg string, fixes ...analysis.SuggestedFix) {
	c.pass.Report(diagnostic(rule, pos, end, msg, fixes...))
}

// diagnostic returns the diagnostic for rule over [pos, end).
func diagnostic(rule string, pos, end token.Pos, msg string, fixes ...analysis.SuggestedFix) analysis.Diagnostic {
	return analysis.Diagnostic{
		Pos:            pos,
		End:            end,
		Category:       rule,
		Message:        rule + ": " + msg,
		SuggestedFixes: fixes,
	}
}

// isGenerated reports whether pos is in a generated file.
func (c *checker) isGenerated(pos token.Pos) bool {
	_, ok := c.generated[c.pass.Fset.File(pos)]
	return ok
}

// hasTestFiles reports whether the pass includes a _test.go file.
func (c *checker) hasTestFiles() bool {
	return slices.ContainsFunc(c.all, c.isTestFile)
}

// isTestFile reports whether the file at cur is a _test.go file.
func (c *checker) isTestFile(cur inspector.Cursor) bool {
	return strings.HasSuffix(c.pass.Fset.File(cur.Node().Pos()).Name(), "_test.go")
}

// callee returns the function or method called by call, or nil for a
// builtin, a conversion or a dynamic call through a function value.
func (c *checker) callee(call *ast.CallExpr) *types.Func {
	fn, _ := typeutil.Callee(c.pass.TypesInfo, call).(*types.Func)
	return fn
}

// isFunc reports whether fn is the package-level function or method name of
// the package with import path pkg.
func isFunc(fn *types.Func, pkg, name string) bool {
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == pkg && fn.Name() == name
}

// constAssignable reports whether a constant expression of type arg can be
// assigned directly to a const of type target without a conversion.
func constAssignable(arg, target types.Type) bool {
	if arg == nil || target == nil {
		return false
	}
	ab, ok := arg.(*types.Basic)
	if !ok || ab.Info()&types.IsUntyped == 0 {
		return types.AssignableTo(arg, target)
	}
	tb, ok := target.Underlying().(*types.Basic)
	if !ok {
		return false
	}
	ti := tb.Info()
	switch ab.Kind() {
	case types.UntypedBool:
		return ti&types.IsBoolean != 0
	case types.UntypedString:
		return ti&types.IsString != 0
	case types.UntypedInt, types.UntypedRune:
		return ti&(types.IsInteger|types.IsFloat|types.IsComplex) != 0
	case types.UntypedFloat:
		return ti&(types.IsFloat|types.IsComplex) != 0
	case types.UntypedComplex:
		return ti&types.IsComplex != 0
	default:
		return false
	}
}

// testingParam returns the name of the testing type t is: "T", "B" or "F"
// for a pointer to it, or "TB" for the interface.
func testingParam(t types.Type) string {
	t = types.Unalias(t)
	ptr, isPtr := t.(*types.Pointer)
	if isPtr {
		t = types.Unalias(ptr.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "testing" {
		return ""
	}
	switch name := named.Obj().Name(); name {
	case "T", "B", "F":
		if isPtr {
			return name
		}
	case "TB":
		if !isPtr {
			return name
		}
	}
	return ""
}

// testFuncKind returns "Test", "Benchmark" or "Fuzz" when decl is a top-level
// function that go test runs, along with the suffix after that prefix.
func (c *checker) testFuncKind(decl *ast.FuncDecl) (kind, suffix string) {
	if decl.Recv != nil || decl.Type.TypeParams != nil {
		return "", ""
	}
	fn, ok := c.pass.TypesInfo.Defs[decl.Name].(*types.Func)
	if !ok {
		return "", ""
	}
	sig := fn.Signature()
	if sig.Params().Len() != 1 || sig.Results().Len() != 0 {
		return "", ""
	}
	prefix, ok := testPrefixes[testingParam(sig.Params().At(0).Type())]
	if !ok {
		return "", ""
	}
	rest, ok := strings.CutPrefix(decl.Name.Name, prefix)
	// go test requires the suffix not to start with a lower case letter.
	if r, _ := utf8.DecodeRuneInString(rest); !ok || (rest != "" && unicode.IsLower(r)) {
		return "", ""
	}
	return prefix, rest
}

// checkTestHelper reports calls to Helper from package testing, the method
// of testing.TB, *testing.T, *testing.B and *testing.F.
func (c *checker) checkTestHelper() {
	for _, file := range c.files {
		var src []byte
		for cur := range file.Preorder((*ast.CallExpr)(nil)) {
			call, _ := cur.Node().(*ast.CallExpr)
			if fn := c.callee(call); !isFunc(fn, "testing", "Helper") {
				continue
			}
			var fixes []analysis.SuggestedFix
			if cur.ParentEdgeKind() == edge.ExprStmt_X && c.removable(call) {
				if src == nil {
					src, _ = c.pass.ReadFile(c.pass.Fset.File(call.Pos()).Name())
				}
				if del, ok := c.deleteLine(src, cur.Parent().Node()); ok {
					fixes = []analysis.SuggestedFix{{Message: "Delete the Helper call", TextEdits: []analysis.TextEdit{del}}}
				}
			}
			c.report(ruleTestHelper, call, "delete the Helper call; its stack capture slows tests", fixes...)
		}
	}
}

// removable reports whether deleting call leaves every local variable it
// names used elsewhere, so the deletion compiles.
func (c *checker) removable(call *ast.CallExpr) bool {
	ok := true
	ast.Inspect(call, func(n ast.Node) bool {
		id, isID := n.(*ast.Ident)
		if !isID {
			return ok
		}
		v, isVar := c.pass.TypesInfo.Uses[id].(*types.Var)
		if isVar && v.Kind() == types.LocalVar && c.uses(v) < 2 {
			ok = false
		}
		return ok
	})
	return ok
}

// uses counts the references to v in the package.
func (c *checker) uses(v *types.Var) int {
	n := 0
	for _, obj := range c.pass.TypesInfo.Uses {
		if obj == v {
			n++
		}
	}
	return n
}

// deleteLine returns the edit deleting the line holding stmt, when it holds
// nothing else but an optional trailing line comment.
func (c *checker) deleteLine(src []byte, stmt ast.Node) (analysis.TextEdit, bool) {
	tf := c.pass.Fset.File(stmt.Pos())
	line := tf.Line(stmt.Pos())
	if src == nil || tf.Line(stmt.End()) != line {
		return analysis.TextEdit{}, false
	}
	start := tf.LineStart(line)
	end := tf.Pos(tf.Size())
	if line < tf.LineCount() {
		end = tf.LineStart(line + 1)
	}
	before := strings.TrimSpace(string(src[tf.Offset(start):tf.Offset(stmt.Pos())]))
	after := strings.TrimSpace(string(src[tf.Offset(stmt.End()):tf.Offset(end)]))
	if before != "" || (after != "" && !strings.HasPrefix(after, "//")) {
		return analysis.TextEdit{}, false
	}
	return analysis.TextEdit{Pos: start, End: end}, true
}

// checkTestBodies reports defer statements in test functions and time.Sleep calls
// outside synctest bubbles, both in _test.go files only.
func (c *checker) checkTestBodies() {
	for _, file := range c.files {
		if !c.isTestFile(file) {
			continue
		}
		for cur := range file.Preorder((*ast.DeferStmt)(nil), (*ast.CallExpr)(nil)) {
			switch n := cur.Node().(type) {
			case *ast.DeferStmt:
				t, fn, ok := c.testFunc(cur)
				if ok && !c.recovers(n.Call) && !c.releasesOwnLocks(fn, n.Call) && (c.isTestBody(fn) || !c.helperOwned(fn, n.Call)) {
					c.report(ruleTestDefer, n, "replace defer with "+t+".Cleanup in a function taking a testing parameter; Cleanup also waits for parallel subtests")
				}
			case *ast.CallExpr:
				// TODO: testsleep only reports time.Sleep, but a test that
				// paces or polls on the real clock with time.Ticker,
				// time.NewTicker, time.Tick, time.After, time.NewTimer or
				// time.AfterFunc also waits in real time. A first scan found
				// about 205 such calls in _test.go files of the owner's
				// consumers (gomode 38, mddb 41, caic 126), mostly select
				// timeout guards: `case <-time.After(5 * time.Second):
				// t.Fatal(...)` only bounds a hang and costs nothing when the
				// awaited event arrives first, so reporting every call would be
				// noisy. Pacing waits every time: a ticker or a time.After in a
				// loop that rechecks a condition, or a timer whose expiry is
				// the awaited event. Follow-up: report a channel from these
				// functions when it is received in a loop body or is the only
				// case of its select, outside a synctest bubble, and accept a
				// select where it guards another case. Measure the hits on the
				// consumers before enabling it.
				if isFunc(c.callee(n), "time", "Sleep") && !c.inBubble(cur) {
					c.report(ruleTestSleep, n, "time.Sleep in a test waits on the real clock; synchronize explicitly or sleep inside synctest.Test")
				}
				if isFunc(c.callee(n), "log/slog", "Default") && !c.inExampleOrMain(cur) {
					c.report(ruleTestSlog, n, "slog.Default in a test writes to process stderr; route test logs through t.Output() instead")
				}
			}
		}
	}
}

// testFunc reports whether the innermost function enclosing cur takes a
// testing.TB, *testing.T, *testing.B or *testing.F parameter, and returns the
// name of the first such parameter and that function. That covers test,
// benchmark and fuzz functions, subtests, fuzz targets, synctest bubbles and
// test helpers. A receiver does not count, nor does a closure that only
// captures one: its scope ends before the test does.
func (c *checker) testFunc(cur inspector.Cursor) (string, inspector.Cursor, bool) {
	for fc := range cur.Enclosing((*ast.FuncDecl)(nil), (*ast.FuncLit)(nil)) {
		for _, field := range funcType(fc).Params.List {
			if testingParam(c.pass.TypesInfo.TypeOf(field.Type)) == "" {
				continue
			}
			if len(field.Names) != 0 && field.Names[0].Name != "_" {
				return field.Names[0].Name, fc, true
			}
			return "t", fc, true
		}
		return "", fc, false
	}
	return "", cur, false
}

// isTestBody reports whether the function at fn is a Test, Benchmark or Fuzz
// function, or a function literal passed to a function of package testing or
// testing/synctest: a subtest, a fuzz target or a bubble.
func (c *checker) isTestBody(fn inspector.Cursor) bool {
	switch n := fn.Node().(type) {
	case *ast.FuncDecl:
		kind, _ := c.testFuncKind(n)
		return kind != ""
	case *ast.FuncLit:
		if fn.ParentEdgeKind() != edge.CallExpr_Args {
			return false
		}
		call, _ := fn.Parent().Node().(*ast.CallExpr)
		callee := c.callee(call)
		if callee == nil || callee.Pkg() == nil {
			return false
		}
		p := callee.Pkg().Path()
		return p == "testing" || p == "testing/synctest"
	}
	return false
}

// helperOwned reports whether the operand of the deferred call in the helper
// at fn is owned by the helper. A deferred function literal releases the
// operands of the outermost calls in its body, outside nested literals, and
// its arguments.
func (c *checker) helperOwned(fn inspector.Cursor, call *ast.CallExpr) bool {
	o := ownership{c: c, body: funcBody(fn), deferred: call}
	lit, ok := call.Fun.(*ast.FuncLit)
	if !ok {
		return o.callOwned(call)
	}
	owned := o.callOwned(call)
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			// A call in the arguments or receiver of another computes a
			// value and releases nothing.
			owned = owned && o.callOwned(n)
			return false
		}
		return owned
	})
	return owned
}

// releasesOwnLocks reports whether the deferred call unlocks mutexes that the
// function at fn locks: it is such an unlock, or a function literal whose
// outermost calls, outside nested literals, all are.
func (c *checker) releasesOwnLocks(fn inspector.Cursor, call *ast.CallExpr) bool {
	lit, ok := call.Fun.(*ast.FuncLit)
	if !ok {
		return c.unlocksOwnLock(fn, call)
	}
	calls := 0
	owned := true
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			calls++
			owned = owned && c.unlocksOwnLock(fn, n)
			return false
		}
		return owned
	})
	return owned && calls != 0
}

// unlocksOwnLock reports whether call is X.Unlock() or X.RUnlock() from
// package sync, and the function at fn, outside its function literals, calls
// the matching X.Lock() or X.RLock() before it.
func (c *checker) unlocksOwnLock(fn inspector.Cursor, call *ast.CallExpr) bool {
	unlock := c.callee(call)
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if unlock == nil || !ok || unlock.Pkg() == nil || unlock.Pkg().Path() != "sync" {
		return false
	}
	lock, ok := map[string]string{"RUnlock": "RLock", "Unlock": "Lock"}[unlock.Name()]
	if !ok {
		return false
	}
	recv := types.ExprString(sel.X)
	found := false
	ast.Inspect(funcBody(fn), func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			s, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr)
			if ok && n.Pos() < call.Pos() && isFunc(c.callee(n), "sync", lock) && types.ExprString(s.X) == recv {
				found = true
			}
		}
		return !found
	})
	return found
}

// checkTestFiles reports the test files without a source file.
func (c *checker) checkTestFiles() {
	for _, cur := range c.files {
		if !c.isTestFile(cur) {
			continue
		}
		file, _ := cur.Node().(*ast.File)
		path := c.pass.Fset.File(file.Pos()).Name()
		f := testFile{file: file, path: path, stem: strings.TrimSuffix(path, "_test.go")}
		if d, ok := f.diagnostic(); ok {
			c.pass.Report(d)
		}
	}
}

// recovers reports whether call is a function literal calling the builtin
// recover, a panic handler that only a deferred call can be.
func (c *checker) recovers(call *ast.CallExpr) bool {
	lit, ok := call.Fun.(*ast.FuncLit)
	if !ok {
		return false
	}
	found := false
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok {
				if b, ok := c.pass.TypesInfo.Uses[id].(*types.Builtin); ok && b.Name() == "recover" {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// inBubble reports whether cur is lexically inside a function literal passed
// to synctest.Test, where time is virtual.
func (c *checker) inBubble(cur inspector.Cursor) bool {
	for fc := range cur.Enclosing((*ast.FuncLit)(nil)) {
		if fc.ParentEdgeKind() != edge.CallExpr_Args {
			continue
		}
		call, _ := fc.Parent().Node().(*ast.CallExpr)
		if isFunc(c.callee(call), "testing/synctest", "Test") {
			return true
		}
	}
	return false
}

// inExampleOrMain reports whether cur is inside a top-level Example function
// or TestMain, neither of which receives a testing.TB.
func (*checker) inExampleOrMain(cur inspector.Cursor) bool {
	for fc := range cur.Enclosing((*ast.FuncDecl)(nil)) {
		decl, _ := fc.Node().(*ast.FuncDecl)
		if decl.Recv != nil {
			continue
		}
		if decl.Name.Name == "TestMain" || strings.HasPrefix(decl.Name.Name, "Example") {
			return true
		}
	}
	return false
}

// checkMethodTests reports top-level TestFooBar and BenchmarkFooBar functions
// whose name splits unambiguously into a type Foo of the package and one of
// its declared methods Bar, optionally followed by a variant.
//
// TODO: a test named after a type and a behavior that is not a method, such as
// TestRouterRecordsMetrics for a Router without a RecordsMetrics method, is not
// reported, so one type's tests can spread over several top-level functions.
// Report TestFooX when Foo is a package type with methods and no split of X
// names a method or a package-level declaration, asking to fold it into TestFoo
// as a subtest. Measure the findings on consumer repositories first: the rule
// may flag scenario tests that are better left alone.
func (c *checker) checkMethodTests() {
	idx := c.indexMethods()
	for _, file := range c.files {
		if !c.isTestFile(file) {
			continue
		}
		for cur := range file.Children() {
			decl, ok := cur.Node().(*ast.FuncDecl)
			if !ok {
				continue
			}
			kind, suffix := c.testFuncKind(decl)
			if kind != "Test" && kind != "Benchmark" {
				continue
			}
			m, ok := idx.lookup(suffix)
			if !ok {
				continue
			}
			sub := "t.Run"
			if kind == "Benchmark" {
				sub = "b.Run"
			}
			c.report(ruleMethodTest, decl.Name, fmt.Sprintf("%s tests method %s.%s; move it into %s%s as %s(%q, ...)",
				decl.Name.Name, m.typ, m.method, kind, upperFirst(m.typ), sub, upperFirst(m.method)))
		}
	}
}

// checkConstType reports const declarations written with a redundant type
// conversion on the right-hand side instead of an explicit type on the
// left-hand side.
func (c *checker) checkConstType() {
	for _, file := range c.files {
		var src []byte
		for cur := range file.Preorder((*ast.GenDecl)(nil)) {
			decl, _ := cur.Node().(*ast.GenDecl)
			if decl.Tok != token.CONST {
				continue
			}
			for _, raw := range decl.Specs {
				spec, ok := raw.(*ast.ValueSpec)
				if !ok || spec.Type != nil || len(spec.Names) != 1 || len(spec.Values) != 1 {
					continue
				}
				call, ok := ast.Unparen(spec.Values[0]).(*ast.CallExpr)
				if !ok || len(call.Args) != 1 {
					continue
				}
				funTV := c.pass.TypesInfo.Types[call.Fun]
				if !funTV.IsType() {
					continue
				}
				argTV := c.pass.TypesInfo.Types[call.Args[0]]
				if argTV.Value == nil || !constAssignable(argTV.Type, funTV.Type) {
					continue
				}
				if src == nil {
					src, _ = c.pass.ReadFile(c.pass.Fset.File(spec.Pos()).Name())
				}
				tf := c.pass.Fset.File(spec.Pos())
				typeExpr := types.ExprString(call.Fun)
				var fixes []analysis.SuggestedFix
				if src != nil {
					funText := string(src[tf.Offset(call.Fun.Pos()):tf.Offset(call.Fun.End())])
					argText := string(src[tf.Offset(call.Args[0].Pos()):tf.Offset(call.Args[0].End())])
					typeExpr = funText
					fixes = []analysis.SuggestedFix{{
						Message: "Move the constant type to the left-hand side",
						TextEdits: []analysis.TextEdit{
							{Pos: spec.Names[0].End(), End: spec.Names[0].End(), NewText: []byte(" " + funText)},
							{Pos: spec.Values[0].Pos(), End: spec.Values[0].End(), NewText: []byte(argText)},
						},
					}}
				}
				c.report(ruleConstType, spec, fmt.Sprintf("declare %s with an explicit type on the left-hand side (%s %s = ...)",
					spec.Names[0].Name, spec.Names[0].Name, typeExpr), fixes...)
			}
		}
	}
}

// indexMethods indexes the declared methods of the named non-interface types
// of the package under test, along with its function and type names. For an
// external test package, the package under test is the import it is named
// after.
func (c *checker) indexMethods() methodIndex {
	idx := methodIndex{methods: map[string][]typeMethod{}, names: map[string]struct{}{}}
	scopes := []*types.Scope{c.pass.Pkg.Scope()}
	if base, ok := strings.CutSuffix(c.pass.Pkg.Path(), "_test"); ok {
		for _, imp := range c.pass.Pkg.Imports() {
			if imp.Path() == base {
				scopes = append(scopes, imp.Scope())
			}
		}
	}
	for _, scope := range scopes {
		for _, name := range scope.Names() {
			obj := scope.Lookup(name)
			switch obj.(type) {
			case *types.Func, *types.TypeName:
				idx.names[upperFirst(name)] = struct{}{}
			}
			tn, ok := obj.(*types.TypeName)
			if !ok || tn.IsAlias() {
				continue
			}
			named, ok := tn.Type().(*types.Named)
			if !ok || types.IsInterface(named) {
				continue
			}
			for m := range named.Methods() {
				tm := typeMethod{typ: name, method: m.Name()}
				key := upperFirst(name) + upperFirst(m.Name())
				idx.methods[key] = append(idx.methods[key], tm)
				key = upperFirst(name) + "_" + upperFirst(m.Name())
				idx.methods[key] = append(idx.methods[key], tm)
			}
		}
	}
	return idx
}

// funcType returns the type of the function declaration or literal at fn.
func funcType(fn inspector.Cursor) *ast.FuncType {
	if d, ok := fn.Node().(*ast.FuncDecl); ok {
		return d.Type
	}
	lit, _ := fn.Node().(*ast.FuncLit)
	return lit.Type
}

// funcBody returns the body of the function declaration or literal at fn.
func funcBody(fn inspector.Cursor) *ast.BlockStmt {
	if d, ok := fn.Node().(*ast.FuncDecl); ok {
		return d.Body
	}
	lit, _ := fn.Node().(*ast.FuncLit)
	return lit.Body
}

// upperFirst upper cases the first letter of s, the form a test name gives
// an unexported identifier.
func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

func run(pass *analysis.Pass) (any, error) {
	c := newChecker(pass)
	c.checkTestHelper()
	newBoolSets(c).check()
	c.checkTestBodies()
	c.checkMethodTests()
	c.checkConstType()
	c.checkTestFiles()
	diags, _ := pass.ResultOf[testGoroutineAnalyzer].([]analysis.Diagnostic)
	for _, d := range diags {
		pass.Report(d)
	}
	return nil, nil //nolint:nilnil // The analyzer produces no facts or result.
}

// typeMethod names a declared method and its type.
type typeMethod struct{ typ, method string }

// methodIndex maps test name suffixes to the methods they name.
type methodIndex struct {
	// methods maps TypeMethod and Type_Method to their methods.
	methods map[string][]typeMethod
	// names holds the package-level function and type names, which own the
	// test of the same name.
	names map[string]struct{}
}

// lookup returns the method that a test name suffix names unambiguously. The
// suffix is TypeMethod or Type_Method with the first letter of each name
// upper cased, optionally followed by an underscore and a variant name. A
// candidate that is also the name of a package-level function or type is
// that declaration's test instead, and more than one candidate method is
// ambiguous. Only when no such split names a method does
// [methodIndex.lookupVariant] try a variant that starts with an upper-case
// letter.
func (idx methodIndex) lookup(suffix string) (typeMethod, bool) {
	var found []typeMethod
	for i := range len(suffix) + 1 {
		if i != len(suffix) && suffix[i] != '_' {
			continue
		}
		key := suffix[:i]
		if _, ok := idx.names[key]; ok {
			continue
		}
		found = append(found, idx.methods[key]...)
	}
	if len(found) == 0 {
		found = idx.lookupVariant(suffix)
	}
	if len(found) != 1 {
		return typeMethod{}, false
	}
	return found[0], true
}

// lookupVariant returns the methods named by the longest TypeMethod or
// Type_Method prefix of suffix that an upper-case letter follows, so that
// method SyncRecords wins over method Sync in TestTypeSyncRecordsVariant. It
// returns nil when a package-level function or type whose name is longer than
// the type's ends at a word boundary of suffix: TestFooBarBaz then tests
// FooBar, not method Foo.Bar.
func (idx methodIndex) lookupVariant(suffix string) []typeMethod {
	var found []typeMethod
	for i := 1; i < len(suffix); i++ {
		if r, _ := utf8.DecodeRuneInString(suffix[i:]); unicode.IsUpper(r) && len(idx.methods[suffix[:i]]) != 0 {
			found = idx.methods[suffix[:i]]
		}
	}
	if len(found) != 1 {
		return found
	}
	for i := len(upperFirst(found[0].typ)) + 1; i <= len(suffix); i++ {
		r, _ := utf8.DecodeRuneInString(suffix[i:])
		if i != len(suffix) && r != '_' && !unicode.IsUpper(r) {
			continue
		}
		if _, ok := idx.names[suffix[:i]]; ok {
			return nil
		}
	}
	return found
}

// ownership decides whether a deferred call in a helper releases only what
// the helper owns.
type ownership struct {
	c *checker
	// body is the body of the helper.
	body *ast.BlockStmt
	// deferred is the deferred call; its function literal declares locals.
	deferred *ast.CallExpr
}

// callOwned reports whether the operand of call is owned. The operand of a
// method call is its receiver expression, where a testing handle releases
// nothing. That of a function or builtin call is the called expression and
// the arguments, where a testing handle is shared.
func (o ownership) callOwned(call *ast.CallExpr) bool {
	info := o.c.pass.TypesInfo
	if tv := info.Types[call.Fun]; tv.IsType() {
		return true
	}
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if s, ok := info.Selections[sel]; ok && s.Kind() == types.MethodVal {
			return o.owned(sel.X, false)
		}
	}
	if _, ok := call.Fun.(*ast.FuncLit); !ok && !o.owned(call.Fun, true) {
		return false
	}
	for _, arg := range call.Args {
		if !o.owned(arg, true) {
			return false
		}
	}
	return true
}

// owned reports whether every variable e names, fields and nested function
// literals aside, is a local of the helper body or of the deferred function
// literal. A testing handle counts only when handles is set. A parameter, a
// receiver, a named result, a captured variable or a package variable is
// shared with the test.
func (o ownership) owned(e ast.Node, handles bool) bool {
	owned := true
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.Ident:
			v, ok := o.c.pass.TypesInfo.Uses[n].(*types.Var)
			if !ok || v.Kind() == types.FieldVar || (!handles && testingParam(v.Type()) != "") {
				return owned
			}
			if v.Pos() >= o.deferred.Pos() && v.Pos() < o.deferred.End() {
				return owned
			}
			owned = v.Kind() == types.LocalVar && v.Pos() >= o.body.Pos() && v.Pos() < o.body.End()
		}
		return owned
	})
	return owned
}
