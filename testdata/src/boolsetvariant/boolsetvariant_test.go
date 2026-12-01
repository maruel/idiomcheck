// The only caller of onlyTestCaller stores false.

package boolsetvariant

import "testing"

func TestOnlyTestCaller(t *testing.T) {
	onlyTestCaller(map[string]bool{"z": false})
	_ = dedupe(nil)
}
