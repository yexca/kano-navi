import { useEffect, useState } from "react"

/**
 * The year being read: the last one whose section reached where a jump to it
 * stops, or null above the first. Years come in the order the page shows
 * them, and a year's section has the ID `<prefix><year>`.
 */
export function useActiveYear(years: string[], prefix: string) {
  const [active, setActive] = useState<string | null>(null)
  const key = years.join(" ")
  useEffect(() => {
    const list = key ? key.split(" ") : []
    let frame = 0
    const update = () => {
      frame = 0
      const padding = parseFloat(
        getComputedStyle(document.documentElement).scrollPaddingTop,
      )
      let current: string | null = null
      for (const year of list) {
        const element = document.getElementById(`${prefix}${year}`)
        if (!element) continue
        const margin = parseFloat(getComputedStyle(element).scrollMarginTop)
        // A jump may stop a fraction of a pixel short.
        if (element.getBoundingClientRect().top > padding + margin + 2) break
        current = year
      }
      setActive(current)
    }
    const schedule = () => {
      if (!frame) frame = window.requestAnimationFrame(update)
    }
    update()
    window.addEventListener("scroll", schedule, { passive: true })
    window.addEventListener("resize", schedule)
    return () => {
      window.cancelAnimationFrame(frame)
      window.removeEventListener("scroll", schedule)
      window.removeEventListener("resize", schedule)
    }
  }, [key, prefix])
  return active
}
