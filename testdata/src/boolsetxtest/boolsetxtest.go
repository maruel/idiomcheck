// External tests reach only exported identifiers.

package boolsetxtest

var known = map[string]bool{} // want `boolset: known only ever stores true`

// Mark records k.
func Mark(k string) {
	known[k] = true
}
