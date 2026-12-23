package main

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/phillarmonic/aekf/internal/tools"
	"github.com/phillarmonic/aekf/internal/version"
)

const serverName = "aekf-mcp"

func newServer(mem *Memory) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: serverName, Version: version.Version}, nil)
	mcp.AddTool(s, &mcp.Tool{
		Name:        tools.MemoryQuery,
		Description: "Structural query over the AEKF SQLite catalog (already-explored plus freshness and computed trust tiers). Optional semantic cosine rank and min_trust tier filter. Drops disputed, stale, and unverified claims unless include_unsafe is true. Never edits AEKF files.",
	}, mem.memoryQuery)
	mcp.AddTool(s, &mcp.Tool{
		Name:        tools.MemoryRender,
		Description: "Emit a lean AEKF context pack from one file under the memory root. Drops disputed, stale, and unverified claims unless include_unsafe is true. Does not edit the source.",
	}, mem.memoryRender)
	mcp.AddTool(s, &mcp.Tool{
		Name:        tools.MemoryAppend,
		Description: "Append one data line to a journal after linting the candidate document. Refuses invalid records and refuses human: verifies edges unless started with -allow-human-verification. Never rewrites existing lines.",
	}, mem.memoryAppend)
	mcp.AddTool(s, &mcp.Tool{
		Name:        tools.MemoryStale,
		Description: "Computed freshness, expired causes, and trust tiers for one AEKF file. Does not write files.",
	}, mem.memoryStale)
	mcp.AddTool(s, &mcp.Tool{
		Name:        tools.MemoryMerge,
		Description: "Merge journals into a new output file. Never edits inputs. Refuses to overwrite an existing path.",
	}, mem.memoryMerge)
	return s
}
