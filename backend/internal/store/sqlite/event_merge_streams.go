package sqlite

import (
	"cmp"
	"slices"
)

// The rules of this file rest on one fact: Kano never runs two broadcasts at
// once, while an upload may come out at any time, during a stream or together
// with another upload. Two streams that start within mergeStartTolerance of
// each other are therefore one stream announced twice, or one that took the
// other's place. Releases are never compared this way.

const mergeReasonSameTime = "rule_f:same_time"

// goneEventSQL holds for a YouTube event of the unaliased events table whose
// video is private or removed, the operator's availability correction
// included.
const goneEventSQL = `(source='youtube' AND stream_identity(COALESCE(url,'')) IN (SELECT stream_identity(v.url) FROM videos v
	WHERE v.source='youtube' AND COALESCE(v.manual_availability,v.availability) IN ('private','removed')))`

// preferWatchable leaves the events whose video is private or removed out of
// a merge's candidates while another candidate can be watched, so a broadcast
// taken down and set up again does not make its announcement ambiguous. Alone
// they stay candidates: an archive made private keeps its announcement.
func preferWatchable(candidates []mergeEvent) []mergeEvent {
	watchable := slices.DeleteFunc(slices.Clone(candidates), func(e mergeEvent) bool { return e.gone })
	if len(watchable) == 0 {
		return candidates
	}
	return watchable
}

// nearestStream picks the stream a timed entry announces out of several that
// start within the tolerance: a watchable one before one taken down, then the
// one starting nearest to the announced time. Two equally near streams, and
// several releases, all stay, which leaves the entry unmerged.
func nearestStream(s mergeEvent, matches []mergeEvent) []mergeEvent {
	matches = preferWatchable(matches)
	if len(matches) < 2 || !matches[0].stream() {
		return matches
	}
	gap := func(t mergeEvent) int64 { return int64(s.start.Sub(t.start).Abs()) }
	nearest := slices.MinFunc(matches, func(a, b mergeEvent) int { return cmp.Compare(gap(a), gap(b)) })
	return slices.DeleteFunc(slices.Clone(matches), func(t mergeEvent) bool { return gap(t) > gap(nearest) })
}

// planSameTimeMerges is Rule F: timed streams that different posts of one
// source announce within the tolerance of each other are one stream, so they
// merge into the entry that says most about it. It covers the streams no
// YouTube event or Bilibili dynamic stands for yet, or ever will, such as a
// Bilibili-only stream or one on another channel; the rest already merged by
// Rules B, D and E. An entry of X and one of Bilibili stay with those rules,
// but either merges into an operator's entry of the same time. The newest post
// decides the time, since a later post moves an announced start. day holds the
// events of one Japan date.
func planSameTimeMerges(day []mergeEvent, desired, reasons map[string]string) {
	for _, source := range []string{"x", "bilibili"} {
		open := []mergeEvent{}
		for _, e := range day {
			if e.stream() && e.timed() && !e.overlay() && e.ruleOwned() && desired[e.id] == "" &&
				(e.source == source || e.source == "manual") {
				open = append(open, e)
			}
		}
		slices.SortStableFunc(open, func(a, b mergeEvent) int { return b.posted.Compare(a.posted) })
		for len(open) > 0 {
			newest, same, rest := open[0], []mergeEvent{}, []mergeEvent{}
			for _, e := range open {
				if newest.start.Sub(e.start).Abs() <= mergeStartTolerance && !platformsConflict(newest, e) {
					same = append(same, e)
				} else {
					rest = append(rest, e)
				}
			}
			open = rest
			// Among equals the first, the newest post's, is kept.
			keep := slices.MinFunc(same, func(a, b mergeEvent) int {
				return slices.Compare(sameTimeRank(b, newest), sameTimeRank(a, newest))
			})
			for _, e := range same {
				// One post that lists two streams at a time means two entries, one
				// of them misread, not one announced twice.
				if e.id == keep.id || !movable(e) || e.item == keep.item || !compatible(e, keep) || platformsConflict(e, keep) {
					continue
				}
				desired[e.id], reasons[e.id] = keep.id, mergeReasonSameTime
			}
		}
	}
}

// sameTimeRank orders the entries of one stream, the highest kept: an
// operator's or locked entry, which never moves; a members-only entry, which a
// generic stream may join but not the reverse; the time the newest post gives;
// an exact time; and a title or label that names the activity.
func sameTimeRank(e, newest mergeEvent) []int {
	rank := func(holds bool) int {
		if holds {
			return 1
		}
		return 0
	}
	return []int{
		rank(e.protected()), rank(e.eventType == "member"), rank(e.start.Equal(newest.start)), rank(e.precision == "exact"),
		rank(e.tag != "" && !formTag(e.tag)), rank(len(mergeTokens(e.title, mergeGenericWords)) > 0),
	}
}

// platformsConflict reports two entries whose own wording places them on
// different platforms, such as 「B站限定」 and a YouTube stream.
func platformsConflict(a, b mergeEvent) bool {
	return len(a.platforms) > 0 && len(b.platforms) > 0 && !a.inferred && !b.inferred &&
		!slices.ContainsFunc(a.platforms, func(platform string) bool { return hasPlatform(b.platforms, platform) })
}
