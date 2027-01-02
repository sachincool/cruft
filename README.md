<h1 align="center">cruft</h1>

<p align="center"><b>Free up disk space on your Mac by cleaning what dev tools leave behind.</b></p>

<p align="center">
  <a href="https://github.com/sachincool/cruft/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/sachincool/cruft/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/sachincool/cruft/releases"><img alt="Release" src="https://img.shields.io/github/v/release/sachincool/cruft?display_name=tag"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
</p>

<p align="center">
  <img src="assets/demo.gif" alt="cruft lists caches with their sizes, one is unticked, and the rest is cleaned after one question" width="820">
</p>

## Install

```sh
brew install sachincool/tap/cruft
```

<sub>Or with Go: `go install github.com/sachincool/cruft/cmd/cruft@latest`</sub>

## Use

```sh
cruft              # pick what to clean
cruft run --all    # clean everything safe
cruft restore      # undo the last --safe run
```

Add `--dry-run` to only look, or `--safe` to keep deleted files for 7 days.

## Is it safe?

- **It asks first.** Nothing is deleted until you say yes.
- **It only touches known places.** Each cleaner has a fixed list of folders, and anything outside it is refused.
- **Risky things start unticked**, like AI models and Docker volumes that are slow or impossible to get back.
- **It skips tools you are using.** If Xcode is open, its cache stays.

The details are in the [safety model](docs/safety-model.md).

## More

<details>
<summary><b>What it cleans</b></summary>
<br>

| | |
|---|---|
| **JS / TS** | npm · pnpm · yarn · bun · deno · nvm |
| **Python** | pip · uv · conda · poetry · pipenv · pyenv |
| **JVM / Android** | gradle · gradle-wrapper · maven · sbt (Ivy) · Android SDK |
| **Apple / Swift** | Xcode DerivedData · archives · simulators · device support · caches · Swift PM · CocoaPods · Carthage |
| **Other languages** | cargo · Go module cache · Go build cache · gem · bundler · composer · flutter/pub · bazel · mise |
| **Infrastructure** | terraform · terragrunt · pulumi |
| **Containers** | docker · docker volumes · colima |
| **AI / ML** | ollama · huggingface |
| **Editors / tools** | VS Code · Cursor · Windsurf · JetBrains · playwright · puppeteer · prisma |
| **Game engines** | unity · godot |
| **macOS / cloud** | Homebrew · Library/Caches (chosen folders only) · Slack · Trash · AWS CLI |
| **Old projects** | `node_modules/` · `target/` · `build/` · `.build/` · `vendor/` · `dist/` in projects idle for 30 days, unless git tracks files in them |

It leaves Android emulators, installed language versions and your `~/.aws` credentials alone.

`cruft doctor` shows what it can clean on your Mac. `cruft explain npm` says what one cleaner deletes.

</details>

<details>
<summary><b>All options</b></summary>
<br>

| option | what it does |
|---|---|
| `--dry-run` | show what would be deleted, change nothing |
| `--safe` | keep deleted files for 7 days; skips Docker, Homebrew, Go caches and simulators, which can't be undone |
| `--yes` | don't ask; needed in scripts |
| `--include-risky` | also clean the risky ones |
| `--profile` | `conservative` (only quick re-downloads), `balanced` (default), `aggressive` (includes risky) |
| `--budget 5GB` | stop once this much is cleaned |
| `--stale-days 30` | how long a project must be idle before its build files count as old |
| `--search-root DIR` | where your projects live, if not in `~/code`, `~/projects`, `~/work`, `~/src` or `~/dev` |
| `--tombstone-days 7` | how long `--safe` keeps files |
| `--reclaim-snapshots=false` | keep local Time Machine snapshots; the freed space may then show up later |
| `--json` | machine-readable output ([format](docs/json-output.md)) |
| `--audit-dir DIR` | where the run logs go |
| `--max-parallel N` | how many cleaners run at once |

Other commands: `cruft last`, `cruft history`, `cruft list`, `cruft glossary`.

</details>

<details>
<summary><b>Use it in scripts</b></summary>
<br>

```sh
cruft run --all --yes
cruft run --all --dry-run --json | jq '.results[] | select(.bytes_freed > 0)'
```

Without a terminal, cruft refuses to delete unless you pass `--yes`.

</details>

<details>
<summary><b>Shell completions</b></summary>
<br>

```sh
source <(cruft completion zsh)      # add to ~/.zshrc
source <(cruft completion bash)     # add to ~/.bashrc
cruft completion fish | source      # fish
```

</details>

## Contributing

Adding a cleaner usually takes one small file. See [CONTRIBUTING.md](CONTRIBUTING.md).

[Watch the 30-second video](assets/cruft-promo.mp4) · macOS only · MIT license
