// Reported: internal tests go in foo_test.go.

package testfile // want `^testfile: foo_internal_test\.go has no foo_internal\.go; move each test to the _test\.go file of the source it covers$`
