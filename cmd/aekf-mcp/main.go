// Command aekf-mcp serves AEKF memory over the Model Context Protocol (stdio).
//
// Usage:
//
//	aekf-mcp [-root DIR] [-db PATH] [-allow-human-verification]
//
// Tools: memory_query, memory_render, memory_append, memory_stale, memory_merge.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var errHelp = errors.New("help")

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, errHelp) {
			usage()
			return
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := parseConfig(args)
	if err != nil {
		return err
	}
	mem, err := openMemory(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = mem.Close() }()
	return newServer(mem).Run(context.Background(), &mcp.StdioTransport{})
}

func usage() {
	fmt.Fprint(os.Stderr, `aekf-mcp - AEKF memory over MCP (stdio)

Usage:
  aekf-mcp [-root DIR] [-db PATH] [-allow-human-verification]

Options:
  -root DIR                    memory root; tool paths must stay inside it (default: AEKF_MEMORY_ROOT or cwd)
  -db PATH                     SQLite catalog (default: {root}/.aekf/index.sqlite)
  -allow-human-verification    permit memory_append to write verifies edges from human: actors (off by default)

Tools:
  memory_query    structural query (optional semantic rank); drops unsafe claims by default
  memory_render   lean context pack from one file under the root
  memory_append   lint-gated journal append (never rewrites lines)
  memory_stale    computed freshness report
  memory_merge    merge journals into a new file

Exit codes: 0 ok, 1 failure.
`)
}
