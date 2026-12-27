# Pending idiomcheck release notes

- Building now requires Go 1.27.5 or later.
- New rule `testfile` reports a test file not named after its source and package:
  `foo_test.go` in package `foo`, or `foo_external_test.go` in package
  `foo_test`, beside `foo.go`. Build-constrained files and `example_test.go` are
  accepted. To upgrade, first rename each `foo_test.go` in package `foo_test` to
  `foo_external_test.go`. Then rename `foo_internal_test.go` to `foo_test.go`,
  and move the tests of files without a source to the files of the sources they
  cover.
