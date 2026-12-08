package publicview

import "github.com/yexca/kano-navi/backend/internal/store/sqlite"

// PublicPostItem is a post archive item. A post or an own reply is the
// dashboard's post projection with its kind ("post" or "reply"), the reply
// fields that link an own thread (replyToStatusId, conversationId; null on
// any other post), on a reply, replyTo: the status it answers, and
// ownReposts: the own accounts' reposts of an own post ({accountHandle,
// repostedAt}, oldest first; empty for any other post). A repost is {kind:
// "repost", id, accountHandle, accountUrl, repostedAt, status}. Only these
// archive reads carry the extra fields; the board, MCP and the other readers
// keep publicPost.
func PublicPostItem(item sqlite.PostItem) map[string]any {
	if item.Repost != nil {
		return publicRepost(*item.Repost)
	}
	out := publicPost(item.Post)
	kind := item.Kind
	if kind != sqlite.PostKindReply {
		kind = sqlite.PostKindPost
	}
	out["kind"] = kind
	out["replyToStatusId"] = value(item.ReplyToStatusID)
	out["conversationId"] = value(item.ConversationID)
	out["replyTo"] = publicStatus(item.ReplyTo)
	ownReposts := make([]map[string]any, 0, len(item.OwnReposts))
	for _, r := range item.OwnReposts {
		if xHandle.MatchString(r.Account) {
			entry := map[string]any{"accountHandle": r.Account, "repostedAt": r.RepostedAt}
			if r.DeletedOnX {
				entry["deletedOnX"] = true
			}
			ownReposts = append(ownReposts, entry)
		}
	}
	out["ownReposts"] = ownReposts
	return out
}

// publicRepost is an own account's repost: the account, as the board spells
// it, its x.com page, the repost's time and the reposted status.
func publicRepost(r sqlite.PostRepost) map[string]any {
	account := any(nil)
	if xHandle.MatchString(r.Account) {
		account = r.Account
	}
	out := map[string]any{
		"kind": sqlite.PostKindRepost, "id": r.ID, "accountHandle": account, "accountUrl": r.AccountURL,
		"repostedAt": r.RepostedAt, "status": publicStatus(&r.Status),
	}
	if r.DeletedOnX {
		out["deletedOnX"] = true
	}
	return out
}

// publicStatus is a pooled X status shown with an archive item: a quote's
// fields with its author's ready avatar (authorAvatarUrl, null without one)
// and, on a reposted status, the status it quotes (quote, null without one).
// An unavailable status has only its id, authorHandle and url.
func publicStatus(s *sqlite.PostStatus) any {
	if s == nil {
		return nil
	}
	out, ok := publicQuote(&s.PostQuote).(map[string]any)
	if !ok {
		return nil
	}
	out["authorAvatarUrl"] = value(s.AvatarURL)
	if s.DeletedOnX {
		out["deletedOnX"] = true
	}
	out["quote"] = publicQuote(s.Quote)
	return out
}
