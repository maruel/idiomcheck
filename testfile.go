// Copyright 2026 Marc-Antoine Ruel. All Rights Reserved. Use of this
// source code is governed by the Apache v2 license that can be found in the
// LICENSE file.

// Rule testfile: test files not named after their source file and package.

package idiomcheck

import (
	"go/ast"
	"go/build"
	"go/build/constraint"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// externalSuffix ends the stem of the test files in an external test package.
const externalSuffix = "_external"

// testFile is a _test.go file and the name of the source file it covers.
//
// The package clause decides what the _external suffix means: in package foo,
// a_external_test.go covers a_external.go; in package foo_test, it covers a.go.
//
// Its neighbors are looked up on disk: the pass of an external test package
// does not list the package's sources.
type testFile struct {
	file *ast.File
	// path is the path of the test file.
	path string
	// stem is path without its _test.go suffix.
	stem string
}

// diagnostic returns the testfile diagnostic, or false when the file is
// accepted. Examples cover the package, not one source.
func (f *testFile) diagnostic() (analysis.Diagnostic, bool) {
	if filepath.Base(f.stem) == "example" || f.isConstrained() {
		return analysis.Diagnostic{}, false
	}
	stem := f.stem
	external := strings.HasSuffix(f.file.Name.Name, "_test")
	if external {
		stem = strings.TrimSuffix(stem, externalSuffix)
	}
	base := filepath.Base(f.path)
	var msg string
	switch {
	case hasSource(stem) && (!external || stem != f.stem):
		return analysis.Diagnostic{}, false
	case external && hasSource(f.stem):
		want := f.stem + externalSuffix + "_test.go"
		msg = base + " is in package " + f.file.Name.Name + "; "
		if exists(want) {
			msg += "move its tests to " + filepath.Base(want)
		} else {
			msg += "rename it " + filepath.Base(want)
		}
	default:
		msg = base + " has no " + filepath.Base(stem) + ".go; move each test to the _test.go file of the source it covers"
	}
	return diagnostic(ruleTestFile, f.file.Package, f.file.Name.End(), msg), true
}

// isConstrained reports whether a //go:build line or a file name such as
// foo_linux_test.go restricts the builds the file is part of. Its tests cannot
// merge into an unconstrained file.
func (f *testFile) isConstrained() bool {
	for _, g := range f.file.Comments {
		for _, c := range g.List {
			if c.Pos() < f.file.Package && constraint.IsGoBuild(c.Text) {
				return true
			}
		}
	}
	// A context without GOOS and GOARCH rejects every name carrying one. The
	// stub content leaves the name as the only criterion.
	ctx := build.Context{OpenFile: func(string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("package p\n")), nil
	}}
	match, err := ctx.MatchFile(filepath.Split(f.path))
	return err == nil && !match
}

// hasSource reports whether the source file stem.go exists.
func hasSource(stem string) bool {
	return exists(stem + ".go")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
