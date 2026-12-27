// Copyright 2026 Marc-Antoine Ruel. All Rights Reserved. Use of this
// source code is governed by the Apache v2 license that can be found in the
// LICENSE file.

// Tests for each idiomcheck rule over the packages in testdata/src.

package idiomcheck

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	t.Parallel()
	dir := analysistest.TestData()
	for _, pkg := range []string{"consttype", "testhelper"} {
		t.Run(pkg, func(t *testing.T) {
			analysistest.RunWithSuggestedFixes(t, dir, Analyzer, pkg)
		})
	}
	for _, pkg := range []string{"boolset", "boolsetvariant", "boolsetxtest", "methodtest", "methodxtest", "testdefer", "testfile", "testgoroutine", "testsleep", "testslog"} {
		t.Run(pkg, func(t *testing.T) {
			t.Parallel()
			analysistest.Run(t, dir, Analyzer, pkg)
		})
	}
	t.Run("testgoroutine facts", func(t *testing.T) {
		t.Parallel()
		// testgoroutine reaches this package through facts; Analyzer has none
		// to expect.
		analysistest.Run(t, dir, testGoroutineAnalyzer, "testgoroutine/dep")
	})
}
