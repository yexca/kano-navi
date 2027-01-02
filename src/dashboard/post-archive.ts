import { useCallback, useEffect, useMemo, useRef, useState } from "react"

import type {
  ArchiveMonth,
  ArchiveSnapshot,
  PostArchiveItem,
  PostArchiveKind,
} from "@/types"
import { createRequestScope } from "../lib/polling"
import { readScopedJson } from "./api"
import {
  type ArchiveRequest,
  monthIndexes,
  postMonthIndexUrl,
  readArchiveMonth,
  readArchivePage,
} from "./archive-query"
import { localDateKey } from "./format"
import { STORED_READ_MAX_AGE_MS } from "./snapshot-cache"

/** The post archive page's index: its months and the accounts it filters. */
export interface PostArchiveIndex {
  months: ArchiveMonth[]
  /** X handles: the board's accounts, then the archive-only ones. */
  accounts: string[]
  bilibiliAccounts: string[]
  accountAvatars: Record<string, string | null>
  revision: number
}

function stringList(value: unknown) {
  return Array.isArray(value)
    ? value.filter((item): item is string => typeof item === "string")
    : []
}

/** A post month index answer as the page uses it, or an error. */
function readPostArchiveIndex(result: any): PostArchiveIndex {
  if (!Array.isArray(result?.months) || !Number.isInteger(result.revision))
    throw new Error("Invalid month index")
  const accounts = result.accounts ?? {}
  return {
    months: (result.months as unknown[])
      .map((month) => readArchiveMonth(month, monthIndexes.posts.counts))
      .filter((month): month is ArchiveMonth => month !== null),
    accounts: stringList(accounts.x),
    bilibiliAccounts: stringList(accounts.bilibili),
    accountAvatars:
      result.accountAvatars && typeof result.accountAvatars === "object"
        ? result.accountAvatars
        : {},
    revision: result.revision,
  }
}

/**
 * The post archive page's last reads, so a return to the page shows them at
 * once and reads them again only when the month index names another
 * revision. This document keeps each kind's index and the last timeline as
 * loaded; localStorage keeps each kind's index and the newest page of the
 * last few timelines from their newest post, for a week. A change to the
 * shape of either answer or to the posts' page size takes a new key.
 */
export const POST_ARCHIVE_CACHE_KEY = "kano-post-archive-v4"
/** Earlier keys, removed on the next write. */
const POST_ARCHIVE_RETIRED_KEYS = [
  "kano-post-archive-v1",
  "kano-post-archive-v2",
  "kano-post-archive-v3",
]
const POST_ARCHIVE_STORED_TIMELINES = 3

/** Where a post timeline starts, as the archive page asked for it. */
export interface PostTimelineStart {
  kind: PostArchiveKind
  account: string | null
  /** A `YYYY-MM` month, or null for the newest post. */
  anchor: string | null
  startPage?: number
}

const postArchiveMemory: {
  indexes: Partial<Record<PostArchiveKind, PostArchiveIndex>>
  timeline: {
    key: string
    start: PostTimelineStart
    snapshot: ArchiveSnapshot<unknown>
  } | null
} = { indexes: {}, timeline: null }

type StoredEntry = { savedAt: number; value: unknown }
type StoredPostArchive = {
  /** The posts' index. */
  index?: StoredEntry
  /** The other kinds' indexes. */
  indexes?: Partial<Record<PostArchiveKind, StoredEntry>>
  timelines: (StoredEntry & { key: string })[]
}

function readStoredPostArchive(): StoredPostArchive {
  try {
    const stored = JSON.parse(
      window.localStorage.getItem(POST_ARCHIVE_CACHE_KEY) || "null",
    )
    return {
      index: stored?.index,
      indexes:
        stored?.indexes && typeof stored.indexes === "object"
          ? stored.indexes
          : {},
      timelines: Array.isArray(stored?.timelines) ? stored.timelines : [],
    }
  } catch {
    return { timelines: [] }
  }
}

function writeStoredPostArchive(
  change: (stored: StoredPostArchive) => StoredPostArchive,
) {
  try {
    for (const key of POST_ARCHIVE_RETIRED_KEYS)
      window.localStorage.removeItem(key)
    window.localStorage.setItem(
      POST_ARCHIVE_CACHE_KEY,
      JSON.stringify(change(readStoredPostArchive())),
    )
  } catch {
    // Without storage the next visit reads the page as it opens.
  }
}

/** A stored value under a week old that `read` accepts, or null. */
function storedValue<T>(
  entry: StoredEntry | undefined,
  read: (value: unknown) => T,
) {
  const age = Date.now() - (entry?.savedAt ?? Number.NaN)
  if (!(age >= 0 && age <= STORED_READ_MAX_AGE_MS)) return null
  try {
    return read(entry!.value)
  } catch {
    return null
  }
}

function restoredPostIndex(kind: PostArchiveKind) {
  const stored = readStoredPostArchive()
  return (
    postArchiveMemory.indexes[kind] ??
    storedValue(
      kind === "post" ? stored.index : stored.indexes?.[kind],
      readPostArchiveIndex,
    )
  )
}

/** The post timeline this document or browser last loaded under `key`. */
export function restoredPostTimeline(
  key: string,
): ArchiveSnapshot<unknown> | null {
  if (postArchiveMemory.timeline?.key === key)
    return postArchiveMemory.timeline.snapshot
  const stored = readStoredPostArchive().timelines.find(
    (entry) => entry.key === key,
  )
  const page = storedValue(stored, readArchivePage)
  return page && { ...page, firstPage: 1 }
}

/**
 * Keeps a post timeline's run, and in localStorage its first page as read
 * when the timeline starts from the newest post.
 */
export function rememberPostTimeline(
  key: string,
  request: ArchiveRequest,
  snapshot: ArchiveSnapshot<unknown>,
  firstPage: ArchiveSnapshot<unknown> | null,
) {
  const start = {
    kind: request.postKind ?? "post",
    account: request.account ?? null,
    anchor: request.anchor ? localDateKey(request.anchor).slice(0, 7) : null,
    startPage: request.startPage,
  }
  postArchiveMemory.timeline = { key, start, snapshot }
  if (!firstPage || start.anchor) return
  writeStoredPostArchive((stored) => ({
    ...stored,
    timelines: [
      { key, savedAt: Date.now(), value: firstPage },
      ...stored.timelines.filter((entry) => entry.key !== key),
    ].slice(0, POST_ARCHIVE_STORED_TIMELINES),
  }))
}

/**
 * The post timeline this document read last, where it started and what it
 * loaded, so a return to the archive page can resume it.
 */
export function rememberedPostTimeline() {
  const timeline = postArchiveMemory.timeline
  return (
    timeline && {
      start: timeline.start,
      snapshot: timeline.snapshot as ArchiveSnapshot<PostArchiveItem>,
    }
  )
}

/**
 * Reads a kind's post month index once a visit for the archive page, with
 * the accounts the page filters by, showing the kind's last known index until
 * it arrives. `revision` is the read's revision once it arrives, null after a
 * failed read and undefined before. `retry` reads it again after a failure.
 */
export function usePostArchiveIndex(kind: PostArchiveKind = "post") {
  const scope = useMemo(() => createRequestScope(), [])
  const [attempt, setAttempt] = useState(0)
  const [state, setState] = useState<{
    kind: PostArchiveKind
    index: PostArchiveIndex | null
    error: Error | null
    read: boolean
  }>(() => ({
    kind,
    index: restoredPostIndex(kind),
    error: null,
    read: false,
  }))
  // The kinds this visit has read: a return to one keeps its read.
  const readKinds = useRef(new Map<PostArchiveKind, PostArchiveIndex>())
  // Another kind shows its own last known index until its read arrives.
  if (state.kind !== kind) {
    const read = readKinds.current.get(kind)
    setState({
      kind,
      index: read ?? restoredPostIndex(kind),
      error: null,
      read: Boolean(read),
    })
  }

  useEffect(() => {
    scope.activate()
    return () => scope.dispose()
  }, [scope])

  useEffect(() => {
    if (readKinds.current.has(kind)) return undefined
    scope
      .run("index", async (signal) => {
        const result = await readScopedJson(postMonthIndexUrl(kind), signal)
        return { result, index: readPostArchiveIndex(result) }
      })
      .then(
        ({ result, index }) => {
          postArchiveMemory.indexes[kind] = index
          readKinds.current.set(kind, index)
          const entry = { savedAt: Date.now(), value: result }
          writeStoredPostArchive((stored) =>
            kind === "post"
              ? { ...stored, index: entry }
              : { ...stored, indexes: { ...stored.indexes, [kind]: entry } },
          )
          setState({ kind, index, error: null, read: true })
        },
        (caught: unknown) => {
          if (caught instanceof Error && caught.name === "AbortError") return
          setState((value) =>
            value.kind === kind
              ? {
                  ...value,
                  error:
                    caught instanceof Error
                      ? caught
                      : new Error(String(caught)),
                }
              : value,
          )
        },
      )
    return () => scope.cancelKey("index")
  }, [attempt, kind, scope])

  const retry = useCallback(() => setAttempt((value) => value + 1), [])
  const revision =
    state.read && state.index
      ? state.index.revision
      : state.error
        ? null
        : undefined
  return { index: state.index, error: state.error, revision, retry }
}
