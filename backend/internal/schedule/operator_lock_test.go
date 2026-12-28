package schedule

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
)

// A post read for the first time names the YouTube video of an entry the
// operator edited or deleted. The entry holds no evidence of that post, so
// only the lock on the event row itself keeps the post's reading out: of the
// whole row, or of the label and platforms a post lends a row the YouTube
// writer wrote.
func TestAnotherPostOfTheSameVideoLeavesTheOperatorsEntry(t *testing.T) {
	const video = "https://www.youtube.com/watch?v=synthetic01"
	reading := func(title string) func(recordedRequest) (int, string) {
		reply := strings.Replace(scheduleReply(title, songDate, songClock, "scheduled"), `"url":null`, `"url":"`+video+`"`, 1)
		return func(recordedRequest) (int, string) { return http.StatusOK, chatReply(reply) }
	}
	for _, youtubeWritten := range []bool{false, true} {
		for _, deleted := range []bool{false, true} {
			t.Run(fmt.Sprintf("youtubeWritten=%v,deleted=%v", youtubeWritten, deleted), func(t *testing.T) {
				ctx := context.Background()
				f := messageFixture(t)
				f.provider.respond = reading(songTitle)
				f.scan()
				eventID := f.text(`SELECT id FROM events WHERE source='youtube'`)
				if youtubeWritten {
					f.exec(`INSERT INTO event_sources(event_id, source, source_item_id, source_key, url, raw_json, created_at, updated_at)
						VALUES (?, 'youtube', 'synthetic01', 'reservation', ?, '{}', '', '')`, eventID, video)
				}

				startsAt := f.text(`SELECT starts_at FROM events WHERE id=?`, eventID)
				if _, err := f.store.UpdateManualEvent(ctx, eventID, sqlite.EventInput{Title: "Operator title", StartsOn: songDate, StartsAt: startsAt,
					TimePrecision: "exact", EventType: "stream", Platforms: []string{"youtube"}}); err != nil {
					t.Fatal(err)
				}
				if deleted {
					if _, err := f.store.DeleteManualEvent(ctx, eventID); err != nil {
						t.Fatal(err)
					}
				}
				row := `SELECT title || '|' || provenance || '|' || manual_locked || '|' || COALESCE(deleted_at,'') || '|' || COALESCE(platforms,'') || '|' || updated_at
					FROM events WHERE id=?`
				before := f.text(row, eventID)

				f.addPost("post-2", "", "明日 21時から歌枠配信します 再告知", "2026-04-28T04:00:00.000Z", "")
				f.provider.respond = reading("Model title")
				f.scan()
				if got := f.text(`SELECT event_id FROM event_sources WHERE source='x' AND source_item_id='post-2'`); got != eventID {
					t.Fatalf("the second post's reading reached %q, not the operator's entry %q", got, eventID)
				}
				if after := f.text(row, eventID); after != before {
					t.Errorf("the second post changed the operator's entry from %q to %q", before, after)
				}
			})
		}
	}
}
