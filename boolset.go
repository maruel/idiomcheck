// Copyright 2026 Marc-Antoine Ruel. All Rights Reserved. Use of this
// source code is governed by the Apache v2 license that can be found in the
// LICENSE file.

// Rule boolset: map[K]bool variables whose every stored value is true.

package idiomcheck

import (
	"cmp"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"

	"golang.org/x/tools/go/ast/edge"
	"golang.org/x/tools/go/ast/inspector"
)

// boolSets finds the map[K]bool sets of a package.
//
// A node is a variable, struct field, parameter or result of type map[K]bool
// declared in the package. Nodes that a map value flows between, through an
// assignment, a call argument, a return or a struct literal, form one class.
// A class is a set when it stores at least one value, every store is the
// constant true, and every writer is visible: no value flows from or to an
// expression the analysis does not follow. Exported variables, fields and
// exported function parameters and results have writers in other packages, so
// they are never sets. Named map types, maps nested in other types and maps
// behind pointers are not followed, which only misses sets.
type boolSets struct {
	c *checker
	// parent is the union-find forest of the nodes.
	parent map[*types.Var]*types.Var
	// stores counts the true stores of each class root.
	stores map[*types.Var]int
	// tainted holds the class roots that are not sets.
	tainted map[*types.Var]struct{}
	// local holds the parameters and results of the unexported functions and
	// methods declared in the package, whose callers are all visible.
	local map[*types.Var]*types.Func
	// decls holds the nodes declared in the analyzed files.
	decls map[*types.Var]struct{}
	// dynamic holds the names of interface methods called in the package.
	dynamic map[string]struct{}
	// hiddenTests is set when in-package _test.go files exist that the pass
	// does not include; they can write every node but locals.
	hiddenTests bool
}

func newBoolSets(c *checker) *boolSets {
	return &boolSets{
		c:       c,
		parent:  map[*types.Var]*types.Var{},
		stores:  map[*types.Var]int{},
		tainted: map[*types.Var]struct{}{},
		local:   map[*types.Var]*types.Func{},
		decls:   map[*types.Var]struct{}{},
		dynamic: map[string]struct{}{},
	}
}

// check reports each set class once, at its earliest declaration outside
// generated files. Writers in generated files count.
func (b *boolSets) check() {
	b.hiddenTests = b.testsHidden()
	b.collectLocal()
	for _, file := range b.c.all {
		for cur := range file.Preorder((*ast.Ident)(nil), (*ast.CallExpr)(nil), (*ast.CompositeLit)(nil), (*ast.ReturnStmt)(nil)) {
			switch n := cur.Node().(type) {
			case *ast.Ident:
				b.visitIdent(cur, n)
			case *ast.CallExpr:
				b.visitCall(cur, n)
			case *ast.CompositeLit:
				b.visitStructLit(n)
			case *ast.ReturnStmt:
				b.visitReturn(cur, n)
			}
		}
	}
	// A method callable through an interface has callers the analysis does
	// not see.
	for v, fn := range b.local {
		if _, ok := b.dynamic[fn.Name()]; ok && fn.Signature().Recv() != nil {
			b.taint(v)
		}
	}
	decls := slices.SortedFunc(maps.Keys(b.decls), func(x, y *types.Var) int { return cmp.Compare(x.Pos(), y.Pos()) })
	// A set is reported once, at its earliest declaration; the compiler then
	// leads to the other declarations its values flow through.
	reported := map[*types.Var]struct{}{}
	for _, v := range decls {
		if b.c.isGenerated(v.Pos()) {
			continue
		}
		r := b.find(v)
		if _, ok := b.tainted[r]; ok || b.stores[r] == 0 {
			continue
		}
		if _, ok := reported[r]; ok {
			continue
		}
		reported[r] = struct{}{}
		m, _ := v.Type().(*types.Map)
		key := types.TypeString(m.Key(), func(p *types.Package) string {
			if p == b.c.pass.Pkg {
				return ""
			}
			return p.Name()
		})
		name := v.Name()
		if name == "" || name == "_" {
			switch v.Kind() {
			case types.ParamVar:
				name = "parameter"
			case types.ResultVar:
				name = "result"
			default:
				name = "map"
			}
		}
		b.c.reportAt(ruleBoolSet, v.Pos(), token.NoPos,
			name+" only ever stores true: declare it map["+key+"]struct{}, or a slice for a small fixed set, instead of map["+key+"]bool")
	}
}

// testsHidden reports whether the package directory holds _test.go files of
// the package itself that the pass does not include. External test packages
// only reach exported nodes, which are tainted anyway. go/packages loads a
// package with in-package tests twice when tests are requested, and the
// variant with the test files sees every writer; golangci-lint with
// run.tests analyzes only that variant.
func (b *boolSets) testsHidden() bool {
	if len(b.c.all) == 0 || b.c.hasTestFiles() {
		return false
	}
	file := b.c.all[0]
	if len(b.c.files) != 0 {
		// Cgo output lives in the build cache and is generated.
		file = b.c.files[0]
	}
	dir := filepath.Dir(b.c.pass.Fset.File(file.Node().Pos()).Name())
	tests, _ := filepath.Glob(filepath.Join(dir, "*_test.go"))
	for _, path := range tests {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.PackageClauseOnly)
		if err == nil && f.Name.Name == b.c.pass.Pkg.Name() {
			return true
		}
	}
	return false
}

// collectLocal records the parameters and results of the unexported
// functions and methods declared in the package, and declares those of type
// map[K]bool.
func (b *boolSets) collectLocal() {
	for _, file := range b.c.all {
		f, _ := file.Node().(*ast.File)
		for _, d := range f.Decls {
			decl, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			fn, ok := b.c.pass.TypesInfo.Defs[decl.Name].(*types.Func)
			if !ok {
				continue
			}
			sig := fn.Signature()
			for _, tuple := range []*types.Tuple{sig.Params(), sig.Results()} {
				for v := range tuple.Variables() {
					if !ast.IsExported(fn.Name()) {
						b.local[v] = fn
					}
					if isBoolMap(v.Type()) {
						b.decls[v] = struct{}{}
					}
				}
			}
		}
	}
}

// visitCall records the interface methods called, applies the arguments that
// are neither variables nor calls to the parameters of the callee, and
// classifies the results of the call like references to them.
func (b *boolSets) visitCall(cur inspector.Cursor, call *ast.CallExpr) {
	fn := b.c.callee(call)
	if fn == nil {
		// A dynamic call: the results of its function type are never local,
		// so they taint the destinations.
		if tv := b.c.pass.TypesInfo.Types[call.Fun]; !tv.IsType() && !tv.IsBuiltin() {
			if sig, ok := tv.Type.Underlying().(*types.Signature); ok {
				b.results(cur, sig.Results())
			}
		}
		return
	}
	if r := recvType(fn); r != nil && types.IsInterface(r) {
		b.dynamic[fn.Name()] = struct{}{}
	}
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if s, ok := b.c.pass.TypesInfo.Selections[sel]; ok && s.Kind() == types.MethodExpr {
			// param does not follow method expressions.
			b.taintFunc(fn.Origin())
		}
	}
	for i, arg := range call.Args {
		if p := b.param(call, i); p != nil && b.tracked(p) {
			b.flowInto(p, arg)
		}
	}
	b.results(cur, fn.Origin().Signature().Results())
}

// results classifies the results res of the call at cur.
func (b *boolSets) results(cur inspector.Cursor, res *types.Tuple) {
	switch {
	case res.Len() == 1 && b.tracked(res.At(0)):
		b.classify(unparen(cur), res.At(0))
	case res.Len() > 1:
		b.tuple(unparen(cur), res)
	}
}

// tuple applies the results res of the multi-value call at node to the
// destinations of its values.
func (b *boolSets) tuple(node inspector.Cursor, res *types.Tuple) {
	var dst []*types.Var
	parent := node.Parent()
	switch node.ParentEdgeKind() {
	case edge.ExprStmt_X, edge.GoStmt_Call, edge.DeferStmt_Call:
		// The results are discarded.
		return
	case edge.AssignStmt_Rhs:
		as, _ := parent.Node().(*ast.AssignStmt)
		if len(as.Lhs) == res.Len() {
			for i, lhs := range as.Lhs {
				dst = append(dst, b.destination(lhs, res.At(i)))
			}
		}
	case edge.ValueSpec_Values:
		spec, _ := parent.Node().(*ast.ValueSpec)
		if len(spec.Names) == res.Len() {
			for i, name := range spec.Names {
				dst = append(dst, b.destination(name, res.At(i)))
			}
		}
	case edge.ReturnStmt_Results:
		if encl := b.enclosingResults(node); encl != nil && encl.Len() == res.Len() {
			dst = slices.Collect(encl.Variables())
		}
	case edge.CallExpr_Args:
		call, _ := parent.Node().(*ast.CallExpr)
		for i := range res.Len() {
			dst = append(dst, b.param(call, i))
		}
	default:
	}
	for i, v := range slices.Collect(res.Variables()) {
		var w *types.Var
		if i < len(dst) {
			w = dst[i]
		}
		b.join(v, w)
	}
}

// destination returns the node that assigning v to e writes: v itself for
// the blank identifier, which discards it, or nil when e is not a node.
func (b *boolSets) destination(e ast.Expr, v *types.Var) *types.Var {
	if id, ok := e.(*ast.Ident); ok && id.Name == "_" {
		return v
	}
	return b.target(e)
}

// visitStructLit applies the elements of a positional struct literal that
// are not variables to the fields they initialize.
func (b *boolSets) visitStructLit(lit *ast.CompositeLit) {
	st, ok := b.c.pass.TypesInfo.TypeOf(lit).Underlying().(*types.Struct)
	if !ok {
		return
	}
	for i, elt := range lit.Elts {
		if _, ok := elt.(*ast.KeyValueExpr); ok || i >= st.NumFields() {
			return
		}
		if f := st.Field(i).Origin(); b.tracked(f) {
			b.flowInto(f, elt)
		}
	}
}

// visitReturn applies the returned values that are not variables to the
// results of the enclosing function declaration.
func (b *boolSets) visitReturn(cur inspector.Cursor, ret *ast.ReturnStmt) {
	res := b.enclosingResults(cur)
	if res == nil || res.Len() != len(ret.Results) {
		return
	}
	for i, e := range ret.Results {
		if v := res.At(i); b.tracked(v) {
			b.flowInto(v, e)
		}
	}
}

// enclosingResults returns the results of the function declaration directly
// enclosing cur, or nil inside a function literal.
func (b *boolSets) enclosingResults(cur inspector.Cursor) *types.Tuple {
	for fc := range cur.Enclosing((*ast.FuncDecl)(nil), (*ast.FuncLit)(nil)) {
		decl, ok := fc.Node().(*ast.FuncDecl)
		if !ok {
			return nil
		}
		fn, ok := b.c.pass.TypesInfo.Defs[decl.Name].(*types.Func)
		if !ok {
			return nil
		}
		return fn.Signature().Results()
	}
	return nil
}

// visitIdent classifies one reference or declaration of a node, and taints
// the parameters of a local function used as a value.
func (b *boolSets) visitIdent(cur inspector.Cursor, id *ast.Ident) {
	info := b.c.pass.TypesInfo
	if fn, ok := info.Uses[id].(*types.Func); ok {
		if !isCalled(cur) {
			b.taintFunc(fn.Origin())
		}
		return
	}
	v, ok := info.Defs[id].(*types.Var)
	if ok {
		v = v.Origin()
		if !b.tracked(v) {
			return
		}
		b.decls[v] = struct{}{}
	} else if v, ok = info.Uses[id].(*types.Var); ok {
		v = v.Origin()
		if !b.tracked(v) {
			return
		}
	} else {
		return
	}
	b.find(v)
	node := cur
	if node.ParentEdgeKind() == edge.SelectorExpr_Sel {
		node = node.Parent()
	}
	b.classify(unparen(node), v)
}

// classify applies the context of node, an expression or declaration
// denoting v, to v's class.
func (b *boolSets) classify(node inspector.Cursor, v *types.Var) {
	parent := node.Parent()
	k, i := node.ParentEdge()
	switch k {
	case edge.Field_Names, edge.RangeStmt_X:
		// A declaration, or iteration that only reads.
	case edge.ExprStmt_X, edge.GoStmt_Call, edge.DeferStmt_Call:
		// A discarded call result.
	case edge.ValueSpec_Names:
		spec, _ := parent.Node().(*ast.ValueSpec)
		b.assigned(v, spec.Values, len(spec.Names), i)
	case edge.AssignStmt_Lhs:
		as, _ := parent.Node().(*ast.AssignStmt)
		if as.Tok != token.ASSIGN && as.Tok != token.DEFINE {
			b.taint(v)
			return
		}
		b.assigned(v, as.Rhs, len(as.Lhs), i)
	case edge.AssignStmt_Rhs:
		as, _ := parent.Node().(*ast.AssignStmt)
		if len(as.Lhs) != len(as.Rhs) {
			b.taint(v)
			return
		}
		b.link(v, b.destination(as.Lhs[i], v))
	case edge.ValueSpec_Values:
		spec, _ := parent.Node().(*ast.ValueSpec)
		if len(spec.Names) != len(spec.Values) {
			b.taint(v)
			return
		}
		b.link(v, b.destination(spec.Names[i], v))
	case edge.IndexExpr_X:
		b.indexed(parent, v)
	case edge.CallExpr_Args:
		b.argument(parent, i, v)
	case edge.ReturnStmt_Results:
		ret, _ := parent.Node().(*ast.ReturnStmt)
		res := b.enclosingResults(node)
		if res == nil || res.Len() != len(ret.Results) {
			b.taint(v)
			return
		}
		b.link(v, res.At(i))
	case edge.BinaryExpr_X, edge.BinaryExpr_Y:
		// Only comparison to nil compiles for a map.
	case edge.KeyValueExpr_Key:
		// A struct literal key naming field v.
		kv, _ := parent.Node().(*ast.KeyValueExpr)
		b.flowInto(v, kv.Value)
	case edge.KeyValueExpr_Value:
		kv, _ := parent.Node().(*ast.KeyValueExpr)
		b.link(v, b.structField(parent.Parent(), kv.Key, -1))
	case edge.CompositeLit_Elts:
		b.link(v, b.structField(parent, nil, i))
	default:
		b.taint(v)
	}
}

// assigned applies the assignment of values[i], or of result i of the only
// value when it is a call returning n results, to v.
func (b *boolSets) assigned(v *types.Var, values []ast.Expr, n, i int) {
	switch len(values) {
	case 0:
		// A zero value declaration.
	case n:
		b.flowInto(v, values[i])
	default:
		// The call returning the values links them to their destinations.
		if _, ok := ast.Unparen(values[0]).(*ast.CallExpr); !ok {
			b.taint(v)
		}
	}
}

// indexed applies an element access of v to its class: a store of the
// constant true counts, any other store taints it.
func (b *boolSets) indexed(index inspector.Cursor, v *types.Var) {
	k, i := index.ParentEdge()
	switch k {
	case edge.AssignStmt_Lhs:
		as, _ := index.Parent().Node().(*ast.AssignStmt)
		if as.Tok == token.ASSIGN && len(as.Lhs) == len(as.Rhs) && b.isTrue(as.Rhs[i]) {
			b.store(v)
			return
		}
		b.taint(v)
	case edge.RangeStmt_Key, edge.RangeStmt_Value:
		b.taint(v)
	default:
		// A read.
	}
}

// argument applies the passing of v as argument i of the call at cur.
func (b *boolSets) argument(cur inspector.Cursor, i int, v *types.Var) {
	call, _ := cur.Node().(*ast.CallExpr)
	if tv, ok := b.c.pass.TypesInfo.Types[call.Fun]; ok && tv.IsBuiltin() {
		// len, delete, clear, print and println do not store values.
		return
	}
	if fn := b.c.callee(call); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "maps" {
		switch fn.Name() {
		case "All", "Equal", "EqualFunc", "Keys", "Values":
			return
		case "Clone":
			// The clone holds the values of v.
			b.classify(unparen(cur), v)
			return
		case "Copy":
			if i == 1 {
				return
			}
		}
		b.taint(v)
		return
	}
	b.link(v, b.param(call, i))
}

// param returns the parameter of the callee receiving argument i of call, or
// nil when the analysis does not follow it: a dynamic call or a method
// expression. A variadic parameter is a slice, never a node.
func (b *boolSets) param(call *ast.CallExpr, i int) *types.Var {
	fn := b.c.callee(call)
	if fn == nil {
		return nil
	}
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if s, ok := b.c.pass.TypesInfo.Selections[sel]; ok && s.Kind() == types.MethodExpr {
			return nil
		}
	}
	sig := fn.Origin().Signature()
	if i >= sig.Params().Len() {
		return nil
	}
	return sig.Params().At(i)
}

// structField returns the field that a struct literal element initializes:
// the one named key, or the index-th one.
func (b *boolSets) structField(lit inspector.Cursor, key ast.Expr, index int) *types.Var {
	cl, ok := lit.Node().(*ast.CompositeLit)
	if !ok {
		return nil
	}
	st, ok := b.c.pass.TypesInfo.TypeOf(cl).Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	if key != nil {
		id, ok := key.(*ast.Ident)
		if !ok {
			return nil
		}
		v, _ := b.c.pass.TypesInfo.Uses[id].(*types.Var)
		return v
	}
	if index < st.NumFields() {
		return st.Field(index)
	}
	return nil
}

// flowInto applies the value of e, assigned to v, to v's class.
func (b *boolSets) flowInto(v *types.Var, e ast.Expr) {
	e = ast.Unparen(e)
	info := b.c.pass.TypesInfo
	switch e := e.(type) {
	case *ast.Ident:
		if _, ok := info.Uses[e].(*types.Nil); ok {
			return
		}
		// A variable is linked when its own reference is classified.
		if _, ok := info.Uses[e].(*types.Var); ok {
			return
		}
	case *ast.SelectorExpr:
		if _, ok := info.Uses[e.Sel].(*types.Var); ok {
			return
		}
	case *ast.CompositeLit:
		for _, elt := range e.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok || !b.isTrue(kv.Value) {
				b.taint(v)
				return
			}
			b.store(v)
		}
		return
	case *ast.CallExpr:
		if tv, ok := info.Types[e.Fun]; ok && tv.IsBuiltin() {
			// make.
			return
		}
		fn := b.c.callee(e)
		if fn == nil {
			break
		}
		if isFunc(fn, "maps", "Clone") && len(e.Args) == 1 {
			b.flowInto(v, e.Args[0])
			return
		}
		// The call links its results when it is classified.
		if res := fn.Origin().Signature().Results(); res.Len() > 1 || b.tracked(res.At(0)) {
			return
		}
	}
	b.taint(v)
}

// target returns the node that an assignment to e writes, or nil.
func (b *boolSets) target(e ast.Expr) *types.Var {
	var id *ast.Ident
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return nil
	}
	obj := b.c.pass.TypesInfo.ObjectOf(id)
	v, ok := obj.(*types.Var)
	if !ok {
		return nil
	}
	return v.Origin()
}

// isTrue reports whether e is the constant true.
func (b *boolSets) isTrue(e ast.Expr) bool {
	tv := b.c.pass.TypesInfo.Types[e]
	return tv.Value != nil && tv.Value.Kind() == constant.Bool && constant.BoolVal(tv.Value)
}

// tracked reports whether v is a node: a map[K]bool declared in the package.
func (b *boolSets) tracked(v *types.Var) bool {
	return v.Pkg() == b.c.pass.Pkg && isBoolMap(v.Type())
}

// join links v and w when either is a node.
func (b *boolSets) join(v, w *types.Var) {
	switch {
	case v != nil && b.tracked(v.Origin()):
		b.link(v.Origin(), w)
	case w != nil && b.tracked(w.Origin()):
		b.link(w.Origin(), v)
	}
}

// link joins the classes of v and w; v's class is tainted when w is not a
// node, or a node whose writers are not all visible.
func (b *boolSets) link(v, w *types.Var) {
	if w == nil {
		b.taint(v)
		return
	}
	w = w.Origin()
	if !b.tracked(w) {
		b.taint(v)
		return
	}
	rv, rw := b.find(v), b.find(w)
	if rv == rw {
		return
	}
	b.parent[rw] = rv
	b.stores[rv] += b.stores[rw]
	if _, ok := b.tainted[rw]; ok {
		b.tainted[rv] = struct{}{}
	}
}

// find returns the root of v's class, creating it on first sight. Exported
// variables and fields, and parameters and results of non-local functions
// start tainted; with hidden tests, every node but locals does.
func (b *boolSets) find(v *types.Var) *types.Var {
	p, ok := b.parent[v]
	if !ok {
		b.parent[v] = v
		if b.hiddenTests && v.Kind() != types.LocalVar {
			b.tainted[v] = struct{}{}
			return v
		}
		switch v.Kind() {
		case types.PackageVar, types.FieldVar:
			if v.Exported() {
				b.tainted[v] = struct{}{}
			}
		case types.ParamVar, types.ResultVar:
			if _, ok := b.local[v]; !ok {
				b.tainted[v] = struct{}{}
			}
		default:
		}
		return v
	}
	if p == v {
		return v
	}
	r := b.find(p)
	b.parent[v] = r
	return r
}

// store counts a true store into v's class.
func (b *boolSets) store(v *types.Var) {
	b.stores[b.find(v)]++
}

// taint marks v's class as not a set.
func (b *boolSets) taint(v *types.Var) {
	b.tainted[b.find(v)] = struct{}{}
}

// taintFunc taints the parameters and results of fn.
func (b *boolSets) taintFunc(fn *types.Func) {
	sig := fn.Signature()
	for _, tuple := range []*types.Tuple{sig.Params(), sig.Results()} {
		for v := range tuple.Variables() {
			if b.tracked(v) {
				b.taint(v)
			}
		}
	}
}

// isBoolMap reports whether t is an unnamed map type with bool values.
func isBoolMap(t types.Type) bool {
	m, ok := types.Unalias(t).(*types.Map)
	return ok && types.Identical(m.Elem(), types.Typ[types.Bool])
}

// isCalled reports whether the function identifier at cur is the callee of a
// call, possibly through a selector or an instantiation.
func isCalled(cur inspector.Cursor) bool {
	if cur.ParentEdgeKind() == edge.SelectorExpr_Sel {
		cur = cur.Parent()
	}
	for {
		switch cur.ParentEdgeKind() {
		case edge.ParenExpr_X, edge.IndexExpr_X, edge.IndexListExpr_X:
			cur = cur.Parent()
			continue
		case edge.CallExpr_Fun:
			return true
		default:
			return false
		}
	}
}

// unparen returns the outermost parenthesized expression around cur.
func unparen(cur inspector.Cursor) inspector.Cursor {
	for cur.ParentEdgeKind() == edge.ParenExpr_X {
		cur = cur.Parent()
	}
	return cur
}

// recvType returns the receiver type of method fn, or nil for a function.
func recvType(fn *types.Func) types.Type {
	if recv := fn.Signature().Recv(); recv != nil {
		return recv.Type()
	}
	return nil
}
