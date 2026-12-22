// Copyright 2026 Marc-Antoine Ruel. All Rights Reserved. Use of this
// source code is governed by the Apache v2 license that can be found in the
// LICENSE file.

// idiomcheck CLI: singlechecker entry point, -fix and -json flags

// Command idiomcheck reports Go code that breaks the idiomcheck rules.
//
// Usage: idiomcheck [-fix] [-json] packages...
package main

import (
	"golang.org/x/tools/go/analysis/singlechecker"

	"github.com/maruel/idiomcheck"
)

func main() {
	singlechecker.Main(idiomcheck.Analyzer)
}
