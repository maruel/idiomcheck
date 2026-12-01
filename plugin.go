// Copyright 2026 Marc-Antoine Ruel. All Rights Reserved. Use of this
// source code is governed by the Apache v2 license that can be found in the
// LICENSE file.

// This file provides idiomcheck as a golangci-lint module plugin. Point
// .custom-gcl.yml at this module, build the linter with `golangci-lint custom`,
// and enable the linter named "idiomcheck" in .golangci.yml:
//
//	# .custom-gcl.yml
//	version: "2"
//	plugins:
//	  - module: github.com/maruel/idiomcheck
//	    import: github.com/maruel/idiomcheck
//	    path: ../idiomcheck
//
//	# .golangci.yml
//	version: "2"
//	linters:
//	  enable:
//	    - idiomcheck
//	  settings:
//	    custom:
//	      idiomcheck:
//	        type: module

package idiomcheck

import (
	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("idiomcheck", newPlugin)
}

// settings is empty; the linter has no options yet.
type settings struct{}

func newPlugin(conf any) (register.LinterPlugin, error) {
	if _, err := register.DecodeSettings[settings](conf); err != nil {
		return nil, err
	}
	return plugin{}, nil
}

type plugin struct{}

// BuildAnalyzers implements register.LinterPlugin.
func (plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{Analyzer}, nil
}

// GetLoadMode implements register.LinterPlugin.
func (plugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}
