// Package okf reads and writes Open Knowledge Format (OKF) v0.3 bundles.
//
// A bundle is a directory tree of Markdown files with YAML frontmatter.
// Package okf walks a bundle without leaving its root, parses concept
// documents into typed values, records tolerated defects as findings, and
// keeps unknown frontmatter keys for callers that report or round-trip them.
package okf
