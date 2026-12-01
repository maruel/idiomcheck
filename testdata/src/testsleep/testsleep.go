// Sleeping outside a _test.go file is not reported.

package testsleep

import "time"

func pause() {
	time.Sleep(time.Millisecond)
}
