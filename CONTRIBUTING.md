# Contributing

Thanks for your interest in contributing to `standup`. This doc covers the
basics for getting your change reviewed and merged.

## Prerequisites

- Go 1.24 or newer
- `git`
- [`golangci-lint`](https://golangci-lint.run/usage/install/) (for `make lint`)

## Development workflow

Clone and get set up:

```sh
git clone https://github.com/vivaswanth-kashyap/standup
cd standup
go mod download
```

Common tasks, all via the `Makefile`:

```sh
make build        # build ./bin/standup
make install      # install into $GOBIN
make test         # go test ./... -race -count=1
make lint         # golangci-lint run ./...
make tidy         # go mod tidy
```

Before opening a PR, please run:

```sh
make test lint
```

## Pull requests

- Open an issue before starting anything non-trivial so we can align on the
  approach — it's easier to agree on direction before code is written.
- Keep PRs focused. One change per PR makes review tractable.
- Include tests for new behavior. The existing tests in `internal/git` and
  `internal/ui` are good reference points for style.
- Commit messages: follow [Conventional Commits](https://www.conventionalcommits.org/)
  where reasonable (`feat:`, `fix:`, `docs:`, `refactor:`, `test:`). The
  release changelog is generated from these.

## Project layout

```
cmd/standup      # cobra CLI entry points
internal/git     # repo discovery + git log parsing
internal/ui      # lipgloss renderer
internal/config  # viper-backed config loader
```

## Releasing

Releases are cut by pushing a `v*` tag. GitHub Actions (`.github/workflows/release.yml`)
runs GoReleaser, which builds cross-platform binaries and publishes a GitHub release.

## License

By contributing you agree that your contributions will be licensed under the
[MIT License](LICENSE).
