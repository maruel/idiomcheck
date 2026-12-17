// Test-only violations of the idiomcheck rules, suppressed with a reason.

package fixture

import (
	"sync"
	"testing"
	"time"

	"fixture/check"
)

func TestFooBar(t *testing.T) { //nolint:idiomcheck // Fixture: suppressed methodtest.
	t.Helper()                   //nolint:idiomcheck // Fixture: suppressed testhelper.
	defer t.Log("done")          //nolint:idiomcheck // Fixture: suppressed testdefer.
	time.Sleep(time.Millisecond) //nolint:idiomcheck // Fixture: suppressed testsleep.
	_ = dedupe(nil)
	Foo{}.Bar()
	var wg sync.WaitGroup
	wg.Go(func() {
		check.NoError(t, nil) //nolint:idiomcheck // Fixture: suppressed testgoroutine.
	})
	wg.Wait()
}
