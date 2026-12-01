// An external test package only.

package boolsetxtest_test

import (
	"testing"

	"boolsetxtest"
)

func TestMark(t *testing.T) {
	boolsetxtest.Mark("a")
}
