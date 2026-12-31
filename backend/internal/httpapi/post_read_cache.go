package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"
)

// postReadComputeTimeout bounds one shared post read, which runs detached
// from the request that started it so a departing client does not fail the
// readers waiting on it.
const postReadComputeTimeout = 15 * time.Second

// postReadCacheEntries bounds the prepared post reads kept for the current
// revision: the month index and the pages visitors read, each of at most 50
// posts.
const postReadCacheEntries = 64

var errPostReadEncoding = errors.New("post read could not be encoded")

// postReadKey names one post read: the durable revision it was computed at
// and its normalized request.
type postReadKey struct {
	revision int64
	request  string
}

// errPostReadAbandoned is a shared read whose computation never returned.
var errPostReadAbandoned = errors.New("post read abandoned")

type postReadCall struct {
	done     chan struct{}
	prepared preparedBody
	err      error
}

// postReadCache holds the prepared post archive reads of the newest
// revision it has seen. Posts carry no time-derived fields, so an entry stays
// current until the revision changes; the revision is read from SQLite on
// each request, so writes by another process end it as well. Readers that
// miss together share one computation, and storing a newer revision drops
// every older entry. Once full, the oldest entry gives way.
type postReadCache struct {
	mu       sync.Mutex
	revision int64
	entries  map[string]preparedBody
	order    []string
	calls    map[postReadKey]*postReadCall
}

func newPostReadCache() *postReadCache {
	return &postReadCache{entries: map[string]preparedBody{}, calls: map[postReadKey]*postReadCall{}}
}

// get returns the prepared read for key, or computes it with compute, which
// concurrent callers of the same key share. A failed computation is not kept.
func (c *postReadCache) get(ctx context.Context, key postReadKey, compute func() (preparedBody, error)) (preparedBody, error) {
	if c == nil {
		return compute()
	}
	c.mu.Lock()
	if prepared, ok := c.entries[key.request]; ok && key.revision == c.revision {
		c.mu.Unlock()
		return prepared, nil
	}
	if call := c.calls[key]; call != nil {
		c.mu.Unlock()
		select {
		case <-call.done:
			return call.prepared, call.err
		case <-ctx.Done():
			return preparedBody{}, ctx.Err()
		}
	}
	// The call fails until compute returns, so a compute that panics is
	// neither kept nor handed to the readers waiting on it.
	call := &postReadCall{done: make(chan struct{}), err: errPostReadAbandoned}
	c.calls[key] = call
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.calls, key)
		if call.err == nil {
			c.store(key, call.prepared)
		}
		c.mu.Unlock()
		close(call.done)
	}()
	call.prepared, call.err = compute()
	return call.prepared, call.err
}

// store keeps a computed read under the lock. An older revision's read never
// replaces the newer revision's entries.
func (c *postReadCache) store(key postReadKey, prepared preparedBody) {
	if key.revision < c.revision {
		return
	}
	if key.revision > c.revision {
		c.revision = key.revision
		c.entries = map[string]preparedBody{}
		c.order = nil
	}
	if _, ok := c.entries[key.request]; !ok {
		if len(c.order) >= postReadCacheEntries {
			delete(c.entries, c.order[0])
			c.order = c.order[1:]
		}
		c.order = append(c.order, key.request)
	}
	c.entries[key.request] = prepared
}

// postRead is one post archive read: its normalized request, which names it
// in the cache, and how to compute its payload.
type postRead struct {
	request string
	read    func(context.Context) (map[string]any, error)
}

// prepare computes the read's payload as the body to send.
func (p postRead) prepare(ctx context.Context) (preparedBody, error) {
	payload, err := p.read(ctx)
	if err != nil {
		return preparedBody{}, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return preparedBody{}, errPostReadEncoding
	}
	return preparedBody{body: body, etag: revalidatedETag(body)}, nil
}

// cachedPostRead answers a read from the cache at a revision, or computes
// and keeps it.
func (h *Handler) cachedPostRead(ctx context.Context, revision int64, read postRead) (preparedBody, error) {
	return h.postReads.get(ctx, postReadKey{revision: revision, request: read.request}, func() (preparedBody, error) {
		compute, cancel := context.WithTimeout(context.WithoutCancel(ctx), postReadComputeTimeout)
		defer cancel()
		return read.prepare(compute)
	})
}

// servePostRead answers a post archive read from the cache at the current
// revision, or computes it when it misses. Without a revision nothing is
// reused.
func (h *Handler) servePostRead(w http.ResponseWriter, r *http.Request, read postRead) {
	var prepared preparedBody
	var err error
	if revision, revisionErr := h.store.GetDashboardRevision(r.Context()); revisionErr != nil {
		prepared, err = read.prepare(r.Context())
	} else {
		prepared, err = h.cachedPostRead(r.Context(), revision, read)
	}
	switch {
	case errors.Is(err, errPostReadEncoding), errors.Is(err, errPostReadAbandoned):
		writeInternalError(w, err)
	case err != nil:
		writeArchiveError(w, err)
	default:
		writePreparedJSON(w, r, prepared.body, prepared.etag)
	}
}
