// Violations and accepted forms of rule testsleep.

package testsleep

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestSleep(t *testing.T) {
	time.Sleep(time.Millisecond) // want `testsleep: time.Sleep in a test waits on the real clock; synchronize explicitly or sleep inside synctest.Test`
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Second)
		go func() {
			time.Sleep(time.Second)
		}()
		wait()
	})
	body := func(t *testing.T) {
		time.Sleep(time.Second) // want `testsleep: time.Sleep`
	}
	synctest.Test(t, body)
}

// wait sleeps for any caller, even one inside a bubble.
func wait() {
	time.Sleep(time.Second) // want `testsleep: time.Sleep`
}
