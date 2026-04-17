# standup

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go Reference](https://pkg.go.dev/badge/github.com/vivaswanth-kashyap/standup.svg)](https://pkg.go.dev/github.com/vivaswanth-kashyap/standup)
[![Release](https://img.shields.io/github/v/release/vivaswanth-kashyap/standup)](https://github.com/vivaswanth-kashyap/standup/releases)

Generate a standup report from your git activity — across every repo you care about, in one command.

## Install

### Go

```sh
go install github.com/vivaswanth-kashyap/standup@latest
```

### Binary

Prebuilt binaries for macOS, Linux, and Windows are available on the [releases page](https://github.com/vivaswanth-kashyap/standup/releases).

## Usage

```sh
standup                          # commits from the last day, in the current directory
standup --days 7                 # look back a week
standup --path ~/code            # scan a different root
standup --author jane@acme.com   # report on someone else's commits
```

### Flags

| Flag       | Default                 | Description                                            |
| ---------- | ----------------------- | ------------------------------------------------------ |
| `--days`   | `1`                     | Number of days to look back                            |
| `--path`   | current directory       | Root directory to scan recursively for git repos       |
| `--author` | `git config user.email` | Filter commits by author email                         |

Flags always override values from the config file.

## Configuration

Run `standup init` to create a config file interactively:

```sh
standup init
```

This writes `~/.standup.yaml`:

```yaml
watched_paths:
  - /Users/you/code/work
  - /Users/you/code/personal
author: you@example.com
days: 1
```

| Key             | Type       | Description                                     |
| --------------- | ---------- | ----------------------------------------------- |
| `watched_paths` | `[]string` | Root directories to scan. Each is walked recursively. |
| `author`        | `string`   | Default git author email filter.                |
| `days`          | `int`      | Default lookback window in days.                |

When `watched_paths` is set, `standup` scans all of them unless `--path` is passed explicitly.

## Contributing

Contributions are welcome. The project uses a standard Go layout:

```
cmd/standup    # cobra commands
internal/git   # repo discovery + git log parsing
internal/ui    # lipgloss renderer
internal/config# viper-backed config loader
```

To get started:

```sh
git clone https://github.com/vivaswanth-kashyap/standup
cd standup
make test
make build
```

Please open an issue before starting a large change, and run `make test lint` before opening a PR.

## License

[MIT](LICENSE) © Vivaswanth Kashyap Madhusudhana
