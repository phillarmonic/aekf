# Working on AEKF

Run `xdrun ci` before submitting changes. Run the relevant narrow task first. See [Automation](docs/automation.md) for the task list.

- `aekf/` owns parsing, validation, and pure projections.
- `aekf/stale/` checks Git and cited files. `aekf/journal/` writes journals and snapshots. `aekf/index/` owns the SQLite catalog.
- `aekf/embed/` owns embedding and similarity search. `aekf/okf/` is the package for OKF interchange and the only owner of Go YAML imports.
- `cmd/aekf/` and `cmd/aekf-mcp/` connect input and output to the library. Put each CLI command and MCP tool in its own file.
- `docs/` contains the user reference. Give each page one H1, a frontmatter description, and a navigation entry in `zensical.toml`.

Format changes update [SPECIFICATION.md](SPECIFICATION.md), [AEKF.compact.md](AEKF.compact.md), the relevant docs page and the validator and fixture in the same commit. Preserve support for existing AEKF documents. Append new records to journals and compute freshness and trust on read. Write exports and merge results to new paths.

<!-- repertoire:drun:agents:drun-guidance:start -->
## drun

Load and follow the installed `drun` skill whenever drun, xdrun, or any `.drun`
path appears — `.drun/spec.drun`, `.drun/scripts/...`, an `xdrun` command, a
task in a drun spec — and whenever the request is phrased as adding, changing,
or running a repository task, whatever the task itself does. Load it before
editing automation or suggesting commands, not after. It covers how to add and
change tasks and how a task's step should run.

Drun is the language (files end in `.drun`); `xdrun` is the CLI that runs it.
Run tasks with `xdrun <task>`, never `drun <task>`.
<!-- repertoire:drun:agents:drun-guidance:end -->

<!-- repertoire:graphify:agents:agents-guidance:start -->
## graphify

This repository uses Graphify. For codebase questions, load and follow the installed `graphify` skill when `graphify-out/graph.json` exists. When the user invokes `/graphify`, load that skill first.
<!-- repertoire:graphify:agents:agents-guidance:end -->

<!-- repertoire:mcpdev:agents:mcpdev-guidance:start -->
## mcpdev

When a task involves inspecting, linting tool schemas, calling, snapshotting,
diffing, scenario-testing, or watching an MCP server, load and follow the
installed `mcpdev` skill before hand-rolling a client. Drive the `mcpdev` CLI
and branch on its exit classes instead of parsing its output.
<!-- repertoire:mcpdev:agents:mcpdev-guidance:end -->
