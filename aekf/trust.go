package aekf

import (
	"strings"
	"time"
)

// ActorKind classifies a declared actor identity by the prefix of its value.
// An identity declared with @def|agent|id|value is an agent unless its value
// begins with human:, team:, or process:.
type ActorKind string

const (
	ActorAgent   ActorKind = "agent"
	ActorHuman   ActorKind = "human"
	ActorTeam    ActorKind = "team"
	ActorProcess ActorKind = "process"
)

// ActorKindOf classifies a declared actor value. A reserved prefix (human:,
// team:, process:) must be followed by a nonempty identity; ok is false when
// that identity is empty. Values without a reserved prefix identify agents.
func ActorKindOf(value string) (kind ActorKind, ok bool) {
	switch {
	case strings.HasPrefix(value, "human:"):
		return ActorHuman, strings.TrimSpace(strings.TrimPrefix(value, "human:")) != ""
	case strings.HasPrefix(value, "team:"):
		return ActorTeam, strings.TrimSpace(strings.TrimPrefix(value, "team:")) != ""
	case strings.HasPrefix(value, "process:"):
		return ActorProcess, strings.TrimSpace(strings.TrimPrefix(value, "process:")) != ""
	default:
		return ActorAgent, true
	}
}

// TrustTier is the computed trust tier of a factual record. It is advisory and
// does not ensure authentication or access rights.
type TrustTier string

const (
	// TrustUnverified means no eligible independent verification contributes,
	// or the record's computed freshness is stale.
	TrustUnverified TrustTier = "unverified"
	// TrustMachineConfirmed means at least one agent, team, or process check
	// contributes, and no human check does.
	TrustMachineConfirmed TrustTier = "machine-confirmed"
	// TrustHumanReviewed means at least one human check contributes.
	TrustHumanReviewed TrustTier = "human-reviewed"
)

func (t TrustTier) String() string { return string(t) }

func trustTierRank(t TrustTier) int {
	switch t {
	case TrustHumanReviewed:
		return 2
	case TrustMachineConfirmed:
		return 1
	case TrustUnverified:
		return 0
	default:
		return -1
	}
}

// ParseTrustTier parses a computed trust tier name.
func ParseTrustTier(s string) (TrustTier, bool) {
	switch TrustTier(s) {
	case TrustUnverified, TrustMachineConfirmed, TrustHumanReviewed:
		return TrustTier(s), true
	default:
		return "", false
	}
}

// TrustTierAtLeast reports whether tier is at or above minimum. An empty or
// unknown tier is below every minimum, so non-factual records (which carry no
// trust tier) are excluded by a minimum-tier filter.
func TrustTierAtLeast(tier, minimum TrustTier) bool {
	if trustTierRank(minimum) < 0 {
		return false
	}
	return trustTierRank(tier) >= trustTierRank(minimum)
}

func trustTargetType(t string) bool {
	switch t {
	case "O", "H", "C", "D":
		return true
	default:
		return false
	}
}

func (doc *Document) recordsByID() map[string]Record {
	byID := map[string]Record{}
	if doc == nil {
		return byID
	}
	for _, r := range doc.Records {
		if id := r.ID(); id != "" {
			byID[id] = r
		}
	}
	return byID
}

func (doc *Document) declaredActor(id string) (string, bool) {
	if doc == nil || !isLocalID(id) {
		return "", false
	}
	value, ok := doc.Defs["agent:"+id]
	return value, ok
}

func (doc *Document) actorKind(id string) (ActorKind, bool) {
	value, ok := doc.declaredActor(id)
	if !ok {
		return "", false
	}
	return ActorKindOf(value)
}

// trailingAts returns every trailing timestamp value on a record, from both
// bare timestamps and at= tags, in source order.
func trailingAts(doc *Document, r Record) []string {
	var ats []string
	for _, tag := range doc.trailingTagList(r) {
		if tag.Key == "at" {
			ats = append(ats, tag.Value)
		}
	}
	return ats
}

// authorOfTarget resolves the actor that owns a target record. A namespaced
// target names its author through its namespace; a bare target resolves the
// E.agent of its referenced exploration when available.
func (doc *Document) authorOfTarget(target Record, byID map[string]Record) (id, value string, ok bool) {
	parsed, parsedOK := ParseRecordID(target.ID())
	if !parsedOK {
		return "", "", false
	}
	if parsed.Namespaced() {
		id = parsed.Agent
	} else {
		proj, err := doc.ProjectRecord(target)
		if err != nil {
			return "", "", false
		}
		exID := strings.TrimSpace(proj.Fields["exploration"])
		if i := strings.IndexByte(exID, '#'); i >= 0 {
			exID = exID[:i]
		}
		ex, exists := byID[exID]
		if !exists || ex.Type != "E" {
			return "", "", false
		}
		exProj, err := doc.ProjectRecord(ex)
		if err != nil {
			return "", "", false
		}
		id = strings.TrimSpace(exProj.Fields["agent"])
	}
	if id == "" {
		return "", "", false
	}
	declared, ok := doc.Defs["agent:"+id]
	if !ok {
		// An author that is not a declared actor is unknown, so independence
		// cannot be established.
		return "", "", false
	}
	return id, declared, true
}

// sameActor reports whether verifier and author are the same actor by actor id
// or by exact declared identity value, so an alias cannot turn a self-check
// into independent review.
func sameActor(verifierID, verifierValue, authorID, authorValue string) bool {
	if verifierID != "" && verifierID == authorID {
		return true
	}
	if verifierValue != "" && (verifierValue == authorID || verifierValue == authorValue) {
		return true
	}
	return authorValue != "" && authorValue == verifierID
}

// TrustTiers computes the trust tier of every O, H, C, and D record in doc.
// staleIDs marks records whose computed freshness is not fresh; a stale record
// is reported as unverified regardless of its checks. now is the evaluation
// instant: checks after now are future checks and do not contribute. A zero now
// skips the future-check comparison. The function is pure: it never imports
// package aekf/stale and uses only doc, staleIDs, and now.
func TrustTiers(doc *Document, staleIDs map[string]bool, now time.Time) map[string]TrustTier {
	tiers := map[string]TrustTier{}
	if doc == nil {
		return tiers
	}
	byID := doc.recordsByID()
	for _, r := range doc.Records {
		id := r.ID()
		if id == "" || !trustTargetType(r.Type) {
			continue
		}
		tiers[id] = TrustUnverified
	}

	for _, r := range doc.Records {
		if r.Type != "R" {
			continue
		}
		proj, err := doc.ProjectRecord(r)
		if err != nil || proj.Fields["type"] != "verifies" {
			continue
		}
		src := strings.TrimSpace(proj.Fields["source"])
		if parsed, ok := ParseRecordID(src); !ok || parsed.Namespaced() {
			continue
		}
		kind, usable := doc.actorKind(src)
		if !usable {
			continue
		}
		tgt := strings.TrimSpace(proj.Fields["target"])
		if _, ok := ParseRecordID(tgt); !ok {
			continue
		}
		target, exists := byID[tgt]
		if !exists || !trustTargetType(target.Type) {
			continue
		}
		ats := trailingAts(doc, r)
		if len(ats) != 1 || !validTimestamp(ats[0]) {
			continue
		}
		verifyAt, ok := parseTS(ats[0])
		if !ok {
			continue
		}
		if !now.IsZero() && verifyAt.After(now) {
			continue
		}
		if proj, err := doc.ProjectRecord(target); err == nil {
			if at := proj.Metadata["at"]; validTimestamp(at) {
				if createdAt, createdOK := parseTS(at); createdOK && verifyAt.Before(createdAt) {
					continue
				}
			}
		}
		authorID, authorValue, ok := doc.authorOfTarget(target, byID)
		if !ok {
			continue
		}
		verifierValue := doc.Defs["agent:"+src]
		if sameActor(src, verifierValue, authorID, authorValue) {
			continue
		}
		tier := TrustMachineConfirmed
		if kind == ActorHuman {
			tier = TrustHumanReviewed
		}
		if trustTierRank(tier) > trustTierRank(tiers[tgt]) {
			tiers[tgt] = tier
		}
	}
	for id := range tiers {
		if staleIDs[id] {
			tiers[id] = TrustUnverified
		}
	}
	return tiers
}
