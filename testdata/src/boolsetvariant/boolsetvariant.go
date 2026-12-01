// The package variant without its tests does not see every writer.

package boolsetvariant

func onlyTestCaller(m map[string]bool) {
	m["a"] = true
}

// Tests cannot reach a local.
func dedupe(keys []string) int {
	seen := map[string]bool{} // want `boolset: seen only ever stores true`
	for _, k := range keys {
		seen[k] = true
	}
	return len(seen)
}
