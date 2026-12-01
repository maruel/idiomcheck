// Test-only violations of the idiomcheck rules, suppressed with a reason.

package fixture

import (
	"testing"
	"time"
)

func TestFooBar(t *testing.T) { //nolint:idiomcheck // Fixture: suppressed methodtest.
	t.Helper()                   //nolint:idiomcheck // Fixture: suppressed testhelper.
	defer t.Log("done")          //nolint:idiomcheck // Fixture: suppressed testdefer.
	time.Sleep(time.Millisecond) //nolint:idiomcheck // Fixture: suppressed testsleep.
	_ = dedupe(nil)
	Foo{}.Bar()
}
