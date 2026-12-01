// Violations and accepted forms of rule methodtest.

package methodtest

import "testing"

func TestFooBar(t *testing.T) {} // want `methodtest: TestFooBar tests method Foo.Bar; move it into TestFoo as t.Run\("Bar", \.\.\.\)`

func TestFooBaz(t *testing.T) {} // want `methodtest: TestFooBaz tests method Foo.Baz`

func TestFoo_Bar(t *testing.T) {} // want `methodtest: TestFoo_Bar tests method Foo.Bar`

func TestFooBar_empty(t *testing.T) {} // want `methodtest: TestFooBar_empty tests method Foo.Bar`

func TestClientDo(t *testing.T) {} // want `methodtest: TestClientDo tests method client.do; move it into TestClient as t.Run\("Do", \.\.\.\)`

func BenchmarkFooBar(b *testing.B) {} // want `methodtest: BenchmarkFooBar tests method Foo.Bar; move it into BenchmarkFoo as b.Run\("Bar", \.\.\.\)`

func TestFooOther(t *testing.T) { _ = fooOther } // want `methodtest: TestFooOther tests method Foo.Other`

// The accepted form.
func TestFoo(t *testing.T) {
	t.Run("Bar", func(t *testing.T) {})
}

// A package-level function of the same name owns the test.
func TestFooClose(t *testing.T) {}

func TestFooQuxUx(t *testing.T) {}

// Interface methods have no implementation to test.
func TestReaderRead(t *testing.T) {}

// A suffix that names no method.
func TestFooBarBaz(t *testing.T) {}

// A helper is not a test.
func testFooBar(t *testing.T) {}
