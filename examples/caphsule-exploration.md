# Caphsule exploration

Findings from exploring [caphsule](https://github.com/phillarmonic/caphsule) at
commit `f0e70e7`. This is the human-readable companion to
[`caphsule.aekf`](./caphsule.aekf), which encodes the same findings in AEKF/1.
Each finding is labelled as a directly observed fact (a cited line was read) or
an inference (reasoned from structure).

## Purpose

Caphsule is a standalone Go CLI that manages PHP runtimes, extensions, and
INI configuration on macOS and Linux, modeled after NVM. It uses Homebrew as the
runtime provider and installs extensions via Homebrew taps, PECL, and PIE. It
handles runtime switching through shims, project-local selection, diagnostics
(`doctor`), drift repair, and self-update. (Observed: `README.md` L1-L30.)

## Architecture

- Entry point `cmd/caphsule/main.go` calls `app.Run`, which builds a Cobra root
  command whose `PersistentPreRunE` initializes the CLI runtime. (Observed:
  `internal/cli/root.go` L13-L67.)
- Internal packages divide by responsibility: `cli` (commands), `activation`
  (shims), `state` (persistence), `phpruntime` (version parsing), `provider/brew`
  (Homebrew), `extension`, `lock`, `output`, `exitcode`. (Observed: `internal/`
  layout.)
- 75 Go files, roughly 17,500 lines. The largest units are
  `extension_commands.go` (1672), `provider/brew/provider.go` (1031), and
  `runtime_commands.go` (1000). (Observed: file sizes.)

## Domain model

- A runtime request is modeled as `Version`, `Variant`, `Request`, `Resolved`,
  and `Installed`. (Observed: `internal/phpruntime/runtime.go` L17-L62.)
- `RuntimeMetadata` persists version, variant, ownership, provider, paths, and
  ABI numbers (PHP API, Zend module and extension APIs). (Observed:
  `internal/state/runtime_metadata.go`.)
- `ExtensionInventory` tracks per-runtime extension state, compatibility, and
  source candidates. (Observed: `internal/state/extension_inventory.go`
  L1-L111.)
- Ownership is `managed`, `adopted`, or `external`; extension state has six
  values from `unavailable` to `builtin-enabled`. (Observed:
  `internal/domain/types.go` L8-L87.)
- A variant mismatch between requested and installed runtime raises
  `VariantMismatchError`. (Observed: `internal/phpruntime/runtime.go` L177-L192.)

## Persistence

- State lives under `CAPHSULE_HOME` (default `~/.caphsule`): YAML for runtime
  metadata, extension inventories, and manifests; JSON for selection state; text
  for lock PIDs and the local `.caphsule-version`. (Observed:
  `internal/state/layout.go` L25-L39.)
- Writes are atomic via temp file plus rename (`WriteYAMLAtomic`,
  `WriteFileAtomic`). (Observed: `internal/state`.)

## Runtime switching

- Shims are symlinks in the caphsule bin dir pointing at runtime binaries;
  selection precedence is flag, then env, then project-local, then active, then
  default. (Observed: `internal/activation/activation.go` L42-L83.)
- `caphsule init bash` prepends the caphsule bin dir to PATH. (Observed:
  `internal/cli/init_command.go`.)

## Error handling

- Thirteen exit codes map distinct error classes from runtime-not-found to
  configuration and version-conflict failures. (Observed:
  `internal/exitcode/exitcode.go` L1-L50.)
- Concurrency uses file-based exclusive locks with a PID staleness check.
  (Observed: `internal/lock/lock.go` L14-L75.)

## Open questions and risks

These are the risks the exploration could not fully resolve from code. They map
to hypotheses `h1`, `h2`, `h3` and next actions `n1`, `n2`, `n3` in the AEKF log.

1. Stale-lock recovery reads PIDs via `ps` or `tasklist`; PID reuse or a
   permission error could misidentify a live process and admit two concurrent
   runs, risking state corruption. (Evidence: `internal/lock/lock.go` L41-L75.)
2. Concurrent project `sync` can race: locks cover runtime operations but not
   the project manifest or per-project extension state. (Evidence:
   `internal/cli/sync_commands.go`.)
3. Manual edits to a caphsule-managed INI have no defined drift-recovery path,
   so a later repair or sync may fail. (Evidence: `internal/extension/config.go`
   L27-L56.)

## Conclusion

Caphsule is an NVM-style, file-state PHP toolchain manager over Homebrew. Runtime
switching is implemented with precedence-selected shims, and its main risk
surface is file-lock staleness and unlocked project sync.
