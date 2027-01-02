import type { CSSProperties } from "react"
import { useEffect } from "react"

import { useAppSettings } from "@/app-settings"
import { fragmentTarget } from "@/lib/page-focus"
import { useActiveYear } from "@/lib/use-active-year"
import { yearBars } from "./content"
import type { Order } from "./works-controls"

const PREFIX = "works-year-"

/** The ID of a year's section, which the rail links to. */
export const yearId = (year: string) => `${PREFIX}${year}`

/**
 * Goes to the year the address names once the section has loaded, since that
 * is after the page; a reload keeps the position it remembers. The section
 * calls it, not the rail, which comes back after every search that matched
 * nothing.
 */
export function useLinkedYear() {
  useEffect(() => {
    if (window.history.state?.kanoScroll > 0) return
    if (!window.location.hash.startsWith(`#${PREFIX}`)) return
    fragmentTarget(window.location.hash)?.scrollIntoView({
      behavior: "instant",
    })
  }, [])
}

/**
 * Every year of a section, in the list's order, with a bar for how many
 * records it shows. A year jumps to its records; one the filters empty stays
 * in place without a link.
 */
export function YearRail({
  all,
  groups,
  order,
}: {
  /** The section's records before any filter. */
  all: { date: string }[]
  /** The years the list shows. */
  groups: { year: string; items: unknown[] }[]
  order: Order
}) {
  const { t } = useAppSettings()
  const active = useActiveYear(
    groups.map((group) => group.year),
    PREFIX,
  )
  return (
    <nav className="works-rail" aria-label={t("works.jumpYear")}>
      <ol>
        {yearBars(all, groups, order).map(({ year, count, share }) => {
          const content = (
            <>
              <span className="works-rail-year">
                <span className="works-rail-century">{year.slice(0, 2)}</span>
                {year.slice(2)}
              </span>
              <i
                style={{ "--share": share } as CSSProperties}
                aria-hidden="true"
              />
            </>
          )
          return (
            <li key={year}>
              {count ? (
                <a
                  href={`#${yearId(year)}`}
                  title={`${year} · ${count}`}
                  aria-label={`${year} · ${count}`}
                  aria-current={active === year ? "location" : undefined}
                >
                  {content}
                </a>
              ) : (
                <span>{content}</span>
              )}
            </li>
          )
        })}
      </ol>
    </nav>
  )
}
