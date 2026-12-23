---
description: "Build and test AEKF and update its format and tool documentation."
icon: lucide/list-checks
---

# Working on AEKF

Repo automation (`xdrun` tasks, layout) is listed under
[Automation](automation.md).

## Specs first

`SPECIFICATION.md` and `AEKF.compact.md` change in the same change as (or
before) the code that implements them. Keep the two files in sync.

## Specs and this site

| File | Role |
| --- | --- |
| [`SPECIFICATION.md`](https://github.com/phillarmonic/aekf/blob/master/SPECIFICATION.md) | Full human-readable format definition |
| [`AEKF.compact.md`](https://github.com/phillarmonic/aekf/blob/master/AEKF.compact.md) | Token-efficient reference for LLM context |
| This site (`docs/`) | Format, CLI, library, MCP, examples, automation, and project reference |

If a page here disagrees with the spec files, the spec files win. Keep all
three in sync when the format changes.

## Document as you go

When a feature ships, update this Zensical site in the same change:

- User-facing behavior
- CLI or MCP surfaces
- Anything an agent needs to use the feature

Keep site pages aligned with the spec files. Do not defer documentation to a
later change unless the change is explicitly docs-only.

Add a focused page (or section) under `docs/` and register it in
`zensical.toml` `nav` when it is a new surface. Do not dump unrelated features
into one file.

## Commit

Write a commit that explains **why** the change exists. Use an imperative
subject under 72 characters, and leave out trailers, `Co-authored-by` lines,
generated-by signatures, and emoji.

## Other rules

- One domain package per feature (`aekf/stale`, `aekf/journal`, `aekf/index`,
  `aekf/embed`, `cmd/aekf-mcp`). Split by domain; no walls of code in a
  single file.
- Run `xdrun ci` before opening a pull request. `examples/*.aekf` must lint
  clean.
- No tool mutates an existing AEKF line. Corrections append superseding
  records; compaction and merge write new documents.
