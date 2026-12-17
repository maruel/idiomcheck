// Package errgroup is the part of golang.org/x/sync/errgroup that rule
// testgoroutine infers its facts from.
package errgroup

import "sync"

// Group runs functions on their own goroutines.
type Group struct {
	wg  sync.WaitGroup
	err error
	mu  sync.Mutex
}

// Go calls f on a new goroutine.
func (g *Group) Go(f func() error) {
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		if err := f(); err != nil {
			g.mu.Lock()
			g.err = err
			g.mu.Unlock()
		}
	}()
}

// TryGo calls f on a new goroutine.
func (g *Group) TryGo(f func() error) bool {
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		if err := f(); err != nil {
			g.mu.Lock()
			g.err = err
			g.mu.Unlock()
		}
	}()
	return true
}

// Wait waits for the functions and returns the last error.
func (g *Group) Wait() error {
	g.wg.Wait()
	return g.err
}
