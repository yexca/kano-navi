package sqlite

import (
	"fmt"
	"slices"
)

// eventEvidenceSQL lists, as the alias es, the active event_sources rows of
// the event named by the table reference table and of the events merged into
// it: a notice merged into an event counts as that event's evidence.
func eventEvidenceSQL(table, es string) string {
	return fmt.Sprintf(`event_sources %[2]s WHERE %[2]s.deleted_at IS NULL AND (%[2]s.event_id=%[1]s.id OR %[2]s.event_id IN (SELECT %[2]sm.id FROM events %[2]sm WHERE %[2]sm.merged_into=%[1]s.id AND %[2]sm.deleted_at IS NULL))`, table, es)
}

// eventLastingEvidenceSQL is eventEvidenceSQL without the events a rule
// merged into it. The reconciler recomputes those merges, so it cannot take
// them as a reason to keep them.
func eventLastingEvidenceSQL(table, es string) string {
	return fmt.Sprintf(`event_sources %[2]s WHERE %[2]s.deleted_at IS NULL AND (%[2]s.event_id=%[1]s.id OR %[2]s.event_id IN (SELECT %[2]sm.id FROM events %[2]sm WHERE %[2]sm.merged_into=%[1]s.id AND %[2]sm.deleted_at IS NULL AND COALESCE(%[2]sm.merge_source,'')<>'%[3]s'))`, table, es, MergeSourceRule)
}

// hiddenPostEvidenceSQL holds for the evidence row es when it is a stored X
// or Bilibili post that the public pages do not show (see postShownSQL):
// an operator hid it, X no longer has it, X says it is a reply, another
// author's status or a repost, or the pool demotes it. The unary plus keeps
// the source test off the identity index, so the planner finds the event's
// rows through event_sources_event_idx instead of walking every X and
// Bilibili row for each event.
func hiddenPostEvidenceSQL(es string) string {
	return fmt.Sprintf(`+%[1]s.source IN ('x','bilibili') AND EXISTS (SELECT 1 FROM posts %[1]sp WHERE %[1]sp.id=%[1]s.source_item_id AND %[1]sp.source=%[1]s.source AND NOT %[2]s)`, es, postShownSQL(es+"p"))
}

// eventHiddenByPostsSQL holds for an automatic, unlocked event whose every
// active source, its own and those of the events merged into it, is a post
// the public pages do not show. It is a visibility rule only: the row, its
// evidence and its merges stay, and showing a source post, or X listing it
// again, shows the event again. An event an
// operator edited, confirmed or added is never hidden this way, and neither
// is an event with any other source, such as a YouTube reservation.
// table is the events table reference of the enclosing query.
func eventHiddenByPostsSQL(table string) string { return hiddenEventSQL(table, eventEvidenceSQL) }

// hiddenEventSQL is eventHiddenByPostsSQL over the given evidence.
func hiddenEventSQL(table string, evidence func(table, es string) string) string {
	return fmt.Sprintf(`(%[1]s.provenance<>'manual' AND %[1]s.manual_locked=0 AND EXISTS (SELECT 1 FROM %[2]s AND %[3]s) AND NOT EXISTS (SELECT 1 FROM %[4]s AND NOT (%[5]s)))`,
		table, evidence(table, "hes"), hiddenPostEvidenceSQL("hes"), evidence(table, "ves"), hiddenPostEvidenceSQL("ves"))
}

// eventShownSQL holds for an event that is not hidden by its posts. Every
// public event read applies it next to the tombstone and merge exclusions.
func eventShownSQL(table string) string {
	return "NOT " + eventHiddenByPostsSQL(table)
}

// withoutHidden returns the events that are not hidden by their posts. A merge
// into a hidden one would show it in place of the merged entry.
func withoutHidden(events []mergeEvent) []mergeEvent {
	return slices.DeleteFunc(slices.Clone(events), func(e mergeEvent) bool { return e.hidden })
}
