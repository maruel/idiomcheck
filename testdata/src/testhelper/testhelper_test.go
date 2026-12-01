// Violations and fixes of rule testhelper.

package testhelper

import "testing"

func check(t *testing.T, got, want int) {
	t.Helper() // want `testhelper: delete the Helper call; its stack capture slows tests`
	if got != want {
		t.Fatalf("got %d, want %d", got, want)
	}
}

func bench(b *testing.B) {
	b.Helper() // want `testhelper: delete the Helper call`
}

func viaTB(tb testing.TB) {
	tb.Helper() // want `testhelper: delete the Helper call`
}

type wrapped struct{ testing.TB }

func viaEmbedded(w wrapped) {
	w.Helper() // want `testhelper: delete the Helper call`
}

func onlyUse(t *testing.T) {
	tb := t
	tb.Helper() // want `testhelper: delete the Helper call`
}

func inline(t *testing.T) {
	t.Helper(); t.Log("x") // want `testhelper: delete the Helper call`
}

func valueNotCalled(t *testing.T) func() {
	return t.Helper
}

// helper is not the testing method.
type helper struct{}

func (helper) Helper() {}

func other() {
	helper{}.Helper()
}

func TestCheck(t *testing.T) {
	check(t, 1, 1)
	bench(nil)
	viaTB(t)
	viaEmbedded(wrapped{t})
	onlyUse(t)
	inline(t)
	_ = valueNotCalled(t)
	other()
}
