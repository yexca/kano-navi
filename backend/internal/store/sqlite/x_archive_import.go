package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yexca/kano-navi/backend/internal/mediaformat"
	xsource "github.com/yexca/kano-navi/backend/internal/source/x"
)

// XArchiveResult counts what an import did, or would do.
type XArchiveResult struct {
	// Added posts were not stored; Updated ones were, Reassigned of them
	// under another account. Kept ones stay as they are: deleted by the
	// operator or as a repost, promoted, or a known repost's status ID.
	Added, Updated, Reassigned, Kept int
	// MarkedDeleted posts the archive found gone took its mark, the board
	// having none; an added post is counted here as well.
	MarkedDeleted int
	// RepostsAdded are reposts not yet recorded; RepostsKnown were.
	// RepostsMarkedDeleted the archive found gone took its mark, the board
	// having none; an added repost is counted here as well.
	RepostsAdded, RepostsKnown, RepostsMarkedDeleted int
	// Retired stored posts are earlier versions of edited posts.
	Retired int
	// ArchiveAccounts lists the accounts that joined x_archive_accounts.
	ArchiveAccounts []string
	// Files is how many media assets wait for a file the archive holds
	// (CopyXArchiveFiles).
	Files int
	// Skipped counts the archive's records left out, by reason.
	Skipped map[string]int
}

// errXArchiveFile marks an archive file the cache cannot take.
var errXArchiveFile = errors.New("x_archive_file_unusable")

// ImportXArchive writes the archive's own posts, reposts and edits in one
// transaction. Posts come first, so a self repost finds its post stored. An
// archive account the synchronization does not read joins
// x_archive_accounts. dryRun counts what the import would do and writes
// nothing.
func (s *Store) ImportXArchive(ctx context.Context, archive *XArchive, dryRun bool) (XArchiveResult, error) {
	out := XArchiveResult{Skipped: map[string]int{}}
	if s == nil || s.db == nil || !s.workflowWritable || archive == nil {
		return out, ErrSourceWrite
	}
	maps.Copy(out.Skipped, archive.Skipped)
	synchronized, err := s.getXAccounts(ctx)
	if err != nil {
		return out, ErrSourceWrite
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, ErrSourceWrite
	}
	defer tx.Rollback()
	now := workflowTime(time.Now())
	// The board's spelling of a synchronized account names its posts.
	spelling := map[string]string{}
	for _, account := range archive.Accounts {
		spelling[strings.ToLower(account)] = account
		synced := false
		for _, known := range synchronized {
			if strings.EqualFold(known, account) {
				spelling[strings.ToLower(account)], synced = known, true
			}
		}
		if synced {
			continue
		}
		added, addErr := addXArchiveAccount(ctx, tx, account, now)
		if addErr != nil {
			return out, addErr
		}
		if added {
			out.ArchiveAccounts = append(out.ArchiveAccounts, account)
		}
	}
	spell := func(account string) string {
		if known := spelling[strings.ToLower(account)]; known != "" {
			return known
		}
		return account
	}
	// Remember board-recorded upstream deletions on pooled statuses and
	// reposts so rewriting them from the archive keeps those deletions and
	// adds the archive's where the board has none.
	existingStatusDeleted, err := readDeletedStatuses(ctx, tx)
	if err != nil {
		return XArchiveResult{}, ErrSourceWrite
	}
	existingRepostDeleted, err := readDeletedReposts(ctx, tx)
	if err != nil {
		return XArchiveResult{}, ErrSourceWrite
	}
	for _, post := range archive.Posts {
		if err = importArchivePost(ctx, tx, spell(post.Post.AccountHandle), post, now, &out); err != nil {
			return XArchiveResult{}, ErrSourceWrite
		}
	}
	for _, edit := range archive.Edits {
		retired, retireErr := removeRepostPost(ctx, tx, edit.ID, spell(edit.Account), now)
		if retireErr != nil {
			return XArchiveResult{}, ErrSourceWrite
		}
		if retired {
			out.Retired++
		}
	}
	byAccount := map[string][]xsource.Repost{}
	order := []string{}
	type repostKey struct{ statusID, account string }
	repostKeys := []repostKey{}
	repostKeySeen := map[repostKey]bool{}
	repostLive := map[repostKey]bool{}
	repostDeleted := map[repostKey]string{}
	for _, repost := range archive.Reposts {
		account := spell(repost.Account)
		if byAccount[account] == nil {
			order = append(order, account)
		}
		key := repostKey{statusID: repost.Repost.ID, account: strings.ToLower(account)}
		if !repostKeySeen[key] {
			repostKeySeen[key] = true
			repostKeys = append(repostKeys, key)
		}
		if repost.DeletedAt == "" {
			repostLive[key] = true
		} else if repostDeleted[key] == "" {
			repostDeleted[key] = repost.DeletedAt
		}
		known, knownErr := rowExists(ctx, tx, `SELECT 1 FROM x_reposts WHERE status_id=? AND account_handle=?`, repost.Repost.ID, strings.ToLower(account))
		if knownErr != nil {
			return XArchiveResult{}, ErrSourceWrite
		}
		if known {
			out.RepostsKnown++
		} else {
			out.RepostsAdded++
		}
		byAccount[account] = append(byAccount[account], repost.Repost)
	}
	for _, account := range order {
		if _, err = writeXReposts(ctx, tx, account, byAccount[account], now); err != nil {
			return XArchiveResult{}, ErrSourceWrite
		}
	}
	for _, key := range repostKeys {
		gone := existingRepostDeleted[key.statusID+"\x00"+key.account]
		if gone == "" && !repostLive[key] && repostDeleted[key] != "" {
			gone = repostDeleted[key]
			out.RepostsMarkedDeleted++
		}
		if gone != "" {
			if _, err = tx.ExecContext(ctx, `UPDATE x_reposts SET upstream_deleted_at=? WHERE status_id=? AND account_handle=?`, gone, key.statusID, key.account); err != nil {
				return XArchiveResult{}, ErrSourceWrite
			}
		}
	}
	for id, gone := range existingStatusDeleted {
		if _, err = tx.ExecContext(ctx, `UPDATE x_statuses SET upstream_deleted_at=? WHERE id=? AND upstream_deleted_at IS NULL`, gone, id); err != nil {
			return XArchiveResult{}, ErrSourceWrite
		}
	}
	for id, deletedAt := range archive.DeletedStatuses {
		if existingStatusDeleted[id] != "" {
			continue
		}
		gone := deletedAt
		if gone == "" {
			gone = now
		}
		if _, err = tx.ExecContext(ctx, `UPDATE x_statuses SET upstream_deleted_at=? WHERE id=? AND upstream_deleted_at IS NULL`, gone, id); err != nil {
			return XArchiveResult{}, ErrSourceWrite
		}
	}
	if err = bumpRevision(ctx, tx, now); err != nil {
		return XArchiveResult{}, ErrSourceWrite
	}
	waiting, err := archiveWaitingFiles(ctx, tx, archive)
	if err != nil {
		return XArchiveResult{}, ErrSourceWrite
	}
	out.Files = len(waiting)
	if dryRun {
		return out, nil
	}
	if tx.Commit() != nil {
		return XArchiveResult{}, ErrSourceWrite
	}
	return out, nil
}

// CopyXArchiveFiles fills the X media assets that wait for a file the
// archive holds, each in its own write, so an interrupted copy resumes where
// it stopped. unusable counts the files left out: missing, changed since the
// archive recorded them, or of a type the cache does not take.
func (s *Store) CopyXArchiveFiles(ctx context.Context, archive *XArchive) (copied, unusable int, err error) {
	if s == nil || s.db == nil || !s.workflowWritable || archive == nil {
		return 0, 0, ErrSourceWrite
	}
	waiting, err := archiveWaitingFiles(ctx, s.db, archive)
	if err != nil {
		return 0, 0, ErrSourceWrite
	}
	if len(waiting) == 0 {
		return 0, 0, nil
	}
	root, err := os.OpenRoot(archive.Dir)
	if err != nil {
		return 0, 0, ErrXArchiveInvalid
	}
	defer root.Close()
	for _, asset := range waiting {
		if err = ctx.Err(); err != nil {
			return copied, unusable, err
		}
		err = s.saveXArchiveFile(ctx, root, asset, archive.Files[asset.ID])
		switch {
		case errors.Is(err, errXArchiveFile):
			unusable++
		case err != nil:
			return copied, unusable, err
		default:
			copied++
		}
	}
	return copied, unusable, nil
}

func readDeletedStatuses(ctx context.Context, q xQueryer) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, upstream_deleted_at FROM x_statuses WHERE upstream_deleted_at IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, at string
		if err = rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}

func readDeletedReposts(ctx context.Context, q xQueryer) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT status_id, account_handle, upstream_deleted_at FROM x_reposts WHERE upstream_deleted_at IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, account, at string
		if err = rows.Scan(&id, &account, &at); err != nil {
			return nil, err
		}
		out[id+"\x00"+strings.ToLower(account)] = at
	}
	return out, rows.Err()
}

// importArchivePost writes one archive post as the account's own post. A
// stored post the operator or a repost deleted, or a promoted one, keeps its
// record. A deletion the board recorded stays; the archive's is added when
// the board has none.
func importArchivePost(ctx context.Context, tx *sql.Tx, account string, post XArchivePost, now string, out *XArchiveResult) error {
	p := post.Post
	p.AccountHandle = account
	var owner, deletedAt sql.NullString
	var removed, promoted bool
	err := tx.QueryRowContext(ctx, `SELECT account_handle, deleted_at IS NOT NULL, promoted_at IS NOT NULL, upstream_deleted_at FROM posts WHERE id=? AND source='x'`, p.ID).
		Scan(&owner, &removed, &promoted, &deletedAt)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if exists && (removed || promoted) {
		out.Kept++
		return nil
	}
	if exists && owner.Valid && !strings.EqualFold(owner.String, account) {
		// An earlier import filed it under another account; the archive
		// names its owner.
		if _, err = tx.ExecContext(ctx, `UPDATE posts SET account_handle=? WHERE id=?`, account, p.ID); err != nil {
			return err
		}
		out.Reassigned++
	}
	stored, err := writeXPostAs(ctx, tx, account, p, now, true)
	if err != nil {
		return err
	}
	if !stored {
		out.Kept++
		return nil
	}
	gone := deletedAt.String
	if gone == "" && post.DeletedAt != "" {
		gone = post.DeletedAt
		out.MarkedDeleted++
	}
	if gone != "" {
		if _, err = tx.ExecContext(ctx, `UPDATE posts SET upstream_deleted_at=? WHERE id=?`, gone, p.ID); err != nil {
			return err
		}
	}
	if exists {
		out.Updated++
	} else {
		out.Added++
	}
	return nil
}

// archiveWaitingFiles lists the X media assets that are not ready and whose
// file the archive holds, in ID order.
func archiveWaitingFiles(ctx context.Context, q xQueryer, archive *XArchive) ([]PendingMedia, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, source, source_url FROM media_assets WHERE source IN ('x',?) AND status<>'ready' ORDER BY id`, mediaSourceXVideo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PendingMedia{}
	for rows.Next() {
		var asset PendingMedia
		if err = rows.Scan(&asset.ID, &asset.Source, &asset.SourceURL); err != nil {
			return nil, err
		}
		if _, held := archive.Files[asset.ID]; held {
			out = append(out, asset)
		}
	}
	return out, rows.Err()
}

// saveXArchiveFile stores the archive's file for a waiting asset once its
// SHA-256 matches the archive's record: an MP4 file for an X video file, an
// image the cache takes for any other. errXArchiveFile reports a file that
// is missing, changed or of another type.
func (s *Store) saveXArchiveFile(ctx context.Context, root *os.Root, asset PendingMedia, file XArchiveFile) error {
	f, err := root.Open(filepath.FromSlash(file.Path))
	if err != nil {
		return errXArchiveFile
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != file.Size {
		return errXArchiveFile
	}
	if asset.Source == mediaSourceXVideo {
		hash := sha256.New()
		if _, err = io.Copy(hash, f); err != nil || hex.EncodeToString(hash.Sum(nil)) != file.SHA256 {
			return errXArchiveFile
		}
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			return errXArchiveFile
		}
		err = s.SaveVideoFile(ctx, asset, f, maxCachedVideoBytes, "", "")
		if errors.Is(err, ErrVideoFileInvalid) || errors.Is(err, ErrVideoFileTooLarge) || errors.Is(err, ErrVideoFileBody) {
			return errXArchiveFile
		}
		return err
	}
	content, err := io.ReadAll(io.LimitReader(f, maxCachedMediaBytes+1))
	if err != nil || len(content) > maxCachedMediaBytes {
		return errXArchiveFile
	}
	sum := sha256.Sum256(content)
	mime := mediaformat.Sniff(content)
	if hex.EncodeToString(sum[:]) != file.SHA256 || !strings.HasPrefix(mime, "image/") || mediaformat.Extension(mime) == "" {
		return errXArchiveFile
	}
	return s.SaveMediaDownload(ctx, asset, content, mime, "", "", "ready", "")
}
