// One violation of each idiomcheck rule, suppressed with a reason.

package fixture

func dedupe(keys []string) int {
	seen := map[string]bool{} //nolint:idiomcheck // Fixture: suppressed boolset.
	for _, k := range keys {
		seen[k] = true
	}
	return len(seen)
}

type Foo struct{}

func (Foo) Bar() {}
