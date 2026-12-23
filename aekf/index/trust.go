package index

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

// attachTrust computes the read-time trust tier of each hit from the indexed
// document's declarations, verification edges, and freshness labels. Stale
// labels are taken from hits already labeled by attachFreshness; when
// SkipFresh is set, no record is treated as stale for the tier computation.
func (db *DB) attachTrust(hits []Hit, cfg stale.Config) error {
	if len(hits) == 0 {
		return nil
	}
	now := cfg.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	staleByDoc := map[string]map[string]bool{}
	for _, h := range hits {
		if h.Freshness == stale.Stale {
			if staleByDoc[h.Document] == nil {
				staleByDoc[h.Document] = map[string]bool{}
			}
			staleByDoc[h.Document][h.ID] = true
		}
	}
	type docTrust struct {
		tiers map[string]aekf.TrustTier
		err   error
	}
	cache := map[string]*docTrust{}
	for i := range hits {
		path := hits[i].Document
		entry, ok := cache[path]
		if !ok {
			entry = &docTrust{}
			// #nosec G304 -- trust reads an indexed AEKF path
			src, err := os.ReadFile(path)
			switch {
			case err != nil && os.IsNotExist(err):
				entry.tiers = map[string]aekf.TrustTier{}
			case err != nil:
				entry.err = err
			default:
				doc, _, parseErr := aekf.Parse(strings.NewReader(string(src)))
				if parseErr != nil {
					entry.err = parseErr
				} else {
					entry.tiers = aekf.TrustTiers(doc, staleByDoc[path], now)
				}
			}
			cache[path] = entry
		}
		if entry.err != nil {
			return fmt.Errorf("%s: %w", path, entry.err)
		}
		hits[i].Trust = entry.tiers[hits[i].ID]
	}
	return nil
}
