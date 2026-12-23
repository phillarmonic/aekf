// Package journal opens per-agent AEKF journals, allocates namespaced ids,
// merges journals into a new document, and emits snapshots using compaction
// retention rules. Compacted writes include a RetentionReport and a trailing
// dropped-id comment block.
//
// Journals are append-only. Merge and snapshot always write a new document;
// they never edit an input line.
package journal
