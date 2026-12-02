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

func TestFooBarBaz(t *testing.T) {} // want `methodtest: TestFooBarBaz tests method Foo.Bar; move it into TestFoo as t.Run\("Bar", \.\.\.\)`

func TestFoo_BarSlow(t *testing.T) {} // want `methodtest: TestFoo_BarSlow tests method Foo.Bar`

func TestFooBarSlow_variant(t *testing.T) {} // want `methodtest: TestFooBarSlow_variant tests method Foo.Bar`

func BenchmarkFooBarLarge(b *testing.B) {} // want `methodtest: BenchmarkFooBarLarge tests method Foo.Bar; move it into BenchmarkFoo as b.Run\("Bar", \.\.\.\)`

func TestLifecycleSyncAll(t *testing.T) {} // want `methodtest: TestLifecycleSyncAll tests method Lifecycle.Sync`

// The longest method name wins.
func TestLifecycleSyncRecords(t *testing.T) {} // want `methodtest: TestLifecycleSyncRecords tests method Lifecycle.SyncRecords`

func TestLifecycleSyncRecordsOrder(t *testing.T) {} // want `methodtest: TestLifecycleSyncRecordsOrder tests method Lifecycle.SyncRecords`

func TestPipeRunStopNow(t *testing.T) {} // want `methodtest: TestPipeRunStopNow tests method PipeRun.Stop`

// The accepted form.
func TestFoo(t *testing.T) {
	t.Run("Bar", func(t *testing.T) {})
}

// A package-level function of the same name owns the test.
func TestFooClose(t *testing.T) {}

// Ambiguous splits: FooQux.Ux and Foo.QuxUx.
func TestFooQuxUx(t *testing.T) {}

func TestFooQuxUxNow(t *testing.T) {}

// Interface methods have no implementation to test.
func TestReaderRead(t *testing.T) {}

func TestReaderReadAll(t *testing.T) {}

// A suffix that names no method.
func TestFooQux(t *testing.T) {}

// A lower-case letter continues the method name.
func TestFooBarbaz(t *testing.T) {}

// A function or type whose name is longer than the type's owns the test.
func TestFooCloseNow(t *testing.T) {}

func TestPipeRunFast(t *testing.T) {}

// A helper is not a test.
func testFooBar(t *testing.T) {}
