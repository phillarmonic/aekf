// Package tools names the MCP tools aekf-mcp advertises. It is the single
// source the embedded guidance files are checked against, so a new tool cannot
// ship without updating the agent instructions.
package tools

// Advertised tool names, in workflow order.
const (
	MemoryQuery  = "memory_query"
	MemoryRender = "memory_render"
	MemoryAppend = "memory_append"
	MemoryStale  = "memory_stale"
	MemoryMerge  = "memory_merge"
)

// Names returns every advertised tool name in workflow order.
func Names() []string {
	return []string{MemoryQuery, MemoryRender, MemoryAppend, MemoryStale, MemoryMerge}
}
