// Reported: a //go:build line after the package clause is no constraint.

package testfile // want `^testfile: late_test\.go has no late\.go; move each test to the _test\.go file of the source it covers$`

//go:build !never
