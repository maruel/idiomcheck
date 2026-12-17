// Copyright 2026 Marc-Antoine Ruel. All Rights Reserved. Use of this
// source code is governed by the Apache v2 license that can be found in the
// LICENSE file.

// Tests for golangci-lint plugin registration.

package idiomcheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/golangci/plugin-module-register/register"
)

func TestRegistered(t *testing.T) {
	t.Parallel()
	newPlugin, err := register.GetPlugin("idiomcheck")
	if err != nil {
		t.Fatal(err)
	}
	p, err := newPlugin(map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if p.GetLoadMode() != register.LoadModeTypesInfo {
		t.Fatalf("got %q", p.GetLoadMode())
	}
	analyzers, err := p.BuildAnalyzers()
	if err != nil {
		t.Fatal(err)
	}
	if len(analyzers) != 1 || analyzers[0] != Analyzer {
		t.Fatalf("got %+v", analyzers)
	}
	if _, err := newPlugin(map[string]any{"nope": 1}); err == nil {
		t.Fatal("expected an error on unknown settings")
	}
}

// TestNolint runs golangci-lint built with the plugin on testdata/nolint,
// which holds one violation of each rule; the testgoroutine one needs a fact
// of package fixture/check. Its reasoned //nolint:idiomcheck
// directives suppress every rule and satisfy nolintlint, which rejects them
// without a reason; without them, each rule is reported once.
func TestNolint(t *testing.T) {
	t.Parallel()
	bin := filepath.Join(t.TempDir(), "gcl")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./testdata/gcl/main.go") //nolint:gosec // bin is in the test's temporary directory.
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	fixture := os.DirFS("testdata/nolint")
	lint := func(t *testing.T, directive *regexp.Regexp, repl string) (string, error) {
		dir := t.TempDir()
		if err := os.CopyFS(dir, fixture); err != nil {
			t.Fatal(err)
		}
		if directive != nil {
			for _, name := range []string{"fixture.go", "fixture_test.go"} {
				path := filepath.Join(dir, name)
				src, err := os.ReadFile(path) //nolint:gosec // A fixture copy in the test's temporary directory.
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, directive.ReplaceAll(src, []byte(repl)), 0o600); err != nil { //nolint:gosec // Same fixture copy.
					t.Fatal(err)
				}
			}
		}
		cmd := exec.CommandContext(t.Context(), bin, "run", "--show-stats=false", "--output.text.path=stdout", "./...")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOLANGCI_LINT_CACHE="+t.TempDir(), "GOFLAGS=")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	t.Run("suppressed", func(t *testing.T) {
		t.Parallel()
		if out, err := lint(t, nil, ""); err != nil || out != "" {
			t.Fatalf("got %v:\n%s", err, out)
		}
	})
	t.Run("reported", func(t *testing.T) {
		t.Parallel()
		out, err := lint(t, regexp.MustCompile(`\s*//nolint:idiomcheck // .*`), "")
		if err == nil {
			t.Fatalf("expected issues:\n%s", out)
		}
		var rules []string
		issue := regexp.MustCompile(`^fixture(?:_test)?\.go:\d+:\d+: (\w+): .* \(idiomcheck\)$`)
		for line := range strings.Lines(out) {
			if m := issue.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
				rules = append(rules, m[1])
			}
		}
		slices.Sort(rules)
		want := []string{ruleBoolSet, ruleMethodTest, ruleTestDefer, ruleTestGoroutine, ruleTestHelper, ruleTestSleep}
		if !slices.Equal(rules, want) {
			t.Fatalf("got rules %v, want %v:\n%s", rules, want, out)
		}
	})
	t.Run("unexplained", func(t *testing.T) {
		t.Parallel()
		out, err := lint(t, regexp.MustCompile(`(//nolint:idiomcheck) // .*`), "$1")
		if n := strings.Count(out, "(nolintlint)"); err == nil || n != 6 {
			t.Fatalf("got %d nolintlint issues, %v:\n%s", n, err, out)
		}
	})
}
