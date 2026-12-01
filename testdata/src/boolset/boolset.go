// Violations and accepted forms of rule boolset.

package boolset

import (
	"encoding/json"
	"maps"
	"slices"
)

func localSet(keys []string) []string {
	seen := map[string]bool{} // want `boolset: seen only ever stores true: declare it map\[string\]struct\{\} instead of map\[string\]bool`
	var out []string
	for _, k := range keys {
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

func literalSet() bool {
	known := map[int]bool{1: true, 2: true} // want `boolset: known only ever stores true`
	delete(known, 1)
	return known[2] && len(known) == 1
}

func structSet() []string {
	var used struct{ m map[string]struct{} }
	used.m = map[string]struct{}{"a": {}}
	return slices.Sorted(maps.Keys(used.m))
}

type registry struct {
	names map[string]bool // want `boolset: names only ever stores true`
	flags map[string]bool
	// Exported fields have writers in other packages.
	Public map[string]bool
}

func newRegistry() *registry {
	return &registry{names: make(map[string]bool), flags: map[string]bool{"a": false}}
}

func (r *registry) add(name string) {
	r.names[name] = true
	r.flags[name] = true
	r.Public[name] = true
}

func visit(n int, seen map[int]bool) { // want `boolset: seen only ever stores true`
	if seen[n] {
		return
	}
	seen[n] = true
	visit(n+1, seen)
}

func walk() {
	visited := make(map[int]bool) // want `boolset: visited only ever stores true`
	visit(0, visited)
}

func collect() map[string]bool { // want `boolset: result only ever stores true`
	m := map[string]bool{} // want `boolset: m only ever stores true`
	m["x"] = true
	return m
}

func useCollect() bool {
	got := collect() // want `boolset: got only ever stores true`
	return got["x"]
}

// A map storing both true and false is not a set.
func toggles(keys []string) map[string]bool {
	on := map[string]bool{}
	for i, k := range keys {
		on[k] = i%2 == 0
	}
	return on
}

func mixedLiteral() bool {
	m := map[string]bool{"a": true, "b": false}
	return m["a"]
}

func falseStore() {
	m := map[string]bool{}
	m["a"] = true
	m["b"] = false
}

// A map whose writer is unknown is not reported.
func decoded(data []byte) bool {
	var m map[string]bool
	m2 := map[string]bool{"seed": true}
	_ = json.Unmarshal(data, &m)
	sink(m2)
	return m["a"] && m2["a"]
}

func sink(v any) { _ = v }

// The caller of an exported function can pass any map.
func Exported(seen map[string]bool) {
	seen["a"] = true
}

func flowFalse() {
	m := map[string]bool{}
	m["a"] = true
	setFalse(m)
}

func setFalse(m map[string]bool) {
	m["b"] = false
}

func asValue() func(map[string]bool) {
	return addTrue
}

func addTrue(m map[string]bool) {
	m["a"] = true
}

// A struct field initialized with a false literal is not a set.
type opts struct{ on map[string]bool }

func positional() opts {
	o := opts{map[string]bool{"a": false}}
	o.on["b"] = true
	return o
}

// A map that is never stored into is not reported.
func empty() int {
	m := map[string]bool{}
	return len(m)
}

// Named map types are not followed.
type set map[string]bool

func named() set {
	s := set{}
	s["a"] = true
	return s
}

func structSetOK() map[string]struct{} {
	m := map[string]struct{}{}
	m["a"] = struct{}{}
	return m
}

// A call result flows to the destination of the call.
func innerTuple() (map[string]bool, error) {
	m := map[string]bool{}
	m["a"] = true
	return m, nil
}

func outerTuple() (map[string]bool, error) { return innerTuple() }

func useOuterTuple() bool {
	m, _ := outerTuple()
	m["b"] = false
	return m["a"]
}

func build() map[string]bool {
	s := map[string]bool{}
	s["a"] = true
	return s
}

var cache = map[string]map[string]bool{}

func fillCache() {
	cache["k"] = build()
	cache["k"]["b"] = false
}

func innerArg() (map[string]bool, error) {
	m := map[string]bool{}
	m["a"] = true
	return m, nil
}

func consume(m map[string]bool, err error) {
	m["b"] = false
	_ = err
}

func tupleArg() {
	consume(innerArg())
}

// A clone holds the values of its source.
func clonedFalse() bool {
	m := map[string]bool{"a": false}
	x := maps.Clone(m)
	x["b"] = true
	return x["a"]
}

func clonedSet() bool {
	src := map[string]bool{} // want `boolset: src only ever stores true`
	src["a"] = true
	dup := maps.Clone(src) // want `boolset: dup only ever stores true`
	dup["b"] = true
	return dup["a"]
}

// The read-only maps functions keep a set; maps.Copy writes its destination.
func keysOf() []string {
	ks := map[string]bool{"a": true} // want `boolset: ks only ever stores true`
	dst := map[string]bool{}
	maps.Copy(dst, ks)
	return slices.Sorted(maps.Keys(ks))
}

// An interface call reaches every method of that name.
type walker interface{ walk(m map[string]bool) }

type impl struct{}

func (impl) walk(m map[string]bool) {
	m["a"] = true
}

func callDynamic(w walker) {
	w.walk(map[string]bool{"x": false})
}

// A method expression call is not followed.
type adder struct{}

func (adder) add(m map[string]bool) {
	m["a"] = true
}

func useMethodExpr() {
	m := map[string]bool{"x": false}
	adder.add(adder{}, m)
}

// A variadic parameter is not followed.
func variadic(ms ...map[string]bool) { _ = ms }

func useVariadic() {
	v := map[string]bool{}
	v["a"] = true
	variadic(v)
}

// A generated file writes known.
var known = map[string]bool{}

func mark(k string) {
	known[k] = true
}

// A function value is not followed, even through a multi-value call.
type loader struct {
	load func() (map[string]bool, error)
}

func (l *loader) use() bool {
	m, _ := l.load()
	m["b"] = true
	return m["a"]
}

func newLoader() *loader {
	return &loader{load: func() (map[string]bool, error) { return map[string]bool{"a": false}, nil }}
}
