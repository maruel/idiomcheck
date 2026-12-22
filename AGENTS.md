# idiomcheck

Install Go, Python 3.12 or later and uv. Run scripts with `python3` and ruff with `uv run --locked`.

Go idiom checker and golangci-lint plugin. Run `make fix`, `make verify`, and `make test` after changes; `make fix` also refreshes the file index.

When a change affects linter or plugin users, record the outcome and any upgrade
steps in [RELEASE_NOTES.md](RELEASE_NOTES.md) in the same change.

Mandatory: Run `make git-hooks` to install git hooks before making any change.

Each rule's analyzer test lives in `testdata/src/<rule>`; `testhelper_test.go.golden` holds the file after its suggested fixes. `TestNolint` builds golangci-lint with the plugin from `testdata/gcl` and lints the `testdata/nolint` module.

## File index

[AGENTS_INDEX.md](AGENTS_INDEX.md) maps source files to their topics; nested
`AGENTS_INDEX.md` files cover large subdirectories. Read it to choose which files to open
before you list directories or search the repository.
