// Package check holds a fatal helper that the fixture reaches through a fact.
package check

import "testing"

// NoError fails the test now when err is set.
func NoError(t testing.TB, err error) {
	if err != nil {
		t.Fatal(err)
	}
}
