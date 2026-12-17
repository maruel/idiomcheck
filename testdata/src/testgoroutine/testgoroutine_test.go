// Violations and accepted forms of rule testgoroutine.

package testgoroutine

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"

	"golang.org/x/sync/errgroup"

	"testgoroutine/dep"
)

func TestGo(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(5)
	go func() {
		defer wg.Done()
		check(t, nil) // want `testgoroutine: check calls FailNow on t off the test goroutine`
	}()
	go func() {
		defer wg.Done()
		dep.Must(t, nil)              // want `testgoroutine: dep.Must calls FailNow on t`
		_ = dep.AssertType[int](t, 1) // want `testgoroutine: dep.AssertType\[int\] calls FailNow on t`
		dep.Report(t, nil)
		dep.Spawned(t)
		dep.Register(t)
		register(t)
	}()
	go func(t *testing.T) {
		check(t, nil) // want `testgoroutine: check calls FailNow on t`
		wg.Done()
	}(t)
	// go vet's testinggoroutine reports these two.
	go func() {
		defer wg.Done()
		t.Fatal("x")
	}()
	go fatal(t)
	go relay(t) // want `testgoroutine: relay calls FailNow on t`
	wg.Wait()
}

func TestGroups(t *testing.T) {
	var wg sync.WaitGroup
	wg.Go(func() {
		t.Fatal("x") // want `testgoroutine: t.Fatal off the test goroutine exits only this goroutine and leaves the test hanging; report with t.Error and return`
	})
	wg.Go(func() {
		t.Error("x")
		dep.Report(t, nil)
	})
	wg.Wait()
	var g errgroup.Group
	g.Go(func() error {
		t.SkipNow() // want `testgoroutine: t.SkipNow off the test goroutine`
		return nil
	})
	g.TryGo(func() error {
		check(t, nil) // want `testgoroutine: check calls FailNow on t`
		return nil
	})
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	f := func() {
		t.Skipf("x") // want `testgoroutine: t.Skipf off the test goroutine`
	}
	dep.Spawn(f)
	dep.Spawn(func() {
		dep.Must(t, nil) // want `testgoroutine: dep.Must calls FailNow on t`
	})
	dep.SpawnAll("x", func() {}, func() {
		t.Fatal("x") // want `testgoroutine: t.Fatal off the test goroutine`
	})
	spawned(t)
	spawn(func() {
		t.FailNow() // want `testgoroutine: t.FailNow off the test goroutine`
	})
	dep.Each(func() {
		t.Fatal("x")
	})
	t.Cleanup(func() {
		t.Fatal("x")
	})
}

func TestHandlers(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("x") // want `testgoroutine: t.Fatal off the test goroutine`
	})
	var h2 http.HandlerFunc = func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("x") // want `testgoroutine: t.Fatalf off the test goroutine`
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		check(t, nil) // want `testgoroutine: check calls FailNow on t`
	})
	s := server{h: func(w http.ResponseWriter, r *http.Request) {
		t.Skip("x") // want `testgoroutine: t.Skip off the test goroutine`
	}}
	_, _, _, _ = h, h2, mux, s
	_ = handler(t)
	dep.Peer(t, func(r *http.Request) {
		t.Fatal("x") // want `testgoroutine: t.Fatal off the test goroutine`
	}, func(w http.ResponseWriter) {
		_ = dep.AssertType[string](t, w) // want `testgoroutine: dep.AssertType\[string\] calls FailNow on t`
	})
	peer(t, func() {
		t.Fatal("x") // want `testgoroutine: t.Fatal off the test goroutine`
	})
	// A round tripper runs on the goroutine of the client call.
	c := http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		t.Fatal("x")
		return nil, errors.New("x")
	})}
	_ = c
}

// TestServeHTTP holds handlers served on the test goroutine.
func TestServeHTTP(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	t.Run("recorder", func(t *testing.T) {
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x")
		})
		h.ServeHTTP(httptest.NewRecorder(), req)
	})
	t.Run("direct call", func(t *testing.T) {
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x")
		})
		h(httptest.NewRecorder(), req)
	})
	t.Run("mux", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x")
		})
		mux.ServeHTTP(httptest.NewRecorder(), req)
	})
	t.Run("middleware", func(t *testing.T) {
		h := wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x")
		}))
		h.ServeHTTP(httptest.NewRecorder(), req)
	})
	t.Run("struct", func(t *testing.T) {
		s := server{h: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x")
		})}
		s.h.ServeHTTP(httptest.NewRecorder(), req)
	})
	t.Run("helper", func(t *testing.T) {
		serve(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x")
		})
		dep.Serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x")
		}))
	})
	t.Run("one served, one started", func(t *testing.T) {
		a := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x")
		})
		a.ServeHTTP(httptest.NewRecorder(), req)
		dep.Start(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x") // want `testgoroutine: t.Fatal off the test goroutine`
		}))
		start(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x") // want `testgoroutine: t.Fatal off the test goroutine`
		}))
	})
	t.Run("table", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			h    http.HandlerFunc
		}{
			{name: "a", h: func(w http.ResponseWriter, r *http.Request) {
				t.Fatal("x")
			}},
		} {
			tc.h.ServeHTTP(httptest.NewRecorder(), req)
		}
	})
	t.Run("interface variable", func(t *testing.T) {
		var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x")
		})
		h.ServeHTTP(httptest.NewRecorder(), req)
	})
	t.Run("returned", func(t *testing.T) {
		// A handler returned from a function counts as served elsewhere, even
		// when the caller serves it here.
		handler(t).ServeHTTP(httptest.NewRecorder(), req)
	})
	t.Run("served elsewhere", func(t *testing.T) {
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("x") // want `testgoroutine: t.Fatal off the test goroutine`
		})
		go h.ServeHTTP(httptest.NewRecorder(), req)
	})
}

func TestSubtests(t *testing.T) {
	t.Run("own", func(t *testing.T) {
		t.Fatal("x")
		check(t, nil)
	})
	t.Run("local", func(t *testing.T) {
		tt := t
		tt.Fatal("x")
		h := harness{t: t}
		h.t.Fatal("x")
	})
	t.Run("parent", func(*testing.T) {
		t.Fatal("x") // want `testgoroutine: t.Fatal off the test goroutine`
	})
	synctest.Test(t, func(t *testing.T) {
		check(t, nil)
		t.Fatal("x")
	})
	var wg sync.WaitGroup
	wg.Go(func() {
		each(func(t *testing.T) {
			t.Fatal("x")
		})
	})
	wg.Wait()
}

func BenchmarkParallel(b *testing.B) {
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			b.Fatal("x") // want `testgoroutine: b.Fatal off the test goroutine`
		}
	})
}

// launch is a package-level literal; go vet inspects its go statements.
var launch = func(t *testing.T) {
	go func() {
		t.Fatal("x")
	}()
}

// check is a fatal helper.
func check(t testing.TB, err error) {
	if err != nil {
		t.Fatal(err)
	}
}

// fatal calls Fatal directly; go vet reports go fatal(t).
func fatal(t *testing.T) {
	t.Fatal("x")
}

// relay calls a fatal helper; go vet does not look through it.
func relay(t *testing.T) {
	check(t, nil)
}

// goHelper launches the goroutine in a helper that go vet does not inspect.
func goHelper(tb testing.TB) {
	go func() {
		tb.Skip("x") // want `testgoroutine: tb.Skip off the test goroutine`
	}()
	go check(tb, nil) // want `testgoroutine: check calls FailNow on tb`
}

type harness struct {
	t *testing.T
}

func (h *harness) start() {
	go func() {
		h.t.Fatal("x") // want `testgoroutine: h.t.Fatal off the test goroutine`
	}()
}

type server struct {
	h http.HandlerFunc
}

// handler returns a handler, reported though TestServeHTTP serves it on the
// test goroutine: a returned handler counts as served elsewhere.
func handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("x") // want `testgoroutine: t.Fatal off the test goroutine`
	}
}

// peer passes script to errgroup.Group.Go.
func peer(t *testing.T, script func()) {
	var g errgroup.Group
	g.Go(func() error {
		script()
		return nil
	})
	if err := g.Wait(); err != nil {
		t.Error(err)
	}
}

// spawned fails on its own goroutine.
func spawned(t *testing.T) {
	var wg sync.WaitGroup
	wg.Go(func() {
		t.Fatal("x") // want `testgoroutine: t.Fatal off the test goroutine`
	})
	wg.Wait()
}

// register fails in a cleanup, which runs on the test goroutine.
func register(t *testing.T) {
	t.Cleanup(func() { t.Fatal("x") })
}

// serve serves h on the calling goroutine.
func serve(h http.HandlerFunc) {
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

// start serves h on a server goroutine.
func start(t *testing.T, h http.Handler) {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
}

// wrap is a middleware.
func wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r)
	})
}

// spawn runs f through a function of another package.
func spawn(f func()) {
	dep.Spawn(f)
}

func each(f func(t *testing.T)) {
	f(&testing.T{})
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
