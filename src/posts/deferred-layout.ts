import { type RefObject, useCallback, useLayoutEffect, useRef } from "react"

/** The blocks of a timeline's first posts that are laid out with it. */
const FIRST_BLOCKS = 4
/** The blocks laid out per idle moment after that. */
const IDLE_BLOCKS = 3

function whenIdle(run: () => void) {
  if (typeof requestIdleCallback === "function") {
    const id = requestIdleCallback(run, { timeout: 300 })
    return () => cancelIdleCallback(id)
  }
  const id = setTimeout(run, 50)
  return () => clearTimeout(id)
}

/** The history entry on show has a scroll position to return to. */
const returnsToPosition = () => Number(window.history.state?.kanoScroll) > 0

const isAbove = (element: Element) =>
  element.getBoundingClientRect().bottom <= 0

/**
 * Lets newly read posts show before all of them are laid out: the blocks
 * below the first few, and those of a page added at the end, skip layout
 * while they are out of view (`data-deferred`, in posts.css) and take their
 * real height a few at a time, top down, while the browser is idle. No
 * estimated height stays above the reader, so scroll positions hold: a
 * scroll past waiting blocks lays them out at once around the post in view,
 * a page that returns to a remembered position defers nothing, and the
 * function returned lays out everything, for a caller about to scroll.
 */
export function useDeferredLayout(
  listRef: RefObject<HTMLElement | null>,
  items: readonly unknown[] | undefined,
) {
  const known = useRef(new WeakSet<Element>())
  const waiting = useRef<HTMLElement[]>([])
  const enabled = useRef<boolean | null>(null)

  const layOut = useCallback((count = waiting.current.length) => {
    for (const block of waiting.current.splice(0, count))
      delete block.dataset.deferred
  }, [])

  useLayoutEffect(() => {
    enabled.current ??= !returnsToPosition()
    const list = listRef.current
    const blocks = [
      ...(list?.querySelectorAll<HTMLElement>(".posts-day-list > *") ?? []),
    ]
    // Only blocks after every one already shown can wait.
    const shown = blocks.findLastIndex((block) => known.current.has(block))
    const first = shown < 0 ? FIRST_BLOCKS : shown + 1
    waiting.current = waiting.current.filter((block) => block.isConnected)
    blocks.forEach((block, index) => {
      if (known.current.has(block)) return
      known.current.add(block)
      if (!enabled.current || index < first) return
      block.dataset.deferred = ""
      waiting.current.push(block)
    })
    if (!list || !waiting.current.length) return undefined

    let cancel = () => {}
    const stop = () => {
      cancel()
      window.removeEventListener("scroll", onScroll)
    }
    const onScroll = () => {
      if (!waiting.current.length) return stop()
      if (!isAbove(waiting.current[0])) return undefined
      const passed = waiting.current.findIndex((block) => !isAbove(block))
      const inView = [...list.querySelectorAll("[data-post-id]")].find(
        (post) => !isAbove(post),
      )
      const top = inView?.getBoundingClientRect().top ?? 0
      layOut(passed < 0 ? undefined : passed)
      const moved = (inView?.getBoundingClientRect().top ?? 0) - top
      if (Math.abs(moved) >= 1)
        window.scrollBy({ top: moved, behavior: "instant" })
      return undefined
    }
    const step = () => {
      layOut(IDLE_BLOCKS)
      if (waiting.current.length) cancel = whenIdle(step)
      else stop()
    }
    cancel = whenIdle(step)
    window.addEventListener("scroll", onScroll, { passive: true })
    return stop
  }, [items, layOut, listRef])

  return layOut
}
