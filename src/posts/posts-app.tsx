import type {
  ArchiveSnapshot,
  MediaItem,
  PostArchiveItem,
  PostArchiveKind,
} from "@/types"
import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { ArrowUp } from "lucide-react"

import { useAppSettings } from "@/app-settings"
import { cdnUrl } from "@/lib/cdn"
import { MediaDialog, stepIndex } from "@/site/media-dialog"
import { usePageMeta } from "@/site/page-meta"
import { SiteFooter, SiteHeader, SkipLink } from "@/site/site-shell"
import {
  ArchiveMonthBar,
  ArchiveState,
} from "@/dashboard/components/archive-dialog"
import { monthKeyOf } from "@/dashboard/components/month-picker"
import { PostMediaView } from "@/dashboard/components/post-wall"
import {
  dateKey,
  formatDayWeekday,
  formatMonth,
  japanToday,
  monthStartOf,
} from "@/dashboard/format"
import {
  rememberedPostTimeline,
  timelineStartPage,
  useArchive,
  useNow,
  usePostArchiveIndex,
} from "@/dashboard/use-dashboard"
import { AccountBand, AccountMenu } from "./account-band"
import { ActivityMap } from "./activity-map"
import { itemTime } from "./blocks"
import { KindMenu, KindTabs } from "./kind-tabs"
import { postsHref, usePostsLocation, type PostsView } from "./navigation"
import { PostTimeline } from "./post-timeline"
import { AccountMenuSkeleton, RailSkeleton } from "./skeletons"
import { monthCount, nearestMonth } from "./timeline"
import "@/dashboard/styles/base.css"
import "@/dashboard/styles/posts.css"
import "@/dashboard/styles/month-dialogs.css"
import "./posts.css"
import "./post-blocks.css"
import "./skeletons.css"

interface ViewerImage {
  url: string
  alt?: string
  kind?: MediaItem["kind"]
  href?: string
}

type ViewerCandidate = Omit<ViewerImage, "url"> & { url: string | null }

/** The first day of a `YYYY-MM` month, as a local Date. */
function monthFromKey(key: string) {
  const [year, month] = key.split("-").map(Number)
  return new Date(year, month - 1, 1)
}

/** A `YYYY-MM-DD` day, as a local Date. */
function dayFromKey(key: string) {
  const [year, month, day] = key.split("-").map(Number)
  return new Date(year, month - 1, day)
}

/**
 * Where the timeline this document read last started, when it is the kind's
 * and the account's and holds the address's month: a return to the page by
 * back or forward resumes it, and the site's navigation restores the scroll.
 */
function resumedStart(view: PostsView) {
  const remembered = rememberedPostTimeline()
  if (
    !view.month ||
    remembered?.start.account !== view.account ||
    remembered.start.kind !== (view.kind ?? "post")
  )
    return null
  const month = view.month
  return remembered.snapshot.items.some((item) =>
    dateKey(itemTime(item)).startsWith(month),
  )
    ? remembered.start
    : null
}

/** What an empty timeline of a kind says. */
const emptyTitles: Record<PostArchiveKind, string> = {
  post: "posts.empty",
  reply: "posts.emptyReplies",
  repost: "posts.emptyReposts",
  all: "posts.empty",
}

export function PostsApp() {
  const { locale, t } = useAppSettings()
  const now = useNow()
  const [view, show] = usePostsLocation()
  const kind = view.kind ?? "post"
  const {
    index,
    error: indexError,
    revision: indexRevision,
    retry: retryIndex,
  } = usePostArchiveIndex(kind)
  // While another kind's index loads, the rail keeps the last one shown.
  const shownIndexRef = useRef(index)
  if (index) shownIndexRef.current = index
  const railIndex = index ?? shownIndexRef.current
  // No index to show yet, and its read has not failed: stand-ins hold the
  // rail's and the account menu's places.
  const indexPending = !railIndex && indexRevision === undefined
  const indexFailed = Boolean(indexError && !index)

  usePageMeta(t("posts.metaTitle"), t("posts.metaDescription"))

  const account = view.account
  const filter = account?.toLowerCase() || null

  const [resumed, setResumed] = useState(() => resumedStart(view))
  // The month the timeline starts from: the one the address named when the
  // page opened or a month was chosen that is not loaded; null starts from
  // the newest post.
  const [anchor, setAnchor] = useState<string | null>(
    resumed ? resumed.anchor : view.month,
  )
  // The remembered place holds only until the timeline leaves it: coming
  // back to the same account and month later places it from the index.
  if (resumed && (resumed.anchor !== anchor || resumed.account !== account))
    setResumed(null)
  const [jump, setJump] = useState<{ month: string; nonce: number } | null>(
    view.month && !resumed ? { month: view.month, nonce: 1 } : null,
  )
  const jumpTo = useCallback(
    (month: string) =>
      setJump((current) => ({ month, nonce: (current?.nonce || 0) + 1 })),
    [],
  )

  // A chosen month waits for this visit's month index, which places it on
  // its page; without the index it starts from the month itself. The newest
  // posts read alongside the index, and a resumed timeline keeps its place.
  const request = useMemo(() => {
    let startPage: number | undefined
    if (anchor && resumed?.anchor === anchor && resumed.account === account)
      startPage = resumed.startPage
    else if (anchor && index && indexRevision != null)
      startPage = timelineStartPage("posts", index.months, anchor, filter)
    else if (anchor && indexRevision === undefined) return null
    return {
      kind: "posts" as const,
      monthStart: monthStartOf(japanToday()),
      account,
      postKind: kind,
      anchor: anchor ? monthFromKey(anchor) : null,
      startPage,
    }
  }, [index, indexRevision, resumed, account, anchor, filter, kind])
  const archive = useArchive<PostArchiveItem>(request, indexRevision)
  const posts = archive.archive as ArchiveSnapshot<PostArchiveItem> | null
  const firstPage = posts?.firstPage ?? 1
  const reloadArchive = archive.reload
  const retryReads = useCallback(() => {
    if (indexFailed) retryIndex()
    void reloadArchive()
  }, [indexFailed, retryIndex, reloadArchive])

  const loadedMonths = useMemo(
    () => [
      ...new Set(
        (posts?.items || []).map((item) => dateKey(itemTime(item)).slice(0, 7)),
      ),
    ],
    [posts],
  )
  const loadedRef = useRef(loadedMonths)
  loadedRef.current = loadedMonths

  const monthCounts = useMemo(
    () =>
      index
        ? new Map(
            index.months.map((month) => [
              month.month,
              monthCount(month, filter),
            ]),
          )
        : null,
    [index, filter],
  )

  // The month in view follows the scroll, and the address follows it without
  // a new history entry; the newest month leaves the address bare.
  const [visible, setVisible] = useState<string | null>(null)
  // The day in view, which the narrow screens' month bar names.
  const [visibleDay, setVisibleDay] = useState<string | null>(null)
  const atNewest = firstPage === 1 && (!visible || visible === loadedMonths[0])
  useEffect(() => {
    // A month from the timeline shown before a change of kind or account
    // waits for the new timeline to report its own.
    if (!visible || !loadedRef.current.includes(visible)) return
    const href = postsHref({
      month:
        firstPage === 1 && visible === loadedRef.current[0] ? null : visible,
      account,
      kind,
    })
    if (`${window.location.pathname}${window.location.search}` !== href)
      window.history.replaceState(window.history.state, "", href)
  }, [visible, firstPage, account, kind])

  // The timeline's top, to return to when it restarts from the newest post:
  // its scroll margin keeps the first posts clear of the sticky bars.
  const timelineRef = useRef<HTMLDivElement>(null)
  const toTimelineTop = useCallback(() => {
    const column = timelineRef.current
    if (!column) return
    const margin = parseFloat(getComputedStyle(column).scrollMarginTop) || 0
    const top = column.getBoundingClientRect().top - margin
    if (top < 0) window.scrollBy({ top, behavior: "instant" })
  }, [])

  // A view from the address (a choice, or back and forward) scrolls to its
  // month when it is loaded and otherwise restarts the timeline there.
  const shownView = useRef(view)
  useEffect(() => {
    const previous = shownView.current
    if (previous === view) return
    shownView.current = view
    const sameAccount =
      previous.account === view.account && previous.kind === view.kind
    if (!view.month) {
      setAnchor(null)
      setJump(null)
      setVisible(null)
      setVisibleDay(null)
      toTimelineTop()
      return
    }
    if (!sameAccount || !loadedRef.current.includes(view.month))
      setAnchor(view.month)
    jumpTo(view.month)
  }, [view, jumpTo, toTimelineTop])

  const chooseMonth = useCallback(
    (month: string) => {
      const target =
        (index ? nearestMonth(index.months, month, filter) : month) ?? month
      show({ month: target, account, kind })
    },
    [index, filter, account, kind, show],
  )
  const setAccount = useCallback(
    (next: string | null) => {
      const nextFilter = next?.toLowerCase() || null
      const target =
        index && visible && !atNewest
          ? nearestMonth(index.months, visible, nextFilter)
          : null
      const newest = index ? nearestMonth(index.months, null, nextFilter) : null
      show({ month: target === newest ? null : target, account: next, kind })
    },
    [index, visible, atNewest, kind, show],
  )
  const showNewest = useCallback(
    () => show({ month: null, account, kind }),
    [show, account, kind],
  )
  // Another kind starts from its newest items, keeping the account.
  const chooseKind = useCallback(
    (next: PostArchiveKind) => show({ month: null, account, kind: next }),
    [show, account],
  )

  const pickerButtonRef = useRef<HTMLButtonElement>(null)
  const [pickerOpen, setPickerOpen] = useState(false)
  const shownMonth = visible ?? loadedMonths[0] ?? anchor
  const shownDay =
    visibleDay && shownMonth && visibleDay.startsWith(shownMonth)
      ? formatDayWeekday(dayFromKey(visibleDay), locale)
      : null
  const shownCount = shownMonth ? monthCounts?.get(shownMonth) : undefined
  const thisMonth = monthStartOf(japanToday())
  const newestKey = index?.months.at(-1)?.month ?? null
  const latestMonth =
    newestKey && monthFromKey(newestKey) > thisMonth
      ? monthFromKey(newestKey)
      : thisMonth

  const [viewer, setViewer] = useState<{
    items: ViewerImage[]
    index: number
  } | null>(null)
  const openImages = useCallback((items: ViewerCandidate[], at: number) => {
    const ready = items.filter((item): item is ViewerImage => Boolean(item.url))
    if (ready.length) setViewer({ items: ready, index: Math.max(0, at) })
  }, [])
  const closeViewer = useCallback(() => setViewer(null), [])
  const stepViewer = useCallback(
    (offset: number) =>
      setViewer((current) =>
        current
          ? {
              ...current,
              index: stepIndex(current.index, offset, current.items.length),
            }
          : current,
      ),
    [],
  )

  const kanoAvatar = cdnUrl("/assets/kano-avatar.jpg")
  // Wide windows show the account cards in the rail, narrower ones a menu
  // at the start of the month bar; CSS shows one of the two.
  const accountProps = railIndex
    ? {
        accounts: railIndex.accounts,
        bilibiliAccounts: railIndex.bilibiliAccounts,
        months: railIndex.months,
        avatars: posts?.accountAvatars ?? railIndex.accountAvatars,
        account,
        setAccount,
        locale,
        t,
      }
    : null
  return (
    <div className="site posts" id="top">
      <SkipLink href="#posts-content">{t("posts.skip")}</SkipLink>
      <SiteHeader page="posts" />

      <main className="site-main" id="posts-content">
        <section className="posts-page" aria-labelledby="posts-title">
          <h1 id="posts-title" className="sr-only">
            {t("posts.title")}
          </h1>

          <div className="posts-bar">
            {accountProps ? (
              <AccountMenu {...accountProps} />
            ) : indexPending ? (
              <AccountMenuSkeleton chosen={Boolean(account)} />
            ) : null}
            <ArchiveMonthBar
              monthStart={shownMonth ? monthFromKey(shownMonth) : thisMonth}
              onMonthChange={(month) => chooseMonth(monthKeyOf(month))}
              latestMonth={latestMonth}
              detail={shownDay}
              picker={{
                counts: monthCounts,
                countLabel: (count) => t("feed.monthCount", { count }),
              }}
              timeline={{
                resetKey: `${anchor || "newest"}:${account || ""}:${kind}`,
              }}
              pickerOpen={pickerOpen}
              setPickerOpen={setPickerOpen}
              pickerButtonRef={pickerButtonRef}
              locale={locale}
              t={t}
            />
            <KindMenu kind={kind} onChoose={chooseKind} t={t} />
          </div>
          {/*
           * Narrower windows: away from the newest month, a way back to it,
           * floating over the timeline; it follows the bar for the keyboard.
           */}
          {atNewest ? null : (
            <button
              type="button"
              className="pill-button posts-latest"
              onClick={showNewest}
            >
              <ArrowUp aria-hidden="true" />
              {t("common.latest")}
            </button>
          )}

          <div className="posts-layout">
            {railIndex?.months.length ? (
              <aside
                className={`posts-rail${index ? "" : " is-stale"}`}
                aria-busy={(!index && !indexFailed) || undefined}
              >
                {accountProps ? <AccountBand {...accountProps} /> : null}
                <ActivityMap
                  months={railIndex.months}
                  filter={filter}
                  shown={shownMonth}
                  onChoose={chooseMonth}
                  locale={locale}
                  t={t}
                />
              </aside>
            ) : indexPending ? (
              <RailSkeleton />
            ) : null}
            <div className="posts-column" ref={timelineRef}>
              {/*
               * Wide windows: the month in view and the kind tabs stick over
               * the column; the timeline's headings name the months for
               * screen readers.
               */}
              <div className="posts-column-bar">
                <p className="posts-column-month" aria-hidden="true">
                  <span>
                    {formatMonth(
                      shownMonth ? monthFromKey(shownMonth) : thisMonth,
                      locale,
                    )}
                  </span>
                  {shownCount != null ? (
                    <small>{t("feed.monthCount", { count: shownCount })}</small>
                  ) : null}
                </p>
                <KindTabs
                  kind={kind}
                  href={(next) => postsHref({ account, kind: next })}
                  onChoose={chooseKind}
                  t={t}
                />
              </div>
              {/* The timeline's own error, when it has one, retries both. */}
              {indexFailed && (!archive.error || archive.moreFailed) ? (
                <ArchiveState
                  error={indexError}
                  onRetry={retryIndex}
                  loading={false}
                  empty={false}
                  emptyTitle=""
                  onJump={() => {}}
                  locale={locale}
                  t={t}
                />
              ) : null}
              <PostTimeline
                archive={posts}
                isLoading={archive.isLoading || !request}
                error={archive.error}
                moreFailed={archive.moreFailed}
                onRetry={retryReads}
                onLoadMore={archive.loadMore}
                onNewer={firstPage > 1 ? archive.loadNewer : showNewest}
                monthCounts={monthCounts}
                jump={jump}
                onVisibleMonth={setVisible}
                onVisibleDay={setVisibleDay}
                emptyTitle={t(emptyTitles[kind])}
                avatarUrl={kanoAvatar}
                accountAvatars={posts?.accountAvatars ?? index?.accountAvatars}
                locale={locale}
                now={now}
                t={t}
                onOpenMedia={openImages}
              />
            </div>
          </div>
        </section>
      </main>

      <SiteFooter />
      <MediaDialog
        items={viewer?.items}
        index={viewer?.index || 0}
        label={t("feed.openMedia")}
        onClose={closeViewer}
        onStep={stepViewer}
        renderImage={(item) => <PostMediaView item={item} t={t} />}
      />
    </div>
  )
}
