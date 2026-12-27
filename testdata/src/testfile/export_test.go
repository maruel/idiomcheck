// Reported: exports go in the _test.go file of the source declaring them.

package testfile // want `^testfile: export_test\.go has no export\.go; move each test to the _test\.go file of the source it covers$`
