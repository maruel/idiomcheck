# File index

Generated from first-line comments by `scripts/update_agents_file_index.py`. Do not edit below the heading.

- `.custom-gcl.yml`: Build the golangci-lint binary with the shared project linters.
- `.github/workflows/ci.yml`: Run tests and linters on pushes, pull requests, and automation requests.
- `.github/workflows/release-start.yml`: Publish the Go module through the shared maruel/release workflow after push CI.
- `.golangci.yml`: Static analysis and formatting rules for the Go code.
- `AGENTS.md`: idiomcheck
- `Makefile`: Fix, verify, and test the Go linter and its file index.
- `README.md`: idiomcheck
- `RELEASE_NOTES.md`: Pending idiomcheck release notes
- `boolset.go`: Rule boolset: map[K]bool variables whose every stored value is true.
- `cmd/idiomcheck/main.go`: idiomcheck CLI: singlechecker entry point, -fix and -json flags
- `idiomcheck.go`: Analyzer: rule list, testhelper, testdefer, testsleep, testslog, methodtest, consttype checks
- `idiomcheck_test.go`: Tests for each idiomcheck rule over the packages in testdata/src.
- `plugin.go`: This file provides idiomcheck as a golangci-lint module plugin. Point
- `plugin_test.go`: Tests for golangci-lint plugin registration.
- `pyproject.toml`: Locked Python development tools and repository script checks.
- `scripts/check-staged.sh`: Checks that the staged snapshot has a current file index.
- `scripts/install-git-hooks.sh`: Configures this checkout to run the repository's versioned Git hooks.
- `scripts/lint_binaries.py`: Lint git-tracked files for unexpected binary data and executable files.
- `scripts/update_agents_file_index.py`: AGENTS_INDEX.md generation, first-line topic validation
- `testfile.go`: Rule testfile: test files not named after their source file and package.
- `testgoroutine.go`: Rule testgoroutine: FailNow and SkipNow calls off the test goroutine.
