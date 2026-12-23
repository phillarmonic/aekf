# Exploration of the drun repository

Human-readable findings from a code walk of
[drun](https://github.com/phillarmonic/drun), pinned to commit `b4e9f36`. The
same findings are encoded in [`drun.aekf`](./drun.aekf); notes on how the format
performed are in [`drun-field-notes.md`](./drun-field-notes.md).

## What is drun?

drun is a semantic task automation language: an English-like DSL for describing
project workflows, plus an execution engine that runs them. It aims to replace ad
hoc shell scripts, large Makefiles, and fragmented automation with a readable,
reviewable, maintainable specification format. The language is called `drun`; the
CLI interpreter that executes `.drun` files is `xdrun`; and the default project
automation file is `.drun/spec.drun`.

## Tech stack

- Written in Go, module `github.com/phillarmonic/drun/v2`, requiring Go `1.26.5`.
- Current major version is 2.x (releases through v2.17.0).
- CLI framework: `spf13/cobra` v1.8.1.
- Notable dependencies: `yaml.v3`, `pelletier/go-toml/v2`, `golang.org/x/crypto`,
  `golang.org/x/term`, `mholt/archives`, `zalando/go-keyring`,
  `phillarmonic/SoloDB`, `phillarmonic/figlet`.
- Distributed as a single `xdrun` binary (about 20MB) via `install.sh` or
  `go install`. Editor support ships as a TextMate grammar
  (`drun.tmLanguage.json`) plus VS Code, JetBrains, and OpenVSX extensions.

## Architecture

The pipeline is a classic interpreter: source is tokenized, parsed to an AST,
planned, then executed.

- `cmd/xdrun/main.go` is the entry point. It builds `app.NewApp()` and calls
  `Execute()`.
- `cmd/xdrun/app/` (33 files) holds the Cobra CLI: flag handling, the task
  runner, shell completion, config, template init, git hooks, secrets, and skill
  installation.
- `internal/` holds the core across 31 packages. The key pipeline packages are
  `lexer` (indent-aware tokenizer), `parser` (AST builder), `ast` (node
  definitions), `engine` (execution) with sub-packages `executor`, `planner`,
  `interpolation`, `hooks`, and `includes`, and `domain` (task, statement,
  parameter, orchestration, project abstractions).
- Supporting packages include `builtins`, `provisioning`, `docker`, `shell`,
  `platform`, `detection`, `secrets`, `cache`, `remote`, `scm`, `gitpolicy`,
  `lsp`, and `make2drun`.

The execution flow for `xdrun hello` is: load `.drun/spec.drun`, lex, parse to a
`Program`, build an `ExecutionContext`, register tasks, resolve dependencies in
the planner, then run each statement through the executor, writing to
stdout/stderr and exiting 0 or 1.

## Domain model

- A `Task` (`internal/domain/task/task.go`) has a name, an optional mode (for
  example `ci` for buffered output), a description, typed parameters,
  dependencies, a body of statements, and platform constraints. A `Registry`
  manages registration and lookup, supports platform/selector variants, and
  preserves insertion order for `xdrun --list`.
- A `Parameter` (`internal/domain/parameter/`) is typed (string, number,
  boolean, list) with a default, required/optional status, and validation:
  type checks, numeric ranges, enum membership (`from [...]`), and patterns.
- `Statement` (`internal/domain/statement/statement.go`) is an interface with
  many concrete types: `Action`, `Shell`, `Variable`, `Conditional`, `Loop`,
  `Try`/`CatchClause`, `TaskCall`, `Docker`, `Git`, `HTTP`, `Download`,
  `FileValue`, `RequiresTools`, `Secret`, `OrchestrationService`, and more.
- The AST (`internal/ast/ast.go`) roots at `Program` (version, project, tasks,
  templates, orchestration), with `TaskStatement`, `ProjectStatement`,
  `Annotation` (decorators), and parameter nodes.

## The drun language

A `.drun` file opens with `version: 2.0`, an optional `project` block (tool
requirements, git policy), then `task` definitions. Highlights:

- Parameters: `requires $name`, `given $title defaults to "friend"`, with type
  hints (`as string`) and validation (`from [...]`, `matching`, numeric bounds).
- Actions: `info`, `step`, `success`, `warn`, `fail`, `echo`.
- Shell: `run "cmd"`, `run "cmd" attached` (interactive), `shell "cmd"`.
- Control flow: `if`/`when`/`otherwise`, `for each ... in ...` (optionally
  `in parallel`), `try`/`catch`/`finally`, `throw`, `break`, `continue`.
- Variables: `let`, `set`, interpolation with `{$var}` and `{function(args)}`.
- Advanced statements: docker, git, http, downloads, file operations, workdir.
- Decorators: `@platform("linux"|"mac"|"windows")`, `@os(...)`. An unannotated
  task in a family acts as the fallback after platform-specific variants.
- Templates (`template task`) generate tasks, and `orchestration` blocks manage
  multi-service stacks.

## CLI

Invocation is `xdrun [task] [k=v ...] [--flags]`. Task running supports
`--list`, `--dry-run`, and `--verbose`. Init supports `--init`, `--template`,
and template repos. Built-in subcommands are prefixed with `cmd:`:
`cmd:completion`, `cmd:from makefile`, `cmd:dump-env`, `cmd:link`, `cmd:lsp`,
`cmd:skill install`, `cmd:secret`, and `cmd:hook`. Debug flags (`--debug` with
`--tokens`, `--ast`, `--json`, `--plan`, `--full`) expose each interpreter
stage.

## Features

English-like syntax, a typed and validated parameter system, rich control flow,
shell integration with output capture, native Docker and Git operations, HTTP
calls, file operations, interpolation with builtins, task composition and
templates, multi-service orchestration, dry-run, platform-specific tasks, tool
provisioning with version management, git policy enforcement, secret management,
parallel execution, AI skill guidance per project, an LSP for IDE support,
Makefile conversion, caching, and remote includes from GitHub/HTTP/Drunhub.

## Testing and CI

There are 112 `*_test.go` files using the standard Go `testing` package, plus
e2e tests for provisioning and file-value workflows. CI is GitHub Actions. The
test workflow gates on a `govulncheck` vulnerability scan, then `golangci-lint`
v2.11.4, then a test matrix across ubuntu, macOS, and windows. The release
workflow runs the same vuln/lint/test chain before publishing cross-platform
binaries on `v*.*.*` tags. drun is self-hosted: its own `.drun/spec.drun` drives
its CI tasks.

## Size

About 289 Go files and roughly 69,435 lines of Go, 31 internal packages, 33 CLI
app files, and 75 example `.drun` files. The AST alone is about 2,386 lines. The
binary is about 20MB. Seven direct dependencies, 43 with transitives.

## Reading list

`README.md`, `cmd/xdrun/main.go`, `cmd/xdrun/app/cli.go`,
`internal/lexer/lexer.go`, `internal/parser/parser.go`,
`internal/engine/engine.go`, `internal/engine/executor/executor.go`,
`internal/domain/task/task.go`, `internal/domain/task/registry.go`,
`internal/domain/statement/statement.go`,
`internal/domain/parameter/parameter.go`,
`internal/engine/interpolation/interpolation.go`,
`internal/engine/planner/planner.go`, `internal/builtins/builtins.go`,
`.drun/spec.drun`, and `docs/docs/reference/language/overview.md`.
