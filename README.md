# idiomcheck

idiomcheck reports invalid Go code from my own arbitrary rules. If you don't
like my own arbitrary rules, don't use this linter.

Each diagnostic starts with the name of its rule. Only `testhelper` and
`consttype` carry fixes: the others need a judgment call.

## Command line

```bash
# Check the module in the current directory.
go install github.com/maruel/idiomcheck/cmd/idiomcheck@latest
idiomcheck ./...

# Delete the t.Helper() calls in place.
idiomcheck -fix ./...
```

## golangci-lint

The package ships a [golangci-lint module
plugin](https://golangci-lint.run/docs/plugins/module-plugins/). The checked-in
[plugin config](.custom-gcl.yml) and [linter config](.golangci.yml) are the
current examples:

```yaml
# .custom-gcl.yml
version: "2"
plugins:
  - module: github.com/maruel/idiomcheck
    version: vX.Y.Z # The latest tag.
```

```yaml
# .golangci.yml
version: "2"
linters:
  enable:
    - idiomcheck
  settings:
    custom:
      idiomcheck:
        type: module
```

Run `make custom-gcl && ./custom-gcl run ./...` here. Suppress a justified
exception with `//nolint:idiomcheck // reason`.

## What it checks

- `testhelper`: a call to `Helper` of `testing.TB`, `*testing.T`, `*testing.B`
  or `*testing.F`, in any file: its stack capture slows tests. Every call is
  reported. A call alone on its line carries a fix deleting it, even when its
  parameter becomes unused; the fix is withheld only when the call is the sole
  use of a local variable, since that deletion would not compile. A parameter
  left unused makes revive or unparam fail: remove it from the helper and its
  callers.
- `boolset`: a `map[K]bool` variable, field, parameter or result whose every
  stored value is the constant `true` is a set; declare it `map[K]struct{}`,
  or a slice for a small fixed set. Each set is reported once, at its
  earliest declaration; the compiler then leads to the other declarations its
  values flow through. A map storing any other value is not a set and is
  accepted. The analysis
  follows the map across assignments, struct literals, `maps.Clone`, and
  calls and returns of the package's unexported functions, generated files
  included. It reports nothing when a writer is out of sight: an exported
  variable, field or function parameter, a map passed to another package
  (except the read-only `maps` functions), a dynamic call or method
  expression, behind a pointer, nested in another type, or of a named map
  type. When the in-package `_test.go` files are not loaded, they may write
  any package variable, field, parameter or result, so only locals are
  checked; golangci-lint with `run.tests: true`, its default, loads them.
- `testdefer`: a `defer` in a `_test.go` file whose innermost enclosing
  function is a test body: a `Test`, `Benchmark` or `Fuzz` function, or a
  function literal passed to `t.Run`, `b.Run`, `f.Fuzz` or `synctest.Test`.
  Use `t.Cleanup`, which also waits for parallel subtests. In any other
  function or literal taking a `testing.TB`, `*testing.T`, `*testing.B` or
  `*testing.F` parameter, a helper, `defer` is reported only when it
  releases something shared with the test: its operand names a parameter,
  receiver, named result, captured variable or package variable. The operand
  of a method call is its receiver expression, where a testing handle such as
  `t` in `t.Log` releases nothing; that of a function or builtin call is the
  called variable and the arguments, where a testing handle, as in
  `cleanupFor(t)`, is shared. A deferred function literal releases the
  operands of the outermost calls in its body, outside nested literals; a
  call in the arguments or receiver of another only computes a value. A
  helper's `defer` on its own locals is accepted, as is a deferred function
  literal whose outermost calls each release a local. In any function taking
  a testing parameter, `defer x.Unlock()` is accepted when the same function,
  outside its function literals, calls `x.Lock()` on the same receiver before
  it; `RUnlock` likewise matches `RLock`. A deferred function literal whose
  outermost calls all are such unlocks is accepted too. A deferred function
  literal calling the builtin `recover` is always accepted, as is a closure
  or goroutine that only captures `t`. Moving a `defer` into `t.Cleanup`
  can change its context: `t.Context()` is canceled just before cleanups run,
  even when read before registering the cleanup. Pass
  `context.WithoutCancel(t.Context())` to a cleanup whose work must not be
  canceled.
- `testsleep`: a `time.Sleep` call in a `_test.go` file, except lexically inside
  the function literal passed to `synctest.Test`, where time is virtual. A
  sleep in a helper function, or in a function value passed to
  `synctest.Test`, is reported even when it only runs inside a bubble;
  suppress it with `//nolint:idiomcheck // runs only inside a synctest
  bubble`.
- `methodtest`: a top-level `TestFooBar` or `BenchmarkFooBar` where `Foo` is a
  non-interface type of the package under test with a declared method `Bar`,
  on `Foo` or `*Foo`. Move it into `TestFoo` as `t.Run("Bar", ...)`, or into
  `BenchmarkFoo` as `b.Run("Bar", ...)`. The name matches `FooBar`, `Foo_Bar`,
  either followed by `_variant`, with the first letter of unexported names
  upper cased. It is accepted when a package-level function or type is named
  `FooBar`, or when the name splits into more than one type and method. When
  no such split names a method, a variant starting with an upper-case letter,
  as in `TestFooBarVariant`, is matched too: the longest method name wins, so
  `TestFooBarBazX` names `Bar` or, when declared, `BarBaz`. It is accepted when
  a package-level function or type whose name is longer than `Foo` ends at a
  word boundary of the name, such as type `FooBar`.
- `consttype`: a single-name `const` declaration with no explicit type on the
  left-hand side whose value is a type conversion (`const Foo = Bar("foo")`)
  that can be written with an explicit type on the left-hand side
  (`const Foo Bar = "foo"`). Carries a fix moving the type to the left-hand
  side. Conversions that are required by the language (such as `int64(x)` for a
  typed `int32` constant `x`, or `string(65)`) are accepted.
- `testslog`: a `slog.Default()` call in a `_test.go` file outside `Example`
  functions and `TestMain`. Route test logs through `t.Output()` instead so
  passing tests stay quiet and failing tests include their logs.
- Generated files are skipped.

## License

Apache 2.0; see the LICENSE file.
