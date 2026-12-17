# Pending idiomcheck release notes

- Added the `testgoroutine` rule to report `Fatal`, `FailNow` and `Skip` calls, direct or through a helper in any package, that run off the test goroutine: in `sync.WaitGroup.Go` and `errgroup` functions, HTTP handlers, functions that run a function parameter in either, and `go` statements that `go vet` does not inspect. The `idiomcheck` analyzer now requires one that exports facts, so drivers analyze dependencies from source; the standalone command uses more memory on large modules.
