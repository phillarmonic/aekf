// Package mcpconfig describes the aekf memory MCP server for host
// installation: the server key, the binary hosts launch, and the embedded
// agent guidance. The generic installation mechanics live in
// github.com/phillarmonic/mcpinstall.
package mcpconfig

import (
	"embed"
	"io/fs"

	"github.com/phillarmonic/mcpinstall"
)

//go:embed guidance/*
var guidanceFS embed.FS

// Spec returns the aekf installation spec.
func Spec() mcpinstall.Spec {
	return mcpinstall.Spec{
		Name:                  "aekf",
		Command:               "aekf-mcp",
		Program:               "aekf",
		Marker:                "aekf",
		CursorRuleDescription: "Prefer AEKF memory MCP tools over shell equivalents.",
		Guidance:              fs.FS(guidanceFS),
	}
}
