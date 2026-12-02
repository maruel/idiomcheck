// Types and methods named by the tests of rule methodtest.

package methodtest

type Foo struct{}

func (Foo) Bar() {}

func (*Foo) Baz() {}

func (*Foo) Close() {}

type client struct{}

func (client) do() {}

// FooClose owns TestFooClose.
func FooClose() {}

// Ambiguous splits: FooQux.Ux and Foo.QuxUx.
type FooQux struct{}

func (FooQux) Ux() {}

func (Foo) QuxUx() {}

type Reader interface{ Read() }

// fooOther is a variable, which does not own TestFooOther.
var fooOther = 1

func (Foo) Other() {}

// Lifecycle.SyncRecords extends the name of Lifecycle.Sync.
type Lifecycle struct{}

func (*Lifecycle) Sync() {}

func (*Lifecycle) SyncRecords() {}

// PipeRun is a type whose name extends Pipe.Run.
type Pipe struct{}

func (Pipe) Run() {}

type PipeRun struct{}

func (PipeRun) Stop() {}
