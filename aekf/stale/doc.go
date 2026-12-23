// Package stale computes AEKF record freshness from cited paths, git +
// fingerprint change detection (union; Config.PinOnly keeps the git pin
// alone inside a work tree), and relation-graph propagation.
//
// Labels are query-time only. The engine never rewrites an AEKF line.
package stale
