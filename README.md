# standup

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go Reference](https://pkg.go.dev/badge/github.com/vivaswanth-kashyap/standup.svg)](https://pkg.go.dev/github.com/vivaswanth-kashyap/standup)
[![Release](https://img.shields.io/github/v/release/vivaswanth-kashyap/standup)](https://github.com/vivaswanth-kashyap/standup/releases)

Generate a standup report from your git activity — across every repo you care about, in one command. Optionally summarized by a local model (Ollama) or by Claude.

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
standup --format markdown        # emit markdown for pasting into Slack/Notion
standup --summarizer none        # skip LLM summaries for this run
```

### Flags

| Flag                  | Default                 | Description                                                           |
| --------------------- | ----------------------- | --------------------------------------------------------------------- |
| `--days`              | `1`                     | Number of days to look back                                           |
| `--path`              | current directory       | Root directory to scan recursively for git repos                      |
| `--author`            | `git config user.email` | Filter commits by author email                                        |
| `--summarize`         | `true`                  | Enable LLM summaries (requires `summarizer.provider` in config)       |
| `--summarizer`        | _(config)_              | Override provider for this run: `ollama`, `anthropic`, or `none`      |
| `--format`            | `terminal`              | Output format: `terminal` or `markdown`                               |
| `--allow-cloud-diffs` | `false`                 | Skip the one-time cloud-diff consent prompt (for CI, see below)       |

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
summarizer:
  provider: ollama
  model: qwen2.5:7b-instruct
  endpoint: http://localhost:11434
  include_diffs: true
```

| Key             | Type       | Description                                             |
| --------------- | ---------- | ------------------------------------------------------- |
| `watched_paths` | `[]string` | Root directories to scan. Each is walked recursively.   |
| `author`        | `string`   | Default git author email filter.                        |
| `days`          | `int`      | Default lookback window in days.                        |
| `summarizer`    | `object`   | Optional LLM summary config (see below). Omit to disable.|

When `watched_paths` is set, `standup` scans all of them unless `--path` is passed explicitly.

### LLM summaries

When the `summarizer` block is set, each repo gets a 2-4 bullet summary rendered above its commit list. The raw commits are always still shown beneath, so the summary never replaces the source of truth.

#### Summarizer config

| Key                     | Type     | Description                                                                   |
| ----------------------- | -------- | ----------------------------------------------------------------------------- |
| `provider`              | `string` | `ollama`, `anthropic`, or `none` (default — feature off).                     |
| `model`                 | `string` | Model name. For Ollama, e.g. `qwen2.5:7b-instruct`. For Anthropic, e.g. `claude-haiku-4-5-20251001`. |
| `endpoint`              | `string` | Provider endpoint. Defaults to `http://localhost:11434` for Ollama and `https://api.anthropic.com` for Anthropic. |
| `api_key_env`           | `string` | Env var to read the API key from (Anthropic only). Defaults to `ANTHROPIC_API_KEY`. |
| `include_diffs`         | `bool`   | Send per-commit diffs to the model. Much higher-quality summaries; costs tokens. |
| `diff_line_cap`         | `int`    | Per-commit diff line limit. Default `200`.                                    |
| `max_parallel`          | `int`    | Concurrent model calls. Default `3`.                                          |
| `timeout_seconds`       | `int`    | Per-repo timeout. Default `45`.                                               |
| `cloud_diffs_confirmed` | `bool`   | Set automatically after first consent (see Privacy).                          |

API keys are **never** read from config files — only from the env var named by `api_key_env`.

#### Ollama (local, recommended)

1. Install and start Ollama: <https://ollama.com>
2. Pull a model: `ollama pull qwen2.5:7b-instruct` (or `llama3.1:8b-instruct`).
3. `standup init`, choose `ollama`, accept the defaults.

Local summaries typically take several seconds to tens of seconds per repo, depending on model and hardware. Adjust `timeout_seconds` if yours are slower. `standup` prints `Summarizing N repos…` to stderr while it waits.

#### Anthropic (cloud)

1. `export ANTHROPIC_API_KEY=sk-...` in your shell.
2. `standup init`, choose `anthropic`.

The Anthropic provider uses the official Go SDK with up to 2 retries on transient errors (such as 429, 5xx and connection errors). The per-repo timeout (`timeout_seconds`) still bounds the total time, including retries.

#### Privacy: cloud + diffs

When `provider: anthropic` **and** `include_diffs: true`, the first run prompts:

```
Cloud summarization with diffs will send source code from N repos to anthropic.
Continue and remember this choice? [y/N]:
```

Answering `y` persists `cloud_diffs_confirmed: true` to the config; subsequent runs skip the prompt. Answering `n` drops diffs for that run only (subjects still go up).

For CI / non-TTY use, set `STANDUP_ALLOW_CLOUD_DIFFS=1` or pass `--allow-cloud-diffs`. Without those, a non-TTY invocation will always strip diffs and log a pointer to this flag.

#### Failure handling

Summarization failures are non-fatal and never block the report. If the provider is offline, the context window is too small, or a call times out, that repo just renders:

```
(summary unavailable: ollama offline — is `ollama serve` running?)
```

…above its commit list, and the rest of the report continues.

If diffs fail to fetch (with `include_diffs` on), a `warning: N diffs failed to fetch` line is printed to stderr. Those commits are summarized from their subjects alone, and the report still renders.

#### Cancelling

Press Ctrl-C while summaries are running to cancel them. In-flight calls stop right away, and the report still renders with what was collected: repos that finished keep their summaries, and the rest show `(summary unavailable: context canceled)`.

## Contributing

Contributions are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md). The project uses a standard Go layout:

```
cmd/standup        # cobra commands (root, init, consent)
internal/git       # repo discovery + git log + diff parsing
internal/summarize # LLM provider interface + Ollama/Anthropic clients
internal/ui        # lipgloss terminal + markdown renderers
internal/config    # viper-backed config loader + Save helper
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
