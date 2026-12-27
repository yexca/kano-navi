package sqlite

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Rule H. The group sells goods with a YouTube waiting room that only counts
// down to the close of the order period: its title names the goods and the
// deadline, as in 「コレクション 2026【〆11/24】」, it is scheduled shortly
// before that deadline, and it never goes on air. Such a deadline room is the
// sale, not a stream of Kano's.

const mergeReasonDeadlineRoom = "rule_h:sale_deadline"

const (
	deadlineDate = `(?:[0-9]{4}\s*[/.年-]\s*)?([0-9]{1,2})\s*[/.月-]\s*([0-9]{1,2})日?`
	deadlineWord = `〆切り?|締め?切り?|しめきり`
)

var (
	// deadlineThenDate and dateThenDeadline find the dates a title calls a
	// deadline, as in 「〆11/24」 and 「11月24日(火) 23:59締切」. After its date a
	// bare 〆 has to end the phrase, since 「12/31 〆配信」 is a stream that
	// closes the year. まで alone is no deadline: 「最後までやる」 is a stream.
	deadlineThenDate = regexp.MustCompile(`(?:` + deadlineWord + `|〆)[\s:はが→・]*` + deadlineDate)
	dateThenDeadline = regexp.MustCompile(deadlineDate + `\s*(?:\([^()]{1,3}\))?\s*(?:[0-9]{1,2}(?::[0-9]{2}|時(?:[0-9]{1,2}分)?))?\s*(?:まで|に|で)?\s*` +
		`(?:` + deadlineWord + `|〆(?:$|[^\p{L}\p{N}]))`)
)

// titleDeadline reports whether a title calls the Japan date day, as
// 2026-11-24, a deadline. A title gives no year, or one it does not need.
func titleDeadline(title, day string) bool {
	title = foldWidth(title)
	_, monthDay, _ := strings.Cut(day, "-")
	for _, pattern := range []*regexp.Regexp{deadlineThenDate, dateThenDeadline} {
		for _, found := range pattern.FindAllStringSubmatch(title, -1) {
			month, _ := strconv.Atoi(found[1])
			date, _ := strconv.Atoi(found[2])
			if fmt.Sprintf("%02d-%02d", month, date) == monthDay {
				return true
			}
		}
	}
	return false
}

// isDeadlineRoom reports a YouTube stream entry whose title calls its own date
// a deadline, while no check found the video on air or ended (aired). No rule
// merges another entry into it: what a post announces for that evening is a
// stream of its own. An operator's decision on the entry, an undone merge
// included, makes it an ordinary stream.
func isDeadlineRoom(e mergeEvent, aired bool) bool {
	return e.source == "youtube" && e.stream() && !aired && !e.protected() && e.ruleOwned() && titleDeadline(e.title, e.startsOn)
}

// planDeadlineRooms is Rule H: a deadline room merges into the sale of the
// goods it names that closes on its date. It runs after Rule C, so the
// reminders of one sale count as that sale. Without such a sale, or with
// several, the room stays the stream YouTube says it is. It returns the number
// of ambiguous rooms.
func planDeadlineRooms(events []mergeEvent, desired, reasons map[string]string) int {
	ambiguous := 0
	for _, room := range events {
		if !room.deadlineRoom || !movable(room) {
			continue
		}
		matches := []mergeEvent{}
		for _, t := range events {
			if t.sale() && receivable(t) && !t.hidden && desired[t.id] == "" && t.endsOn == room.startsOn && saleTitlesOverlap(room.title, t.title) {
				matches = append(matches, t)
			}
		}
		switch len(matches) {
		case 0:
		case 1:
			desired[room.id], reasons[room.id] = matches[0].id, mergeReasonDeadlineRoom
		default:
			ambiguous++
		}
	}
	return ambiguous
}
