# Pending idiomcheck release notes

First release of idiomcheck, a Go linter for five rules. Each diagnostic starts
with the name of its rule:

- `testhelper`: every call to `t.Helper()`. A call alone on its line carries a
  fix that deletes it, except when the call is the sole use of a local
  variable, since that deletion would not compile. Remove a parameter the fix
  leaves unused, which revive and unparam reject.
- `boolset`: a `map[K]bool` whose every stored value is `true`. Declare it
  `map[K]struct{}`, or a slice for a small fixed set. Each set is reported
  once, at its earliest declaration.
- `testdefer`: a `defer` in a test body, or a `defer` in a test helper that
  releases something shared with the test. Use `t.Cleanup`, and evaluate
  arguments such as `t.Context()` before registering it, since the context is
  canceled when cleanups run.
- `testsleep`: a `time.Sleep` in a `_test.go` file outside a `synctest.Test`
  bubble.
- `methodtest`: a top-level `TestFooBar` or `BenchmarkFooBar` where `Bar` is a
  method of type `Foo`. Move it into `TestFoo` as `t.Run("Bar", ...)`.

Run it with `go install github.com/maruel/idiomcheck/cmd/idiomcheck@latest`
and `idiomcheck ./...`; `idiomcheck -fix ./...` applies the `testhelper` fix.
To run it in golangci-lint, add `module: github.com/maruel/idiomcheck` with
this version to the `plugins` list of `.custom-gcl.yml`, then enable
`idiomcheck` with `type: module` under `linters.settings.custom` in
`.golangci.yml`. Suppress a justified exception with
`//nolint:idiomcheck // reason`.
