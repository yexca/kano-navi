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

// onlyRelease leaves one of the releases an entry may announce when it is the
// only one. Uploads may come out together, so several all stay, which leaves the
// entry unmerged. One hidden by its posts counts, since the entry may announce
// it, but is no target.
func onlyRelease(releases []mergeEvent) []mergeEvent {
	releases = preferWatchable(releases)
	if len(releases) == 1 {
		return withoutHidden(releases)
	}
	return releases
}

// nearestStream picks the stream a timed entry announces out of several that
// start within the tolerance and are not hidden by their posts: a watchable one
// before one taken down, then the one starting nearest to the announced time.
// Two equally near streams both stay, which leaves the entry unmerged. Of
// releases it picks the only one (see onlyRelease).
func nearestStream(s mergeEvent, matches []mergeEvent) []mergeEvent {
	if len(matches) > 0 && !matches[0].stream() {
		return onlyRelease(matches)
	}
	matches = preferWatchable(withoutHidden(matches))
	if len(matches) < 2 {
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
// decides the time, since a later post moves an announced start. An entry
// hidden by its posts takes no part: kept, it would show what the operator hid
// or Kano deleted, in place of the entry readers see. One a cancellation keeps
// merged away only counts as what its post lists. day holds the events of one
// Japan date.
func planSameTimeMerges(day []mergeEvent, desired, reasons map[string]string) {
	for _, source := range []string{"x", "bilibili"} {
		open, announced := []mergeEvent{}, []mergeEvent{}
		for _, e := range day {
			if e.stream() && e.timed() && !e.hidden && !e.overlay() && e.ruleOwned() && desired[e.id] == "" &&
				(e.source == source || e.source == "manual") {
				announced = append(announced, e)
				if !e.frozen {
					open = append(open, e)
				}
			}
		}
		slices.SortStableFunc(open, func(a, b mergeEvent) int { return b.posted.Compare(a.posted) })
		for len(open) > 0 {
			newest := open[0]
			same := []mergeEvent{newest}
			for _, e := range open[1:] {
				if sameStream(newest, e, announced) {
					same = append(same, e)
				}
			}
			// Among equals the first, the newest post's, is kept.
			keep := slices.MinFunc(same, func(a, b mergeEvent) int {
				return slices.Compare(sameTimeRank(b, newest), sameTimeRank(a, newest))
			})
			joined := []mergeEvent{keep}
			for _, e := range open {
				// The kept entry may start at another time than the newest post
				// gives, so what joins it is compared with it. Entries on different
				// platforms stay apart even when a third one, which names none, could
				// join either.
				if !movable(e) || !compatible(e, keep) || !sameStream(e, keep, announced) ||
					slices.ContainsFunc(joined, func(other mergeEvent) bool { return platformsConflict(e, other) }) {
					continue
				}
				joined = append(joined, e)
				desired[e.id], reasons[e.id] = keep.id, mergeReasonSameTime
			}
			// What did not join may still be one stream with what is left.
			open = slices.DeleteFunc(open, func(e mergeEvent) bool {
				return e.id == newest.id || slices.ContainsFunc(joined, func(other mergeEvent) bool { return other.id == e.id })
			})
		}
	}
}

// sameStream reports two entries of different posts that announce one stream:
// they start within the tolerance, their wording does not place them on
// different platforms, and each is the nearest its post lists to the other. A
// post that lists two streams means two, so at most one of them is the other
// post's, and neither when both are equally near. announced holds every entry
// Rule F compares and those a cancellation keeps merged away.
func sameStream(a, b mergeEvent, announced []mergeEvent) bool {
	return a.item != b.item && a.start.Sub(b.start).Abs() <= mergeStartTolerance && !platformsConflict(a, b) &&
		nearestOfPost(a, b, announced) && nearestOfPost(b, a, announced)
}

// nearestOfPost reports whether no other entry of e's post that could be the
// stream of other starts as near to it as e does.
func nearestOfPost(e, other mergeEvent, announced []mergeEvent) bool {
	gap := e.start.Sub(other.start).Abs()
	return !slices.ContainsFunc(announced, func(u mergeEvent) bool {
		return u.item == e.item && u.id != e.id && u.start.Sub(other.start).Abs() <= gap && !platformsConflict(u, other)
	})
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
