package publicview

import (
	"testing"

	"github.com/yexca/kano-navi/backend/internal/store/sqlite"
)

// A post X no longer has carries deletedOnX: true; every other post leaves
// the key out.
func TestPublicPostMarksPostsDeletedOnX(t *testing.T) {
	gone := publicPost(sqlite.Post{ID: "1900000000000000360", Source: "x", DeletedOnX: true})
	if gone["deletedOnX"] != true {
		t.Fatalf("deleted post deletedOnX=%v", gone["deletedOnX"])
	}
	if _, ok := publicPost(sqlite.Post{ID: "1900000000000000361", Source: "x"})["deletedOnX"]; ok {
		t.Fatal("a post X still has carries deletedOnX")
	}
}

// Deleted reposts, reposted statuses, reply parents and self-repost entries
// carry deletedOnX: true; live ones omit the key.
func TestPublicPostItemMarksDeletedRepostsAndStatuses(t *testing.T) {
	goneRepost := PublicPostItem(sqlite.PostItem{
		Kind: sqlite.PostKindRepost,
		Repost: &sqlite.PostRepost{
			ID: "repost-kano-1900000000000000362", Account: "kano", AccountURL: "https://x.com/kano",
			RepostedAt: "2026-10-05T12:00:00Z", DeletedOnX: true,
			Status: sqlite.PostStatus{
				PostQuote:  sqlite.PostQuote{ID: "1900000000000000362", AuthorHandle: "artist", Text: "gone", URL: "https://x.com/artist/status/1900000000000000362"},
				DeletedOnX: true,
			},
		},
	})
	status, _ := goneRepost["status"].(map[string]any)
	if goneRepost["deletedOnX"] != true || status["deletedOnX"] != true {
		t.Fatalf("gone repost=%#v", goneRepost)
	}

	liveRepost := PublicPostItem(sqlite.PostItem{
		Kind: sqlite.PostKindRepost,
		Repost: &sqlite.PostRepost{
			ID: "repost-kano-1900000000000000363", Account: "kano", AccountURL: "https://x.com/kano",
			RepostedAt: "2026-10-05T12:00:00Z",
			Status: sqlite.PostStatus{
				PostQuote: sqlite.PostQuote{ID: "1900000000000000363", AuthorHandle: "artist", Text: "live", URL: "https://x.com/artist/status/1900000000000000363"},
			},
		},
	})
	liveStatus, _ := liveRepost["status"].(map[string]any)
	if _, ok := liveRepost["deletedOnX"]; ok {
		t.Fatalf("live repost carries deletedOnX: %#v", liveRepost)
	}
	if _, ok := liveStatus["deletedOnX"]; ok {
		t.Fatalf("live status carries deletedOnX: %#v", liveStatus)
	}

	reply := PublicPostItem(sqlite.PostItem{
		Post: sqlite.Post{ID: "1900000000000000364", Source: "x"},
		Kind: sqlite.PostKindReply,
		ReplyTo: &sqlite.PostStatus{
			PostQuote:  sqlite.PostQuote{ID: "1900000000000000365", AuthorHandle: "other", Text: "gone parent", URL: "https://x.com/other/status/1900000000000000365"},
			DeletedOnX: true,
		},
		OwnReposts: []sqlite.PostOwnRepost{
			{Account: "kano", RepostedAt: "2026-10-06T00:00:00Z", DeletedOnX: true},
			{Account: "sub", RepostedAt: "2026-10-07T00:00:00Z"},
		},
	})
	parent, _ := reply["replyTo"].(map[string]any)
	own, _ := reply["ownReposts"].([]map[string]any)
	if parent["deletedOnX"] != true || len(own) != 2 || own[0]["deletedOnX"] != true {
		t.Fatalf("reply=%#v", reply)
	}
	if _, ok := own[1]["deletedOnX"]; ok {
		t.Fatalf("live ownRepost carries deletedOnX: %#v", own[1])
	}
}
