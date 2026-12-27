// External test package naming a method of the package under test.

package methodxtest_test

import (
	"testing"

	"methodxtest"
)

func TestStoreGet(t *testing.T) { // want `methodtest: TestStoreGet tests method Store.Get; move it into TestStore as t.Run\("Get", \.\.\.\)`
	(&methodxtest.Store{}).Get()
}
