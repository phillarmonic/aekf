// Command aekf parses, lints, and analyzes AEKF documents.
//
// Usage:
//
//	aekf lint   [-json] [-with FILE] [file...]        validate documents (stdin if no file)
//	aekf tokens [-enc NAME] [file...]  report token usage
//	aekf parse  [file]           emit parsed records as JSON
//	aekf risks  [-json] [file]   extract the risk register (H/sev + N + open Q)
//	aekf subjects [-json] [file] per-subject breakdown of a document
//	aekf stale  [-json] [-C dir] [-rev REV] [-pin-only] [file]  computed freshness report
//	aekf journal new PATH -agent ID [-label TEXT]   create a per-agent journal
//	aekf merge  [-at STAMP] [-full] [-source ID] [-keep TYPES] [-explain] [-json] [-no-batch] [-keep-fingerprints] -o OUT file...
//	                                                merge journals into a new document
//	aekf export okf -o OUT [-C dir] [-include-skipped] [-title TEXT] [-description TEXT] [-license SPDX] file
//	                                                write a deterministic OKF v0.3 bundle from live knowledge
//	aekf import okf -o OUT [-agent ID] bundle               write a new AEKF journal from an OKF bundle
//	aekf verify JOURNAL RECORD -as human:NAME [-at STAMP]  append an independent verification
//	aekf index build [-db PATH] [-json] file...     rebuild the SQLite catalog
//	aekf query  [-db PATH] [-json] [-semantic TEXT] [-no-cache] [-overlaps PATTERN] [file...]  structural + optional semantic query
//	aekf render [-budget N] [-focus-path PATTERN] [-json] [file]  lean context pack (Section 14)
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/phillarmonic/aekf/internal/mcpconfig"
	"github.com/phillarmonic/aekf/internal/version"
	"github.com/phillarmonic/mcpinstall/cli"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	// The install family registers aekf-mcp with host configurations and writes
	// agent guidance. It shares the CLI package with the MCP tooling build so
	// both binaries describe the same supported hosts.
	if isInstallCommand(cmd) {
		cli.Version = version.Version
		os.Exit(cli.Run(mcpconfig.Spec(), os.Args[1:], os.Stdout, os.Stderr))
	}

	var err error
	switch cmd {
	case "lint":
		err = cmdLint(args)
	case "tokens", "stats":
		err = cmdTokens(args)
	case "parse":
		err = cmdParse(args)
	case "risks":
		err = cmdRisks(args)
	case "subjects":
		err = cmdSubjects(args)
	case "hints":
		err = cmdHints(args)
	case "stale":
		err = cmdStale(args)
	case "journal":
		err = cmdJournal(args)
	case "merge":
		err = cmdMerge(args)
	case "export":
		err = cmdExport(args)
	case "import":
		err = cmdImport(args)
	case "verify":
		err = cmdVerify(args)
	case "index":
		err = cmdIndex(args)
	case "query":
		err = cmdQuery(args)
	case "render":
		err = cmdRender(args)
	case "embed":
		err = cmdEmbed(args)
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// isInstallCommand reports whether cmd belongs to the host-installation and
// guidance CLI rather than the document tooling.
func isInstallCommand(cmd string) bool {
	switch cmd {
	case "install", "uninstall", "install-guidance", "uninstall-guidance", "global-guidance", "hosts", "version":
		return true
	default:
		return false
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `aekf - Agent Exploration Knowledge Format tool

Usage:
  aekf lint   [-json] [-with FILE] [file...]
                                        validate documents (stdin if none)
  aekf tokens [-enc NAME] [file...]     token usage analysis
  aekf parse  [file]                    emit parsed records as JSON
  aekf risks  [-json] [file]            extract the risk register
  aekf subjects [-json] [file]          per-subject breakdown of a document
  aekf hints  [-min N] [-json] [file]   suggest loc:/sym: promotions and root: abbreviations
  aekf stale  [-json] [-C dir] [-rev REV] [-pin-only] [file]
                                        computed freshness (git + fingerprint union)
  aekf journal new PATH -agent ID [-label TEXT]
                                        create an empty per-agent journal file
  aekf merge  [-at STAMP] [-full] [-source ID] [-keep TYPES] [-explain] [-json] [-no-batch] [-keep-fingerprints] -o OUT file...
                                        merge journals into a new document (snapshot by default)
  aekf export okf -o OUT [-C dir] [-rev REV] [-pin-only] [-include-skipped]
                  [-title TEXT] [-description TEXT] [-license SPDX] file
                                        write a deterministic OKF v0.3 bundle from live knowledge
  aekf import okf -o OUT [-agent ID] bundle
                                        write a new AEKF journal from an OKF bundle
  aekf verify JOURNAL RECORD -as human:NAME [-at STAMP]
                                        append an actor definition if needed and a verifies edge
  aekf index build [-db PATH] [-json] file...
                                        rebuild a SQLite catalog from AEKF files
  aekf query  [-db PATH] [-json] [-pin-only] [-no-cache] [-semantic TEXT] [-overlaps PATTERN] [file...]
                                        structural query (explored + freshness); optional cosine rank
  aekf render [-budget N] [-enc NAME] [-focus-path PATTERN] [-json] [file]
                                        lean context pack for an agent
  aekf embed  [-db PATH] [-url URL] [-key KEY] [-model NAME] [-force] [-mock] [-json] [file...]
                                        embed Q/O/H/C/D/S into the catalog

Options:
  -enc NAME   tiktoken encoding for token analysis (default cl100k_base)
  -json       (lint, risks, subjects, hints, stale, index, query, render, embed, merge) emit results as JSON
  -with FILE  (lint) sibling document whose ids resolve refs (repeatable)
  -min N      (hints) minimum citation count to suggest promotion (default 3)
  -C dir      (stale, query, export) subject checkout directory (default: the file's directory)
  -rev REV    (stale, query, export) git revision to compare against the subject pin (default HEAD)
  -pin-only   (stale, query, export) inside a git work tree keep only the git pin; skip the fingerprint detector
  -include-skipped (export) include superseded/disputed/rejected/stale records; superseded becomes deprecated
  -no-cache   (query) bypass the catalog freshness cache; always re-evaluate (debugging)
  -agent ID   (journal new) declared agent id written as @journal and @def|agent; (import okf) journal agent id (default inferred from x-aekf-id or import)
  -label TEXT (journal new) agent description (defaults to the agent id)
  -o PATH     (merge) output file; never overwrites an input journal in place; (export) new output directory; (import) new journal file
  -db PATH    (index build, query, embed) catalog file (default .aekf/index.sqlite)
  -url URL    (embed) OpenAI-compatible embeddings URL (or AEKF_EMBED_URL)
  -key KEY    (embed) API key (or AEKF_EMBED_API_KEY / OPENAI_API_KEY)
  -model NAME (embed) model id (default text-embedding-3-small)
  -force      (embed) re-embed rows that already have the same model
  -mock       (embed) deterministic local vectors; no HTTP
  -type T     (query) record type, comma-separated
  -status S   (query) status
  -topic T    (query) topic tag
  -subject ID (query) subject tag
  -entity ID  (query) entity id, name, or canonical_key
  -path P     (query) path substring
  -symbol S   (query) symbol substring
  -overlaps P (query) keep records whose citations overlap a path/symbol pattern (e.g. internal/store/**)
  -freshness L (query) fresh, stale, or reverified
  -min-trust T (query) minimum trust tier: unverified, machine-confirmed, or human-reviewed
  -semantic TEXT (query) cosine-rank catalog vectors among structural hits
  -limit N    (query -semantic) keep the top N ranked hits (0 = all)
  -budget N   (render) max tokens for the context pack (0 = no trim)
  -focus-path P (render) keep records whose citations overlap PATTERN (repeatable)
  -at STAMP   (merge) @merge/@snapshot created_at (default now, YYYYMMDDTHHMMSSZ); (verify) check timestamp (default now)
  -full       (merge) keep every input record; omit @snapshot
  -source ID  (merge) @snapshot source_id (compacted merge only)
  -keep TYPES (merge) comma-separated record types retained even when unreferenced
  -explain    (merge) list per-record keep and drop reasons on stderr (also in -json)

Exit codes: 0 ok, 1 lint errors or failure, 2 usage error.
`)
}

func readSource(path string) (string, string, error) {
	if path == "-" || path == "" {
		b, err := io.ReadAll(os.Stdin)
		return string(b), "<stdin>", err
	}
	// #nosec G304,G703 -- readSource opens the document path supplied by the user
	b, err := os.ReadFile(path)
	return string(b), path, err
}
