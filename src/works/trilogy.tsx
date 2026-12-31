import type { CSSProperties } from "react"
import { useRef, useState } from "react"

import { useAppSettings } from "@/app-settings"
import { mediaSrcSet } from "@/lib/media"
import type { Translator } from "@/types"
import { fullDate, mediaUrl, personalReleases } from "./content"
import { Sleeve, frontCover } from "./personal-view"
import type { PersonalRelease } from "./types"
import { WORKS_COVER_SIZES } from "./works-media"

/** The acoustic cover trilogy, in album order. */
const TRILOGY = ["one", "two", "three"]

/**
 * The scene has two sides, like a record: side A keeps album order, side B
 * leads with two. The figures stay in album order in the document, so
 * flipping moves them on screen without reordering them.
 */
type Side = "a" | "b"
const SIDES: Record<Side, string[]> = {
  a: ["one", "two", "three"],
  b: ["two", "one", "three"],
}

/** This device remembers the side last played. */
const SIDE_KEY = "kano-works-trilogy-side"

function readSide(): Side {
  try {
    return window.localStorage.getItem(SIDE_KEY) === "b" ? "b" : "a"
  } catch {
    return "a"
  }
}

/**
 * Flipping sides: one and two sink into the ground with their discs and
 * labels, the ground and its flowers shift, and the two rise in their new
 * places. Each part moves on its own layer, so the discs stay behind the
 * hills and the figures in front, and only opacity and translate change,
 * which the browser can animate without repainting the figures.
 */
const SINK_MS = 260
const RISE_MS = 700
const RISE_DELAY_MS = 160
const SINK_DEPTH = "22px"
const FLIPPING_PARTS =
  ":is(.is-one, .is-two) :is(.works-figure-sun, .works-figure img, .works-figure-label)"

/** A part sunk out of sight; a disc stays centred on its own left edge. */
function sunk(part: HTMLElement): Keyframe {
  const x = part.classList.contains("works-figure-sun") ? "-50%" : "0"
  return { opacity: 0, translate: `${x} ${SINK_DEPTH}` }
}

function useTrilogySide() {
  const [side, setSide] = useState<Side>(readSide)
  const stage = useRef<HTMLUListElement>(null)
  const busy = useRef(false)
  const flip = async () => {
    if (busy.current) return
    const next: Side = side === "a" ? "b" : "a"
    try {
      window.localStorage.setItem(SIDE_KEY, next)
    } catch {
      // The side still applies until the page closes.
    }
    const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches
    const parts =
      stage.current && !still
        ? [...stage.current.querySelectorAll<HTMLElement>(FLIPPING_PARTS)]
        : []
    if (!parts.length) {
      setSide(next)
      return
    }
    busy.current = true
    const sinking = parts.map((part) =>
      part.animate([sunk(part)], {
        duration: SINK_MS,
        easing: "ease-in",
        fill: "forwards",
      }),
    )
    await Promise.all(sinking.map((animation) => animation.finished)).catch(
      () => undefined,
    )
    setSide(next)
    // The rise holds each part sunk until it starts, so nothing shows in the
    // old place between the two animations.
    const rising = parts.map((part) =>
      part.animate([{ ...sunk(part), offset: 0 }], {
        duration: RISE_MS,
        delay: RISE_DELAY_MS,
        easing: "cubic-bezier(0.2, 0.7, 0.2, 1)",
        fill: "backwards",
      }),
    )
    sinking.forEach((animation) => animation.cancel())
    await Promise.all(rising.map((animation) => animation.finished)).catch(
      () => undefined,
    )
    busy.current = false
  }
  return { side, stage, flip }
}

const featured = TRILOGY.map((title) =>
  personalReleases.find((release) => release.title === title),
).filter((release) => release !== undefined)

/** Each album's own colour, taken from its cover: scarf, stripes, dress. */
const FEATURED_TONES: Record<string, string> = {
  one: "#c8432f",
  two: "#e0aa2b",
  three: "#4862bd",
}

/** The trilogy stands as the figures cut from its covers when all have one. */
const figuresReady =
  featured.length === TRILOGY.length &&
  featured.every((release) => release.cutout)

/**
 * A figure cut from an album's cover, standing before a disc in the album's
 * colour. Without its image it falls back to the album's sleeve.
 */
function FeaturedFigure({
  release,
  t,
}: {
  release: PersonalRelease
  t: Translator
}) {
  const [failed, setFailed] = useState(false)
  const cutout = release.cutout
  if (!cutout || failed)
    return (
      <Sleeve
        cover={frontCover(release)}
        disc={release.disc}
        t={t}
        sizes={WORKS_COVER_SIZES.trio}
        eager
        className="is-trio"
      />
    )
  const url = mediaUrl(cutout.media)
  return (
    <span className="works-figure">
      <span className="works-figure-sun" aria-hidden="true" />
      <img
        src={url}
        srcSet={mediaSrcSet(url, cutout.width)}
        sizes={WORKS_COVER_SIZES.figure}
        alt=""
        width={cutout.width}
        height={cutout.height}
        decoding="async"
        onError={() => setFailed(true)}
      />
      <span className="works-figure-label" aria-hidden="true">
        <b>{String(TRILOGY.indexOf(release.title) + 1).padStart(2, "0")}</b>
        {release.title}
      </span>
    </span>
  )
}

type Point = [number, number]
type Curve = { start: Point; segments: [Point, Point, Point][] }

/**
 * The ground the figures stand and sit on, one per side. On side A one
 * stands at the left and two sits lowest in front of the rise; on side B two
 * sits lowest at the left, one stands in the middle and three on the rise.
 * Both curves use the same commands, so the ground morphs between them, and
 * each figure's base in styles/hero.css sits on its side's curve.
 */
const GROUND: Record<Side, Curve> = {
  b: {
    start: [0, 900],
    segments: [
      [
        [50, 922],
        [120, 928],
        [260, 928],
      ],
      [
        [400, 928],
        [470, 924],
        [530, 902],
      ],
      [
        [570, 888],
        [610, 880],
        [700, 878],
      ],
      [
        [790, 876],
        [840, 860],
        [930, 858],
      ],
      [
        [1030, 850],
        [1110, 862],
        [1160, 872],
      ],
    ],
  },
  a: {
    start: [0, 900],
    segments: [
      [
        [90, 884],
        [150, 876],
        [230, 878],
      ],
      [
        [295, 880],
        [345, 895.5],
        [397.5, 910.75],
      ],
      [
        [450, 926],
        [505, 941],
        [580, 942],
      ],
      [
        [730, 944],
        [800, 868],
        [930, 858],
      ],
      [
        [1030, 850],
        [1110, 862],
        [1160, 872],
      ],
    ],
  },
}

const HILLS: Curve[] = [
  {
    start: [0, 600],
    segments: [
      [
        [120, 540],
        [250, 548],
        [360, 590],
      ],
      [
        [470, 630],
        [580, 560],
        [700, 550],
      ],
      [
        [820, 540],
        [930, 610],
        [1040, 580],
      ],
      [
        [1100, 565],
        [1140, 550],
        [1160, 548],
      ],
    ],
  },
  {
    start: [0, 760],
    segments: [
      [
        [120, 700],
        [250, 700],
        [360, 740],
      ],
      [
        [470, 778],
        [580, 720],
        [700, 705],
      ],
      [
        [820, 690],
        [920, 750],
        [1030, 738],
      ],
      [
        [1090, 730],
        [1130, 712],
        [1160, 706],
      ],
    ],
  },
]

const curvePath = ({ start, segments }: Curve) =>
  `M${start.join(" ")}` +
  segments
    .map((points) => ` C${points.map((p) => p.join(" ")).join(" ")}`)
    .join("")

const filled = (curve: Curve) => `${curvePath(curve)} V1000 H0 Z`

/** A point a fraction t along one cubic segment of a curve. */
function pointOn({ start, segments }: Curve, segment: number, t: number) {
  const from = segment ? segments[segment - 1][2] : start
  const [c1, c2, to] = segments[segment]
  const u = 1 - t
  const axis = (i: 0 | 1) =>
    u * u * u * from[i] +
    3 * u * u * t * c1[i] +
    3 * u * t * t * c2[i] +
    t * t * t * to[i]
  return [axis(0), axis(1)] as Point
}

/** Grass along the ground's crest: three blades every few steps. */
const grass = (ground: Curve) =>
  ground.segments
    .flatMap((_, segment) =>
      [0.08, 0.3, 0.52, 0.74, 0.94].map((t, i) => {
        const [x, y] = pointOn(ground, segment, t)
        const lean = (segment + i) % 2 ? 1 : -1
        return `M${x} ${y + 2}l${-5 * lean} -15M${x + 4} ${y + 2}l${2 * lean} -20M${x + 8} ${y + 2}l${7 * lean} -13`
      }),
    )
    .join("")

type Flower = readonly [segment: number, t: number, title: string]

/**
 * Small flowers in the three albums' colours, along the crest. Each side has
 * as many, so a flower drifts to its place on the other side.
 */
const FLOWER_SPOTS: Record<Side, readonly Flower[]> = {
  b: [
    [0, 0.15, "one"],
    [0, 0.75, "three"],
    [1, 0.6, "two"],
    [2, 0.5, "three"],
    [3, 0.3, "one"],
    [3, 0.85, "two"],
    [4, 0.55, "one"],
  ],
  a: [
    [0, 0.2, "one"],
    [0, 0.7, "three"],
    [1, 0.9, "two"],
    [2, 0.7, "one"],
    [3, 0.25, "three"],
    [3, 0.8, "two"],
    [4, 0.5, "one"],
  ],
}

type Land = {
  near: string
  crest: string
  grass: string
  flowers: { x: number; y: number; tone: string }[]
}

function land(side: Side): Land {
  const ground = GROUND[side]
  return {
    near: filled(ground),
    crest: curvePath(ground),
    grass: grass(ground),
    flowers: FLOWER_SPOTS[side].map(([segment, t, title]) => {
      const [x, y] = pointOn(ground, segment, t)
      return { x, y: y - 9, tone: FEATURED_TONES[title] }
    }),
  }
}

const LAND: Record<Side, Land> = { a: land("a"), b: land("b") }

/**
 * Rolling hills behind the figures, after the night hills of a fan-made MV:
 * two far ridges the discs sink behind, then the grassy ground in front.
 */
function FeaturedLandscape({ side }: { side: Side }) {
  const { near, crest, grass, flowers } = LAND[side]
  return (
    <svg
      className="works-landscape"
      viewBox="0 0 1160 1000"
      preserveAspectRatio="none"
      aria-hidden="true"
      focusable="false"
    >
      <path className="is-far" d={filled(HILLS[0])} />
      <path className="is-mid" d={filled(HILLS[1])} />
      <path className="is-near" d={near} />
      <path className="is-crest" d={crest} />
      <path className="is-grass" d={grass} />
      {flowers.map((flower, index) => (
        <g key={index} className="is-flower">
          <circle cx={flower.x} cy={flower.y} r="6.5" fill={flower.tone} />
          <circle cx={flower.x} cy={flower.y} r="2.2" />
        </g>
      ))}
    </svg>
  )
}

/**
 * Flips the trilogy to its other side: a small two-sided record turns over
 * while one and two sink and rise in their places on that side.
 */
function SideSwitch({
  side,
  onFlip,
  t,
}: {
  side: Side
  onFlip: () => void
  t: Translator
}) {
  const other: Side = side === "a" ? "b" : "a"
  const action = t("works.trilogyFlip", {
    side: other.toUpperCase(),
    order: SIDES[other].join(", "),
  })
  return (
    <button
      type="button"
      className="works-side"
      data-side={side}
      aria-label={action}
      title={action}
      onClick={onFlip}
    >
      <span aria-hidden="true">
        {t("works.trilogySide", { side: side.toUpperCase() })}
      </span>
      <span className="works-side-disc" aria-hidden="true">
        <span className="is-a">A</span>
        <span className="is-b">B</span>
      </span>
    </button>
  )
}

/** The trilogy in its landscape; a figure opens its album. */
export function Trilogy({ onOpen }: { onOpen: (id: string) => void }) {
  const { locale, t } = useAppSettings()
  const { side, stage, flip } = useTrilogySide()
  if (!featured.length) return null
  return (
    <div className="works-trio">
      <div className="works-trio-scene">
        {figuresReady ? <FeaturedLandscape side={side} /> : null}
        <ul
          ref={stage}
          className={`works-trio-stage is-side-${side}${figuresReady ? " is-figures" : ""}`}
          aria-label={t("works.featured")}
        >
          {featured.map((release) => {
            const place = SIDES[side].indexOf(release.title)
            return (
              <li
                key={release.id}
                className={`is-${place} is-${release.title}`}
                style={
                  {
                    "--tone": FEATURED_TONES[release.title],
                    "--order": place,
                  } as CSSProperties
                }
              >
                <button
                  type="button"
                  className="works-trio-item"
                  aria-haspopup="dialog"
                  aria-label={`${release.title} · ${fullDate(release.date, locale)}`}
                  onClick={() => onOpen(release.id)}
                >
                  {figuresReady ? (
                    <FeaturedFigure release={release} t={t} />
                  ) : (
                    <Sleeve
                      cover={frontCover(release)}
                      disc={release.disc}
                      t={t}
                      sizes={WORKS_COVER_SIZES.trio}
                      eager
                      className="is-trio"
                    />
                  )}
                </button>
              </li>
            )
          })}
        </ul>
        {figuresReady ? <SideSwitch side={side} onFlip={flip} t={t} /> : null}
      </div>
    </div>
  )
}
