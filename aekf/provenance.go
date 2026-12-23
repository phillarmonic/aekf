package aekf

// ImplicitProvenance reports whether a snapshot record may omit provenance=
// because its namespaced id already identifies origin on a merged snapshot.
// The document must carry @snapshot, and the record id must be agent.local
// with agent listed on @merge.
func (doc *Document) ImplicitProvenance(r Record) bool {
	return doc != nil && doc.hasDirective("snapshot") && doc.mergeNamespacedID(r)
}

// OmitSnapshotProvenance reports whether a snapshot writer should skip
// provenance= for this record. Compact merge calls Snapshot on a @merge
// document before @snapshot exists; a namespaced id whose agent is on
// @merge is still implicit in the output.
func (doc *Document) OmitSnapshotProvenance(r Record) bool {
	return doc.mergeNamespacedID(r)
}

func (doc *Document) mergeNamespacedID(r Record) bool {
	if doc == nil {
		return false
	}
	agents := doc.mergeAgentSet()
	if len(agents) == 0 {
		return false
	}
	parsed, ok := ParseRecordID(r.ID())
	return ok && parsed.Namespaced() && agents[parsed.Agent]
}

func (doc *Document) hasDirective(name string) bool {
	if doc == nil {
		return false
	}
	for _, d := range doc.Directives {
		if d.Name == name {
			return true
		}
	}
	return false
}

func (doc *Document) mergeAgentSet() map[string]bool {
	out := map[string]bool{}
	if doc == nil {
		return out
	}
	for _, d := range doc.Directives {
		if d.Name != "merge" || len(d.Args) < 2 {
			continue
		}
		for _, a := range splitComma(d.Args[1]) {
			if a != "" {
				out[a] = true
			}
		}
	}
	return out
}

func (doc *Document) applyImplicitProvenance(record Record, projection *RecordProjection) {
	if projection == nil {
		return
	}
	if projection.Metadata != nil {
		if _, ok := projection.Metadata["provenance"]; ok {
			return
		}
	}
	if !doc.ImplicitProvenance(record) {
		return
	}
	if projection.Metadata == nil {
		projection.Metadata = map[string]string{}
	}
	projection.Metadata["provenance"] = record.ID()
}
