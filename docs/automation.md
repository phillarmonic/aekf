---
description: "Run the project checks, build the documentation, and find the code behind each tool."
icon: lucide/wrench
---

# Automation and repo layout

## drun (`xdrun`)

Spec: `.drun/spec.drun`. List tasks with `xdrun --list`. Parameters are
`key=value` (not flags). Agent notes: `.drun/ai/drun-basics.md`.

Project requires `go >= 1.27`, `gosec`, `govulncheck`, `golangci-lint`, and `uv`.

| Task | What it does |
| --- | --- |
| `default` | Points at `--list` |
| `install` | `go install ./cmd/aekf ./cmd/aekf-mcp` |
| `build` | `go build -o bin/aekf ./cmd/aekf` |
| `build-mcp` | `go build -o bin/aekf-mcp ./cmd/aekf-mcp` |
| `clean` | Remove `bin/aekf` and `bin/aekf-mcp` |
| `test` | `go test ./...` (`mode "ci"`) |
| `vet` | `go vet ./...` |
| `tidy` | `go mod tidy` |
| `ci-lint` | `golangci-lint run ./...` |
| `sec` | `gosec -exclude=G304,G703 ./...` then `govulncheck ./...` |
| `check` | vet + test |
| `fmt` | Fail if `gofmt` would change Go source. Run `golangci-lint fmt` to format. |
| `docs-check` | Test the checker and verify navigation, descriptions, headings, local links, and that every fenced language has a custom fence |
| `deps-check` | Enforce ownership rules for Go package imports |
| `docs:build` | Build the Zensical site in strict mode |
| `docs` | Run `docs-check` and `docs:build` |
| `prepare-release` | Promote `docs/changelog.md` to a version, align `internal/version/version.go`, `pyproject.toml`, `uv.lock`, and the project version, then run `ci` |
| `release-notes` | Write `build/release-notes.md` from the promoted changelog section for a version |
| `pack` | Cross-compile `aekf` and `aekf-mcp` for Linux, macOS, and Windows on `amd64` and `arm64`, write archives and sorted `SHA256SUMS` into `dist/`, and smoke-test the host archive |
| `ci` | Run formatting, docs, dependency, lint, test, security, build, example, staleness demo, hero card drift, memory-loop, and OKF round-trip checks with a verdict per step |
| `lint` | CLI lint; `file` defaults to caphsule |
| `parse` | CLI parse; same default file |
| `tokens` | CLI tokens; `file` and `enc` (default `cl100k_base`) |
| `stale` | CLI stale; `file` and `dir` (default `.`) |
| `journal-new` | CLI `journal new`; requires `path` and `agent` |
| `merge` | CLI merge; requires `files` and `out` |
| `index-build` | CLI `index build`; `files` required, `db` optional |
| `query` | CLI `query`; `files` optional, `type` optional |
| `render` | CLI `render`; `file` optional, `budget` optional |
| `embed` | CLI `embed -mock`; `files` and `db` optional |
| `query-semantic` | CLI `query -mock -semantic`; requires `text` |
| `bench` | Run `go run ./tools/benchreport` to regenerate `bench/results` and `docs/performance.md` |
| `memory-loop` | Merge and compare the example, then index, embed, query, and check freshness in a per-run temporary directory |
| `demo` | Copy the stale-demo example to a per-run temporary directory, edit `session.go`, and compare both stale reports with the golden files |
| `herocard` | Run the staleness demo and regenerate `docs/assets/hero-light.svg` and `docs/assets/hero-dark.svg` |
| `herocard-check` | Fail when either committed hero card differs from the demo output |
| `okf-roundtrip` | Export the memory-loop example to OKF and import it back to a lint-clean journal in a per-run temporary directory |
| `mcp` | Run `aekf-mcp` over stdio. The `root` defaults to `.`. |
| `mcpdev` | Run the MCP interface test suite |
| `example` | lint + tokens on caphsule |

`AGENTS.md`: run `xdrun ci` when implementing features. Split new code by
domain (does not apply to example `.aekf` files).

## GitHub Actions

Three workflows live under `.github/workflows/`. They use `master` as the
default branch and pin every tool version.

| Workflow | Trigger | What it does |
| --- | --- | --- |
| `ci.yml` | Pushes to `master`, ready pull requests, manual dispatch | Runs `xdrun ci` on Ubuntu, macOS, and Windows with Go `1.27` (newest patch), `uv`, `xdrun`, `mcpdev`, `golangci-lint`, `gosec`, and `govulncheck`. Draft pull requests are skipped and superseded runs are cancelled. |
| `docs.yml` | Pushes that change `docs/**`, `zensical.toml`, `pyproject.toml`, or `uv.lock`; manual dispatch | Builds the site strictly and deploys GitHub Pages from `master`. Deployments are serialized and never cancelled. |
| `release.yml` | Tags matching `v*`; manual dispatch | `verify` runs `xdrun ci` with read-only permissions. On a tag, `publish` alone gets `contents: write`, builds every platform archive with `scripts/pack_release.py` on one Ubuntu runner, writes the release body from the promoted changelog section, and publishes the archives plus `SHA256SUMS` with `softprops/action-gh-release`. |

The Go language floor in `go.mod` is `1.27`, without a patch. Workflows run the
newest `1.27` patch with `check-latest: true`, while the README and installation
docs state the floor. `.gitattributes` normalizes tracked text to LF so the
formatting check passes on Windows checkouts.

### Release procedure

1. Run `xdrun prepare-release version=0.1.0` (or your chosen version). It
   promotes the changelog, updates the version sites, and runs `xdrun ci`.
2. Review the diff, commit it on `master`, and tag the commit, for example
   `git tag -a v0.1.0 -m "v0.1.0"`.
3. Push `master` and the tag after approval. The release workflow verifies the
   tagged commit again, packs `aekf` and `aekf-mcp` for every platform, writes
   `build/release-notes.md` from the changelog section with
   `xdrun release-notes version=0.1.0`, and publishes the release with its
   archives and `SHA256SUMS`.
4. A published tag is immutable. Ship a new patch or prerelease instead of
   moving it.

There is no `site_url` change needed here: `zensical.toml` already points at
GitHub Pages at `phillarmonic.github.io/aekf`.

## Zensical

- Config: `zensical.toml`
- Pages: `docs/`
- Dev deps: `pyproject.toml` group `dev` (`zensical`, `zensical-glossary`)
- Python: `.python-version` / `requires-python >= 3.12`
- Build output: `site/` (gitignored)
- `main.py` is a leftover `Hello from aekf!` stub, not a docs macro module

Preview: `uv sync --group dev && uv run zensical serve`. Production build: `uv run zensical build --clean`; output is `site/` (gitignored).

## Other tree notes

| Path | Role |
| --- | --- |
| `cmd/aekf/` | CLI |
| `cmd/aekf-mcp/` | MCP stdio server |
| `aekf/` | Library |
| `examples/` | Dogfooded explorations, the two-agent memory loop, and the staleness demo |
| `bench/` | Staleness accuracy corpus and committed benchmark results |
| `docs/` | Zensical documentation site source |
| `tools/benchreport/` | Regenerates `bench/results/` and `docs/performance.md` |
| `tools/herocard/` | Renders the README hero cards from the staleness demo output |
| `tools/stale-demo.sh` | Runs the staleness demo in a temporary copy and compares golden output |
| `tools/memory-loop.sh` | Merges, indexes, embeds, queries, and checks freshness of the memory-loop example |
| `tools/okf-roundtrip.sh` | Exports the memory-loop example to OKF and imports it back to a lint-clean journal |
| `SPECIFICATION.md`, `AEKF.compact.md` | Format specs |
| `README.md` | Repo entry |
| `LICENSE` | MIT |
| `.gitignore` | Includes `/bin/`, `site`, `.venv`, `.cache`, `graphify-out`, `data/*` |
| `.github/copilot-instructions.md` | drun-basics pointer for Copilot |
| `.cursor/rules/drun-basics.mdc` | Same for Cursor |
| `.codex/skills/drun-basics/` | Codex copy of drun-basics |
