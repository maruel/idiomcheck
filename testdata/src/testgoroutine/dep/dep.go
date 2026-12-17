// Package dep holds the fatal helpers, async functions and serving functions
// that package testgoroutine reaches through facts.
package dep

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// AssertType is a generic fatal helper.
func AssertType[T any](t testing.TB, v any) T { // want AssertType:"fatal\\[0\\]"
	x, ok := v.(T)
	if !ok {
		t.Fatalf("got %T", v)
	}
	return x
}

// Must is a fatal helper through another one.
func Must(t *testing.T, err error) { // want Must:"fatal\\[0\\]"
	if err != nil {
		fail(err, t)
	}
}

func fail(err error, t testing.TB) { // want fail:"fatal\\[1\\]"
	t.Fatal(err)
}

// Report only fails the test; it is not a fatal helper.
func Report(t *testing.T, err error) {
	if err != nil {
		t.Error(err)
	}
}

// Spawned fails on its own goroutine, so its callers do not call FailNow.
func Spawned(t *testing.T) {
	var wg sync.WaitGroup
	wg.Go(func() {
		t.Fatal("x")
	})
	wg.Wait()
}

// Register fails in a cleanup, on the test goroutine; it is not a fatal
// helper for its caller's goroutine.
func Register(t *testing.T) {
	t.Cleanup(func() { t.Fatal("x") })
}

// Peer calls check and script in an HTTP handler served by a server.
func Peer(t *testing.T, check func(*http.Request), script func(http.ResponseWriter)) string { // want Peer:"async\\[1 2\\]"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if check != nil {
			check(r)
		}
		script(w)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// Spawn runs f on a goroutine through sync.WaitGroup.Go, whose fact is
// inferred from its source.
func Spawn(f func()) { // want Spawn:"async\\[0\\]"
	var wg sync.WaitGroup
	wg.Go(f)
	wg.Wait()
}

// SpawnAll runs fs on a goroutine.
func SpawnAll(_ string, fs ...func()) { // want SpawnAll:"async\\[1\\]"
	go each(fs)
}

func each(fs []func()) {
	for _, f := range fs {
		f()
	}
}

// Each calls f on the calling goroutine.
func Each(f func()) {
	f()
}

// Serve serves h on the calling goroutine.
func Serve(h http.Handler) { // want Serve:"serve\\[0\\]"
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

// Start serves h on a server goroutine.
func Start(t *testing.T, h http.Handler) {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
}
