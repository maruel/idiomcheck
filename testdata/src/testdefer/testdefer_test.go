// Violations and accepted forms of rule testdefer.

package testdefer

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"testing"
	"testing/synctest"
)

func TestDefer(t *testing.T) {
	var mu sync.Mutex
	defer mu.Unlock() // want `testdefer: replace defer with t.Cleanup in a function taking a testing parameter; Cleanup also waits for parallel subtests`
	t.Run("sub", func(st *testing.T) {
		defer st.Log("done") // want `testdefer: replace defer with st.Cleanup`
	})
	synctest.Test(t, func(t *testing.T) {
		defer t.Log("done") // want `testdefer: replace defer with t.Cleanup`
	})
}

func BenchmarkDefer(b *testing.B) {
	defer b.Log("done") // want `testdefer: replace defer with b.Cleanup`
}

func FuzzDefer(f *testing.F) {
	defer f.Log("done") // want `testdefer: replace defer with f.Cleanup`
	f.Fuzz(func(t *testing.T, s string) {
		defer t.Log(s) // want `testdefer: replace defer with t.Cleanup`
	})
}

func TestAccepted(t *testing.T) {
	t.Cleanup(func() { t.Log("done") })
	// A recover handler only works deferred.
	defer func() {
		if r := recover(); r == nil {
			t.Error("expected a panic")
		}
	}()
	var wg sync.WaitGroup
	// A goroutine or a closure is not the test body.
	wg.Go(func() {
		var mu sync.Mutex
		mu.Lock()
		defer mu.Unlock()
	})
	func() {
		defer wg.Wait()
	}()
	helper(t, nil)
	panic("boom")
}

// A test body releasing a lock it takes keeps defer.
func TestLockPair(t *testing.T) {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
	s := &sink{}
	s.mu.Lock()
	defer s.mu.Unlock()
	var rw sync.RWMutex
	rw.RLock()
	defer rw.RUnlock()
	t.Run("sub", func(t *testing.T) {
		rw.Lock()
		defer rw.Unlock()
	})
	var other sync.Mutex
	other.Lock()
	defer func() { other.Unlock() }()
}

// An unlock needs the matching lock on the same receiver in the same function.
func TestUnmatchedUnlock(t *testing.T) {
	var mu, other sync.Mutex
	other.Lock()
	defer mu.Unlock() // want `testdefer: replace defer with t.Cleanup`
	var rw sync.RWMutex
	rw.RLock()
	defer rw.Unlock() // want `testdefer: replace defer with t.Cleanup`
	t.Run("sub", func(t *testing.T) {
		defer other.Unlock() // want `testdefer: replace defer with t.Cleanup`
	})
	func() { rw.Lock() }()
	defer rw.Unlock() // want `testdefer: replace defer with t.Cleanup`
	mu.Lock()
	defer func() { // want `testdefer: replace defer with t.Cleanup`
		mu.Unlock()
		t.Log("unlocked")
	}()
	defer func() {}() // want `testdefer: replace defer with t.Cleanup`
	var fresh sync.Mutex
	defer func() { fresh.Unlock() }() // want `testdefer: replace defer with t.Cleanup`
}

// A helper releasing what the test shares with it is reported.
func helper(t *testing.T, f *os.File) {
	defer f.Close() // want `testdefer: replace defer with t.Cleanup`
}

var shared sync.WaitGroup

func helperTB(_ int, tb testing.TB) {
	defer shared.Done() // want `testdefer: replace defer with tb.Cleanup`
}

type sink struct{ mu sync.Mutex }

func unlockOnly(t *testing.T, s *sink) {
	defer s.mu.Unlock() // want `testdefer: replace defer with t.Cleanup`
}

// A lock taken after the deferred unlock is not released by it.
func unlockBeforeLock(t *testing.T, s *sink) {
	defer s.mu.Unlock() // want `testdefer: replace defer with t.Cleanup`
	s.mu.Lock()
}

type server struct{}

func (*server) Shutdown(ctx context.Context) error { return ctx.Err() }

func shutdownShared(t *testing.T, srv *server) {
	defer srv.Shutdown(t.Context()) // want `testdefer: replace defer with t.Cleanup`
}

func (*server) Close() {}

func closeShared(t *testing.T, s *server) {
	defer func() { s.Close() }() // want `testdefer: replace defer with t.Cleanup`
}

// A testing handle passed to a call is shared with the test.
func cleanupFor(t *testing.T) { t.Log("cleanup") }

func stop(t *testing.T, s *server) { _ = s }

func handleShared(t *testing.T) {
	defer cleanupFor(t) // want `testdefer: replace defer with t.Cleanup`
	defer stop(t, nil)  // want `testdefer: replace defer with t.Cleanup`
}

func handleSharedInClosure(t *testing.T) {
	defer func() { cleanupFor(t) }() // want `testdefer: replace defer with t.Cleanup`
}

// A helper releasing what it owns keeps defer. Logging on the testing handle
// releases nothing.
func closeLogged(t *testing.T, path, name string) {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Errorf("%s: %v", name, err)
			t.Errorf("%v", fmt.Sprint(name))
		}
	}()
}

func logOnly(t *testing.T) {
	defer t.Log("x")
}

func shutdownLocal(t *testing.T, ctx context.Context) {
	srv := &server{}
	defer srv.Shutdown(ctx)
}

func readFile(t *testing.T, path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	return b
}

func withTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	<-ctx.Done()
}

func lockPair(t *testing.T, s *sink) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t.Log("locked")
}

func lockedClosure(t *testing.T, s *sink) {
	s.mu.Lock()
	defer func() { s.mu.Unlock() }()
	t.Log("locked")
}

func helperUnnamed(*testing.T) {
	defer println("x")
}

// Testable is not a test function: a helper whose defer releases nothing shared.
func Testable(t *testing.T) {
	defer t.Log("x")
}

// A closure capturing t without taking it ends before the test does.
func TestClosure(t *testing.T) {
	func() {
		defer t.Log("scoped")
	}()
	helperTB(0, t)
	helperUnnamed(t)
	srv := &sink{}
	check := func(t *testing.T) {
		defer srv.mu.Unlock() // want `testdefer: replace defer with t.Cleanup`
	}
	check(t)
}

// A recover shadowed by a local function is not a panic handler.
func TestShadowedRecover(t *testing.T) {
	recover := func() any { return nil }
	defer func() { _ = recover() }() // want `testdefer: replace defer with t.Cleanup`
}

// A function without a testing parameter is not reported.
func plain() {
	defer println("x")
}
