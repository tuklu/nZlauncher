# Contributing

Build, code layout, how to add a provider and the release steps are in
[docs/development.md](docs/development.md).

The short version:

- branch off `dev`, open the PR against `dev`
- conventional commits (`feat:`, `fix:`, `refactor:`, `docs:`,
  `chore:`, `test:`), one change per commit
- the PR title is a conventional commit too
- `go vet ./...`, `go build ./...` and `go test ./...` have to pass, CI checks them
- [CodeRabbit](https://coderabbit.ai) reviews every PR. Fix what it finds, or answer
  why not
- ask before adding a dependency
- if it can be a `providers.d` script instead of Go code, it probably
  should be. See [docs/plugins.md](docs/plugins.md)
- sharing a block? See [Share a block](docs/blocks.md#blocks-to-add)
- a change to the engine starts as an issue, see below
- be kind, see the [code of conduct](CODE_OF_CONDUCT.md)
- a security problem goes [here](SECURITY.md), not in an issue

## Changing the engine

The engine is what every launcher, block and plugin builds on, so a change
there is talked about before it's written:

1. Open an [issue](https://github.com/tuklu/nZlauncher/issues/new/choose) that
   says what goes wrong or what's missing.
2. When it gets the `accepted` label, write it.
3. Put `Fixes #<number>` in the PR's description.

This is for `internal/engine`, `internal/understand`, `internal/intent`,
`internal/action` and `internal/server`. CI checks it. If the label came after
the PR, edit the description to run the check again.

Everything else can be a PR right away: blocks, docs, themes, packages, the two
windows and support for a desktop.
