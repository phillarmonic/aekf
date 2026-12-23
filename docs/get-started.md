---
description: "Install AEKF, run the staleness demo, create a journal, append a claim, check staleness, and connect the MCP server."
icon: lucide/terminal
---

# Get started with AEKF

This walkthrough takes you from a clean checkout to a lint-clean journal with one claim that goes stale when its cited file changes, then connects the MCP server to your coding agent. AEKF is [agent memory that knows when it's stale](index.md): an append-only format and Go toolset for coding agents and their developers.

## Prerequisites

- **Go 1.27 or newer**, the minimum declared in `go.mod`.
- **`xdrun`** (`drun`) for the repository demo.
- `shasum` (macOS) or `sha256sum` (Linux) to hash the file the journal cites.

## Install

From a checkout, install the CLI and MCP server into `$(go env GOPATH)/bin`:

```bash
git clone https://github.com/phillarmonic/aekf.git
cd aekf
go install ./cmd/aekf ./cmd/aekf-mcp
```

Make sure `$(go env GOPATH)/bin` is on your `PATH`, then check that the CLI answers:

```bash
aekf --help
```

Prebuilt `aekf` and `aekf-mcp` archives for Linux, macOS, and Windows (`amd64` and `arm64`) are attached to [GitHub Releases](https://github.com/phillarmonic/aekf/releases) with a `SHA256SUMS` manifest. Verify the archive, extract both binaries, and put them on your `PATH`. You can also install from the module path:

```bash
go install github.com/phillarmonic/aekf/cmd/aekf@latest
go install github.com/phillarmonic/aekf/cmd/aekf-mcp@latest
```

## Run the demo

In the checkout, run the sixty-second staleness demo:

```bash
xdrun demo
```

The task builds `aekf`, copies `examples/stale-demo/` to a temporary directory, and runs `aekf stale` before and after changing `SessionTimeout` in `session.go` from 30 to 45 minutes. Before the edit, `g1.c1`, `g1.c2`, and `g1.c3` are fresh. After it, the two session claims go stale through observation `g1.o1` while `g1.c3` stays fresh. The working tree stays clean because the copy lives outside Git history.

## Create a journal in a scratch directory

Open a new terminal so the installed binaries are on your `PATH`. Create a directory outside the checkout and a small source file to cite:

```bash
mkdir -p "$HOME/aekf-quickstart"
cd "$HOME/aekf-quickstart"
cat > cache.go <<'EOF'
package demo

import "time"

// CacheTTL is how long cache entries stay fresh.
const CacheTTL = 5 * time.Minute
EOF
```

Create a per-agent journal:

```bash
aekf journal new memory/g1.aekf -agent g1 -label quickstart
```

Fingerprint `cache.go` and append the subject, fingerprint, exploration, action, observation, and claim:

```bash
digest=$(shasum -a 256 cache.go | awk '{print $1}')
cat >> memory/g1.aekf <<EOF
@def|source|src1|repository
@subject|demo|v1|repo://example/quickstart
@fingerprint|demo|cache.go|sha256:$digest

E|g1.e1|g1|20261223T120000Z|done|Check the cache timeout
A|g1.a1|g1.e1|inspect|src1|cache.go|done
O|g1.o1|g1.e1|g1.a1|loc:cache.go#L6|The cache TTL is five minutes
C|g1.c1|g1.e1|g1.o1|Cache entries expire after five minutes|0.95|current
EOF
```

On Linux, replace `shasum -a 256` with `sha256sum`. `cat >>` only appends lines; never edit an earlier journal line.

## Check lint and staleness

The journal lints clean and its one claim is fresh:

```bash
aekf lint memory/g1.aekf
aekf stale -C . memory/g1.aekf
```

```text
memory/g1.aekf: ok
== stale: memory/g1.aekf ==
mode: fingerprint only
(no stale records)

Fresh claims: g1.c1
```

Now change the constant so the cited file no longer matches its fingerprint:

```bash
sed 's/5 \* time.Minute/15 * time.Minute/' cache.go > cache.go.tmp
mv cache.go.tmp cache.go
aekf stale -C . memory/g1.aekf
```

The report names `cache.go` with `hash mismatch` and marks the claim stale through its observation:

```text
== stale: memory/g1.aekf ==
mode: fingerprint only

Changed paths (1):
  [demo] cache.go (hash mismatch)

Stale records (3):
  g1.a1 A direct: cache.go hash mismatch
  g1.c1 C propagated via g1.o1: cache.go hash mismatch
    Cache entries expire after five minutes
  g1.o1 O direct: cache.go hash mismatch
    The cache TTL is five minutes

Affected claims: g1.c1
```

`aekf lint memory/g1.aekf` still passes after the edit because staleness is computed on read and never written onto a journal line.

## Connect the MCP server

The `aekf-mcp` binary you installed speaks the Model Context Protocol over stdio and uses the quickstart directory as its memory root. Run `command -v aekf-mcp` to find its absolute path, then point your MCP client at it:

```json
{
  "mcpServers": {
    "aekf": {
      "command": "/absolute/path/to/aekf-mcp",
      "args": ["-root", "/absolute/path/to/aekf-quickstart"]
    }
  }
}
```

Restart the client and ask your agent to query `memory_query` for cache timeout claims or append an observation to `memory/g1.aekf` with `memory_append`. `memory_query` and `memory_render` drop stale, disputed, and unverified claims unless `include_unsafe` is set, and `memory_stale` returns the freshness report with trust tiers and causes. The flags, all five tools, and the human-verification guard are documented on the [MCP server](mcp.md) page.

## Next steps

- [Examples](examples.md) holds the dogfooded explorations, the two-agent memory loop, and the staleness demo.
- [Format](format/encoding.md) covers AEKF/2 encoding, directives, records, journals, staleness, and trust.
- [CLI](cli.md) and [Go library](library.md) list every command and package.
- [Publish to OKF](guides/publish-to-okf.md) and [Import from OKF](guides/import-okf.md) exchange live knowledge with Open Knowledge Format v0.3.
