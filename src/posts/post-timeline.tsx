import type {
  ArchiveSnapshot,
  Locale,
  MediaItem,
  PostArchiveItem,
  Translator,
} from "@/types"
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react"
import { ChevronUp } from "lucide-react"

import { isBirthday } from "@/lib/birthday"
import { BirthdayMark } from "@/site/birthday-mark"
import { EmptyNote } from "@/site/site-shell"
import {
  ArchiveMore,
  ArchiveState,
} from "@/dashboard/components/archive-dialog"
import { formatLongDate, formatMonth, formatWeekday } from "@/dashboard/format"
import { blockSize, groupBlocksByDay } from "./blocks"
import { useDeferredLayout } from "./deferred-layout"
import { PostBlock } from "./post-block"
import { RepostGroup } from "./repost-group"
import { TimelineSkeleton } from "./skeletons"

/** How far below the viewport's top a month header still counts as shown. */
const VISIBLE_MONTH_OFFSET = 140
/** How far below the sticky controls a day's top still counts as shown. */
const VISIBLE_DAY_SLACK = 8
/**
 * How far above the end the next page is asked for, in pixels: a fast flick
 * covers about 4000 a second, and a page takes a second or more on a slow
 * connection that is loading pictures too.
 */
const READ_AHEAD = 6000

function dayFromKey(key: string) {
  const [year, month, day] = key.split("-").map(Number)
  return new Date(year, month - 1, day)
}

/**
 * Keeps an element at a viewport offset while the posts around it settle:
 * images above it that finish loading would push it away. Each resize of the
 * list re-aligns it, for a second at most, and the hold ends as soon as the
 * reader scrolls or presses a key.
 */
function holdInView(
  list: HTMLElement,
  find: () => HTMLElement | null,
  top: number,
) {
  const events = ["wheel", "touchstart", "pointerdown", "keydown"]
  const align = () => {
    const element = find()
    const offset = element ? element.getBoundingClientRect().top - top : 0
    if (Math.abs(offset) >= 1)
      window.scrollBy({ top: offset, behavior: "instant" })
  }
  const observer =
    typeof ResizeObserver === "function" ? new ResizeObserver(align) : null
  const stop = () => {
    window.clearTimeout(timer)
    observer?.disconnect()
    for (const name of events) window.removeEventListener(name, stop)
  }
  for (const name of events)
    window.addEventListener(name, stop, { passive: true })
  observer?.observe(list)
  const timer = window.setTimeout(stop, 1000)
  align()
  return stop
}

function postCard(root: HTMLElement, id: string) {
  for (const card of root.querySelectorAll<HTMLElement>("[data-post-id]"))
    if (card.dataset.postId === id) return card
  return null
}

/**
 * The posts page's column: stored posts, replies and reposts newest first,
 * in blocks (a post, an own thread, an account's reposts in a row), under a
 * heading per Japan month and a date per Japan day. The next page loads well
 * before the end is in view, with stand-ins in its place for a reader who
 * gets there first, and the month and day in view are reported as the page
 * scrolls; `jump` scrolls a loaded month to the top once it is loaded. A
 * timeline that starts from an earlier month offers the newer posts above it;
 * when they load above, the post that was first stays where it was on screen.
 */
export function PostTimeline({
  archive,
  isLoading,
  error,
  moreFailed,
  onRetry,
  onLoadMore,
  onNewer,
  monthCounts,
  jump,
  onVisibleMonth,
  onVisibleDay,
  emptyTitle,
  avatarUrl,
  accountAvatars,
  locale,
  now,
  t,
  onOpenMedia,
}: {
  archive: ArchiveSnapshot<PostArchiveItem> | null
  isLoading: boolean
  error: Error | null
  /** The error is the next page's, which the load button reports. */
  moreFailed: boolean
  onRetry: () => unknown
  onLoadMore: () => unknown
  onNewer: () => void
  /** Posts per `YYYY-MM` for the chosen account; null while unknown. */
  monthCounts: ReadonlyMap<string, number> | null
  /** A loaded month to scroll to; a new nonce scrolls again. */
  jump: { month: string; nonce: number } | null
  onVisibleMonth: (month: string) => void
  /** The `YYYY-MM-DD` Japan day whose posts reach the sticky controls. */
  onVisibleDay?: (day: string | null) => void
  /** What an empty timeline says. */
  emptyTitle: string
  avatarUrl: string | null
  accountAvatars?: Record<string, string | null>
  locale: Locale
  now: number
  t: Translator
  onOpenMedia: (media: MediaItem[], index: number) => void
}) {
  const listRef = useRef<HTMLDivElement>(null)
  const items = archive?.items
  const months = useMemo(() => groupBlocksByDay(items || []), [items])
  const monthList = months.map((group) => group.month).join(",")
  const layOut = useDeferredLayout(listRef, items)

  const reportRef = useRef(onVisibleMonth)
  reportRef.current = onVisibleMonth
  const reportDayRef = useRef(onVisibleDay)
  reportDayRef.current = onVisibleDay
  const shownRef = useRef<string | null>(null)
  const shownDayRef = useRef<string | null>(null)
  // The month in view is the last one whose header has reached the top; the
  // day in view is the last one that has reached the sticky controls.
  useEffect(() => {
    const list = listRef.current
    if (!list || !monthList) return undefined
    let frame = 0
    const measure = () => {
      frame = 0
      const dayLine =
        (parseFloat(getComputedStyle(list).getPropertyValue("--posts-top")) ||
          0) + VISIBLE_DAY_SLACK
      let day: string | null = null
      for (const section of list.querySelectorAll<HTMLElement>("[data-day]")) {
        if (section.getBoundingClientRect().top > dayLine) break
        day = section.dataset.day || null
      }
      if (day !== shownDayRef.current) {
        shownDayRef.current = day
        reportDayRef.current?.(day)
      }
      let shown: string | undefined
      for (const section of list.querySelectorAll<HTMLElement>(
        "[data-month]",
      )) {
        if (shown && section.getBoundingClientRect().top > VISIBLE_MONTH_OFFSET)
          break
        shown = section.dataset.month
      }
      if (shown && shown !== shownRef.current) {
        shownRef.current = shown
        reportRef.current(shown)
      }
    }
    const onScroll = () => {
      if (!frame) frame = window.requestAnimationFrame(measure)
    }
    measure()
    window.addEventListener("scroll", onScroll, { passive: true })
    return () => {
      window.removeEventListener("scroll", onScroll)
      if (frame) window.cancelAnimationFrame(frame)
    }
  }, [monthList])

  // A jump waits for its month to load, then scrolls there once.
  const jumpedRef = useRef<number | null>(null)
  useEffect(() => {
    if (!jump || jumpedRef.current === jump.nonce) return
    const list = listRef.current
    if (!list) return
    // Where the month bar names the month, a jump lands on the month's first
    // day and leaves its heading under the bar, as scrolling there would.
    const byDay =
      getComputedStyle(list).getPropertyValue("--posts-jump").trim() === "day"
    const month = jump.month
    const find = () => {
      const section = list.querySelector<HTMLElement>(`[data-month="${month}"]`)
      return (
        (byDay && section?.querySelector<HTMLElement>("[data-day]")) || section
      )
    }
    const target = find()
    if (!target) return
    jumpedRef.current = jump.nonce
    layOut()
    shownRef.current = jump.month
    reportRef.current(jump.month)
    target.scrollIntoView?.({ block: "start", behavior: "instant" })
    // A month near the end of the loaded posts cannot reach the top until the
    // next page loads, so the hold aims at where the month belongs.
    return holdInView(
      list,
      find,
      parseFloat(getComputedStyle(target).scrollMarginTop) || 0,
    )
  }, [jump, monthList, layOut])

  // Where the first post stood before newer ones loaded above it.
  const keepRef = useRef<{ id: string; top: number } | null>(null)
  const firstId = items?.[0]?.id
  const firstPage = archive?.firstPage ?? 1
  useLayoutEffect(() => {
    const keep = keepRef.current
    if (!keep || keep.id === firstId) return
    keepRef.current = null
    const list = listRef.current
    if (!list) return
    return holdInView(list, () => postCard(list, keep.id), keep.top)
  }, [firstId])
  // Whether the reader asked for newer posts and they are still loading; a
  // background reread neither relabels nor disables the button, so it keeps
  // keyboard focus.
  const [newerPending, setNewerPending] = useState(false)
  useEffect(() => {
    if (isLoading) return
    keepRef.current = null
    setNewerPending(false)
  }, [isLoading, newerPending])
  const showNewer = () => {
    if (isLoading) return
    const card =
      firstId && listRef.current ? postCard(listRef.current, firstId) : null
    keepRef.current =
      card && firstPage > 1
        ? { id: firstId!, top: card.getBoundingClientRect().top }
        : null
    setNewerPending(true)
    onNewer()
  }

  return (
    <div
      className={`posts-timeline${firstPage === 1 ? " is-newest" : ""}`}
      ref={listRef}
    >
      <ArchiveState
        error={moreFailed ? null : error}
        onRetry={onRetry}
        loading={false}
        empty={false}
        emptyTitle=""
        onJump={() => {}}
        locale={locale}
        t={t}
      />
      {!archive && isLoading ? <TimelineSkeleton /> : null}
      {archive && !archive.items.length ? (
        <EmptyNote title={emptyTitle} />
      ) : null}
      {firstPage > 1 ? (
        <div className="archive-more is-newer">
          <button
            type="button"
            className="pill-button"
            aria-disabled={isLoading || undefined}
            aria-busy={newerPending || undefined}
            onClick={showNewer}
          >
            <ChevronUp aria-hidden="true" />
            {newerPending ? t("common.refreshing") : t("posts.newer")}
          </button>
        </div>
      ) : null}
      {months.map(({ month, days }, index) => {
        const [year, monthNumber] = month.split("-").map(Number)
        // The first month of a year after a later one opens its chapter.
        const opensYear =
          index > 0 && !months[index - 1].month.startsWith(`${year}-`)
        const count =
          monthCounts?.get(month) ??
          days.reduce(
            (sum, day) =>
              sum +
              day.blocks.reduce((count, block) => count + blockSize(block), 0),
            0,
          )
        return (
          <section
            key={month}
            className="posts-month"
            data-month={month}
            aria-labelledby={`posts-month-${month}`}
          >
            {opensYear ? (
              <p className="posts-year" aria-hidden="true">
                {year}
              </p>
            ) : null}
            <h2 className="posts-month-head" id={`posts-month-${month}`}>
              <span>
                {formatMonth(new Date(year, monthNumber - 1, 1), locale)}
              </span>
              <small>{t("feed.monthCount", { count })}</small>
            </h2>
            {days.map(({ day, blocks }) => {
              const date = dayFromKey(day)
              const longDate = formatLongDate(date, locale)
              const birthday = isBirthday(day) ? t("birthday.day") : null
              return (
                <section
                  key={day}
                  className="posts-day"
                  data-day={day}
                  aria-label={birthday ? `${longDate} · ${birthday}` : longDate}
                >
                  <time
                    className="posts-day-date"
                    dateTime={day}
                    aria-hidden="true"
                  >
                    <span className="posts-day-number">{date.getDate()}</span>
                    <span className="posts-day-weekday">
                      {formatWeekday(date, locale)}
                    </span>
                    {birthday ? <BirthdayMark label={birthday} /> : null}
                  </time>
                  <div className="posts-day-list">
                    {blocks.map((block) =>
                      block.type === "posts" ? (
                        <PostBlock
                          key={block.key}
                          posts={block.posts}
                          avatarUrl={avatarUrl}
                          accountAvatars={accountAvatars}
                          locale={locale}
                          now={now}
                          t={t}
                          onOpenMedia={onOpenMedia}
                        />
                      ) : (
                        <RepostGroup
                          key={block.key}
                          reposts={block.reposts}
                          locale={locale}
                          t={t}
                          onOpenMedia={onOpenMedia}
                        />
                      ),
                    )}
                  </div>
                </section>
              )
            })}
          </section>
        )
      })}
      {archive?.hasNext && isLoading && !newerPending ? (
        <TimelineSkeleton />
      ) : null}
      {archive ? (
        <ArchiveMore
          hasNext={archive.hasNext}
          isLoading={isLoading}
          failed={moreFailed}
          label={t("posts.loadMore")}
          onLoadMore={onLoadMore}
          auto={{
            failed: Boolean(error),
            loaded: archive.items.length,
            ahead: READ_AHEAD,
          }}
          t={t}
        />
      ) : null}
    </div>
  )
}
