import type { Locale, Translator } from "@/types"
import type { CSSProperties } from "react"
import { useCallback, useEffect, useMemo, useState } from "react"
import {
  ArrowRight,
  ArrowUpRight,
  Box,
  Building2,
  Disc3,
  GalleryVerticalEnd,
  Image,
  Mic,
  Radio,
  Shirt,
  Sparkles,
  Star,
  Ticket,
  TrainFront,
  Users,
  X,
  type LucideIcon,
} from "lucide-react"

import { useAppSettings } from "@/app-settings"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { tokyoParts } from "@/lib/tokyo-time"
import { ExternalLink } from "@/site/links"
import { MediaDialog, stepIndex } from "@/site/media-dialog"
import { usePageMeta } from "@/site/page-meta"
import { SiteFooter, SiteHeader, SkipLink } from "@/site/site-shell"
import { branches, milestones } from "./milestones"
import {
  branchPortraits,
  historyMedia,
  localized,
  mediaByMilestone,
  sourceName,
  type LocalizedText,
} from "./media"
import {
  GalleryTile,
  HISTORY_IMAGE_SIZES,
  HistoryImage,
  ImageDetails,
  MilestoneMedia,
  type HistoryMediaItem,
} from "./history-media"
import "./history.css"

const FIRST_YEAR = 2010
const MEDIA_KINDS = ["cover", "artwork", "model", "frame", "goods"]

const kindIcons: Record<string, LucideIcon> = {
  start: Mic,
  debut: Star,
  release: Disc3,
  character: Sparkles,
  outfit: Shirt,
  model3d: Box,
  stream: Radio,
  group: Users,
  live: Ticket,
  collab: TrainFront,
  agency: Building2,
  artwork: Image,
  goods: Box,
}

/**
 * Frames the head and shoulders in each identity's picture: where the crop
 * anchors it (CSS object-position), and how far it is enlarged about a point.
 * The chosen portrait's wider frame may take another enlargement.
 */
const portraitCrops: Record<
  string,
  | { focus: string; zoom: number; origin: string; chosenZoom?: number }
  | undefined
> = {
  singer: { focus: "50% 4%", zoom: 1.05, origin: "50% 20%" },
  hanayori: { focus: "50% 56%", zoom: 1.08, origin: "60% 40%" },
  mahoro: { focus: "0% 30%", zoom: 1.25, origin: "22% 62%", chosenZoom: 1 },
  mklntic: { focus: "50% 30%", zoom: 1.15, origin: "50% 25%", chosenZoom: 1 },
  sona: { focus: "50% 1%", zoom: 1.25, origin: "48% 12%" },
}

interface Milestone {
  id: string
  date: string
  dateEnd?: string
  dateNote?: string
  branch: string
  kind: string
  highlight?: boolean
  title: LocalizedText
  detail?: LocalizedText
  source: string | null
  links?: { href: string; label: string }[]
}

type OpenMedia = (media: HistoryMediaItem[], index: number) => void

const allMilestones = milestones as Milestone[]
const branchById = Object.fromEntries(
  branches.map((branch) => [branch.id, branch]),
)

function dayLabel(date: string) {
  const [, month, day] = date.split("-")
  return `${month}.${day}`
}

// Keeps the stored precision: a year-only or month-only entry is never shown
// as if it had a specific day.
function formatMilestoneDate(item: Milestone, locale: Locale, t: Translator) {
  const parts = item.date.split("-")
  let label: string
  if (parts.length === 1) label = t("history.wholeYear")
  else if (parts.length === 2)
    label = new Intl.DateTimeFormat(locale, {
      month: "short",
      timeZone: "UTC",
    }).format(new Date(Date.UTC(Number(parts[0]), Number(parts[1]) - 1, 1)))
  else label = dayLabel(item.date)
  if (item.dateEnd) label = `${label} – ${dayLabel(item.dateEnd)}`
  if (item.dateNote) label = `${label} · ${item.dateNote}`
  return label
}

function groupByYear(items: Milestone[]) {
  const groups: { year: string; items: Milestone[] }[] = []
  for (const item of items) {
    const year = item.date.slice(0, 4)
    const last = groups[groups.length - 1]
    if (last?.year === year) last.items.push(item)
    else groups.push({ year, items: [item] })
  }
  return groups
}

const itemsByYear = Object.fromEntries(
  groupByYear(allMilestones).map((group) => [group.year, group.items]),
)

/** The year whose section last reached where a jump to it stops. */
function useActiveYear(years: string[]) {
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
        const element = document.getElementById(`year-${year}`)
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
  }, [key])
  return active
}

/** The identities as portraits side by side: the page's art and its filter. */
function IdentityStrip({
  chosen,
  onChoose,
  locale,
  t,
}: {
  chosen: string
  onChoose: (branch: string) => void
  locale: Locale
  t: Translator
}) {
  return (
    <div
      className="history-identities"
      role="group"
      aria-label={t("history.filter")}
      data-chosen={chosen === "all" ? undefined : ""}
    >
      {branches.map((branch) => {
        const image = historyMedia.find(
          (item) => item.id === branchPortraits[branch.id],
        )
        const crop = portraitCrops[branch.id]
        const pressed = chosen === branch.id
        const count = allMilestones.filter(
          (item) => item.branch === branch.id,
        ).length
        return (
          <button
            key={branch.id}
            type="button"
            className={`history-identity tone-${branch.tone}`}
            aria-pressed={pressed}
            onClick={() => onChoose(pressed ? "all" : branch.id)}
          >
            <span
              className="history-identity-art"
              style={
                {
                  "--zoom": (pressed && crop?.chosenZoom) || crop?.zoom,
                  "--origin": crop?.origin,
                } as CSSProperties
              }
            >
              {image ? (
                <HistoryImage
                  item={image}
                  locale={locale}
                  t={t}
                  decorative
                  eager
                  sizes={HISTORY_IMAGE_SIZES.identity}
                  focus={crop?.focus}
                />
              ) : null}
            </span>
            <span className="history-identity-copy">
              <small>{branch.since}</small>
              <strong>{localized(branch.label, locale)}</strong>
              <small>{t("history.branchCount", { count })}</small>
            </span>
            {pressed ? (
              <span className="history-identity-clear" aria-hidden="true">
                <X />
              </span>
            ) : null}
          </button>
        )
      })}
    </div>
  )
}

/** Every year since the first, a dot per milestone; a year jumps to it. */
function YearMap({
  lastYear,
  filter,
  t,
}: {
  lastYear: number
  filter: string
  t: Translator
}) {
  const matches = (item: Milestone) =>
    filter === "all" || item.branch === filter
  const years = Array.from({ length: lastYear - FIRST_YEAR + 1 }, (_, index) =>
    String(FIRST_YEAR + index),
  )
  const active = useActiveYear(
    years.filter((year) => itemsByYear[year]?.some(matches)),
  )
  return (
    <nav className="year-map" aria-label={t("history.jumpYear")}>
      <ol>
        {years.map((year) => {
          const items = itemsByYear[year] ?? []
          const matching = items.filter(matches).length
          const content = (
            <>
              <span className="year-map-dots" aria-hidden="true">
                {items.map((item) => (
                  <i
                    key={item.id}
                    className={`tone-${branchById[item.branch].tone}${
                      matches(item) ? "" : " is-dim"
                    }`}
                  />
                ))}
              </span>
              <span className="year-map-year">{year.slice(2)}</span>
            </>
          )
          return (
            <li key={year}>
              {matching ? (
                <a
                  href={`#year-${year}`}
                  title={year}
                  aria-current={active === year ? "location" : undefined}
                  aria-label={`${year} · ${t("history.branchCount", { count: matching })}`}
                >
                  {content}
                </a>
              ) : (
                <span title={t("history.yearEmpty", { years: year })}>
                  {content}
                </span>
              )}
            </li>
          )
        })}
      </ol>
    </nav>
  )
}

function MilestoneEntry({
  item,
  showIdentity,
  locale,
  t,
  onOpen,
}: {
  item: Milestone
  showIdentity: boolean
  locale: Locale
  t: Translator
  onOpen: OpenMedia
}) {
  const branch = branchById[item.branch]
  const Icon = kindIcons[item.kind] || Sparkles
  const detail = localized(item.detail, locale)
  const media = mediaByMilestone[item.id] || []
  const identity = localized(branch.label, locale)
  return (
    <li
      className={`milestone tone-${branch.tone}${item.highlight ? " is-highlight" : ""}`}
    >
      <p className="milestone-when">
        <time dateTime={item.date}>{formatMilestoneDate(item, locale, t)}</time>
        <span>{t(`history.kind.${item.kind}`)}</span>
      </p>
      <span className="milestone-mark" aria-hidden="true">
        {item.highlight ? <Icon /> : null}
      </span>
      <div className="milestone-body">
        <h3>
          {localized(item.title, locale)}
          {/* The singer is who she is unless an entry says otherwise. */}
          {showIdentity && item.branch !== "singer" ? (
            <span className={`tag tone-${branch.tone}`}>{identity}</span>
          ) : (
            <span className="sr-only"> · {identity}</span>
          )}
        </h3>
        <p className="milestone-detail">
          {detail ? <span>{detail}</span> : null}
          {item.source ? (
            <ExternalLink className="text-link" href={item.source}>
              {sourceName(item.source, t)}
              <ArrowUpRight aria-hidden="true" />
            </ExternalLink>
          ) : (
            <span className="milestone-archive">
              {t("history.archiveOnly")}
            </span>
          )}
          {item.links?.map((link) => (
            <ExternalLink
              key={link.href}
              className="text-link"
              href={link.href}
            >
              {t(link.label)}
              <ArrowUpRight aria-hidden="true" />
            </ExternalLink>
          ))}
        </p>
      </div>
      {media.length ? (
        <MilestoneMedia
          media={media}
          highlight={Boolean(item.highlight)}
          locale={locale}
          t={t}
          onOpen={(index) => onOpen(media, index)}
        />
      ) : null}
    </li>
  )
}

export function HistoryApp() {
  const { locale, t } = useAppSettings()
  const [filter, setFilter] = useState("all")
  const [mediaFilter, setMediaFilter] = useState("all")
  const [view, setView] = useState("timeline")
  const [viewer, setViewer] = useState<{
    items: HistoryMediaItem[]
    index: number
  } | null>(null)

  usePageMeta(t("history.metaTitle"), t("history.metaDescription"))

  const lastYear = Number(tokyoParts(new Date(), { year: "numeric" })?.year)
  const shown = useMemo(
    () =>
      allMilestones.filter(
        (item) => filter === "all" || item.branch === filter,
      ),
    [filter],
  )
  const groups = useMemo(() => groupByYear(shown), [shown])
  const branchMedia = useMemo(
    () =>
      historyMedia
        .filter((item) => filter === "all" || item.branches.includes(filter))
        .sort((left, right) =>
          (right.date || "").localeCompare(left.date || ""),
        ),
    [filter],
  )
  const kindCount = (kind: string) =>
    branchMedia.filter((item) => item.category === kind).length
  const images =
    mediaFilter === "all"
      ? branchMedia
      : branchMedia.filter((item) => item.category === mediaFilter)

  const chooseIdentity = (next: string) => {
    setFilter(next)
    // An image kind the identity has none of would leave the gallery empty.
    const kept = historyMedia.some(
      (item) =>
        item.category === mediaFilter &&
        (next === "all" || item.branches.includes(next)),
    )
    if (!kept) setMediaFilter("all")
  }
  const openMedia = useCallback<OpenMedia>(
    (items, index) => setViewer({ items, index }),
    [],
  )
  const closeMedia = useCallback(() => setViewer(null), [])
  const stepMedia = useCallback(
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

  return (
    <div className="site history" id="top">
      <SkipLink href="#journey">{t("history.eyebrow")}</SkipLink>
      <SiteHeader page="history" />

      <main className="site-main">
        <section className="history-head" aria-labelledby="history-title">
          <div className="history-title">
            <p className="kicker">
              {t("history.eyebrow")} · {FIRST_YEAR} → {t("history.now")}
            </p>
            <h1 id="history-title">{t("history.title")}</h1>
          </div>
          <p className="history-official">
            <ExternalLink
              className="pill-button"
              href="https://kano-official.amebaownd.com/"
            >
              {t("history.sourceName.artistSite")}
              <ArrowUpRight aria-hidden="true" />
            </ExternalLink>
            <ExternalLink
              className="pill-button"
              href="https://milpr.com/talents/kano-mahoro"
            >
              {t("history.sourceName.agency")}
              <ArrowUpRight aria-hidden="true" />
            </ExternalLink>
          </p>
          <IdentityStrip
            chosen={filter}
            onChoose={chooseIdentity}
            locale={locale}
            t={t}
          />
        </section>

        {/* A panel's own id belongs to its tab, so the skip link lands here. */}
        <Tabs
          value={view}
          className="history-views"
          id="journey"
          onValueChange={(next) => {
            closeMedia()
            setView(next)
          }}
        >
          <p className="sr-only" role="status">
            {t("history.selectionCount", {
              milestones: shown.length,
              images: images.length,
            })}
          </p>
          <div className="history-bar">
            <TabsList
              className="segmented history-tabs"
              aria-label={t("history.view")}
            >
              <TabsTrigger value="timeline">
                <GalleryVerticalEnd aria-hidden="true" />
                {t("history.timeline")}
                <small>{shown.length}</small>
              </TabsTrigger>
              <TabsTrigger value="gallery">
                <Image aria-hidden="true" />
                {t("history.gallery")}
                <small>{branchMedia.length}</small>
              </TabsTrigger>
            </TabsList>
            {view === "timeline" ? (
              <YearMap lastYear={lastYear} filter={filter} t={t} />
            ) : (
              <div
                className="history-kinds"
                role="group"
                aria-label={t("history.mediaFilter")}
              >
                {["all", ...MEDIA_KINDS].map((kind) => {
                  const count = kind === "all" ? 0 : kindCount(kind)
                  return (
                    <button
                      key={kind}
                      type="button"
                      aria-pressed={mediaFilter === kind}
                      disabled={kind !== "all" && !count}
                      onClick={() => setMediaFilter(kind)}
                    >
                      {kind === "all"
                        ? t("common.all")
                        : t(`history.mediaKind.${kind}`)}
                      {count ? <small>{count}</small> : null}
                    </button>
                  )
                })}
              </div>
            )}
          </div>

          <TabsContent value="timeline" className="history-timeline">
            <ol className="journey-years" key={filter}>
              {groups.map((group) => (
                <li
                  key={group.year}
                  className="journey-year"
                  id={`year-${group.year}`}
                >
                  <h2>{group.year}</h2>
                  <ol className="milestones">
                    {group.items.map((item) => (
                      <MilestoneEntry
                        key={item.id}
                        item={item}
                        showIdentity={filter === "all"}
                        locale={locale}
                        t={t}
                        onOpen={openMedia}
                      />
                    ))}
                  </ol>
                </li>
              ))}
              <li className="journey-year journey-now">
                <h2>{t("history.now")}</h2>
                <a href="/">
                  {t("history.nowTitle")}
                  <ArrowRight aria-hidden="true" />
                </a>
              </li>
            </ol>
          </TabsContent>

          <TabsContent value="gallery" className="history-gallery">
            {images.map((image, index) => (
              <GalleryTile
                key={image.id}
                item={image}
                locale={locale}
                t={t}
                onOpen={() => openMedia(images, index)}
              />
            ))}
          </TabsContent>
        </Tabs>
      </main>

      <SiteFooter />
      <MediaDialog
        items={viewer?.items}
        index={viewer?.index || 0}
        label={
          (viewer && localized(viewer.items[viewer.index]?.title, locale)) || ""
        }
        onClose={closeMedia}
        onStep={stepMedia}
        scaleUp
        renderImage={(item) => (
          <HistoryImage key={item.id} item={item} locale={locale} t={t} eager />
        )}
        renderDetails={(item) => (
          <ImageDetails item={item} locale={locale} t={t} />
        )}
      />
    </div>
  )
}
