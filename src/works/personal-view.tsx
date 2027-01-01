import type { ReactNode } from "react"
import type { Locale, Translator } from "@/types"
import { useEffect, useMemo, useRef, useState } from "react"
import { ArrowUpRight, AudioLines, Disc3, Tv } from "lucide-react"

import {
  BilibiliLogo,
  ExternalLink,
  YouTubeLogo,
  YouTubeMembersMark,
} from "@/site/links"

import {
  byDate,
  dayLabel,
  discsOf,
  firstEdition,
  fullDate,
  groupByYear,
  personalReleases,
  uploadLinks,
} from "./content"
import type {
  DiscImage,
  PersonalEdition,
  PersonalFormat,
  PersonalRelease,
  StoreBonus,
  StoreGroup,
  WorksCover,
  WorksText,
  WorksTrack,
} from "./types"
import { worksText } from "./works-text"
import { FilterButtons, OrderToggle, type Order } from "./works-controls"
import {
  CreditLine,
  FadingCover,
  WORKS_COVER_SIZES,
  WorksCoverImage,
} from "./works-media"
import { WorksSheet } from "./works-sheet"

export type OpenCovers = (
  covers: WorksCover[],
  index: number,
  title: string,
) => void

type PersonalFilter = "all" | PersonalFormat | "unit"

const FILTERS: PersonalFilter[] = ["all", "album", "single", "doujin", "unit"]

function keep(release: PersonalRelease, filter: PersonalFilter) {
  if (filter === "all") return true
  if (filter === "unit") return release.unit !== null
  if (filter === "single") return ["single", "ep"].includes(release.format)
  return release.format === filter
}

/** Format first, then digital: the small line above a title. */
export function releaseKind(release: PersonalRelease, t: Translator) {
  return [
    t(`works.format.${release.format}`),
    release.digital ? t("works.digital") : "",
  ]
    .filter(Boolean)
    .join(" · ")
}

/**
 * A cover in its sleeve with the record behind it, which slides out when the
 * card is pointed at. The record is the disc photo when there is one (also
 * for a release whose only cover is its disc). A download has no disc, so its
 * cover is printed on one; otherwise the record's label shows the cover again.
 */
export function Sleeve({
  cover,
  disc = null,
  printed = false,
  t,
  sizes,
  eager = false,
  fade = false,
  className = "",
}: {
  cover: WorksCover | null
  /** A photo of the real disc, shown as the record when there is one. */
  disc?: WorksCover | null
  /** Print the cover on a disc: for a download, which has none. */
  printed?: boolean
  t: Translator
  sizes: string
  eager?: boolean
  /** Fade from one cover to the next instead of swapping it at once. */
  fade?: boolean
  className?: string
}) {
  const face = disc ?? (printed ? cover : null)
  return (
    <span className={`works-sleeve ${className}`}>
      <span
        className={`works-record${face ? " has-disc" : ""}`}
        aria-hidden="true"
      >
        {face ? (
          <span className={`works-record-disc${disc ? "" : " is-printed"}`}>
            <WorksCoverImage cover={face} alt="" t={t} sizes={sizes} />
          </span>
        ) : (
          <span className="works-record-label">
            {cover ? (
              <WorksCoverImage
                cover={cover}
                alt=""
                t={t}
                sizes={WORKS_COVER_SIZES.label}
              />
            ) : null}
          </span>
        )}
      </span>
      <span className="works-cover">
        {fade ? (
          <FadingCover cover={cover} t={t} sizes={sizes} eager={eager} />
        ) : (
          <WorksCoverImage
            cover={cover}
            alt=""
            t={t}
            sizes={sizes}
            eager={eager}
          />
        )}
      </span>
    </span>
  )
}

/**
 * The front of the sleeve: the first cover that is not the disc photo, or
 * the disc photo itself for a release that has no cover.
 */
export function frontCover(release: PersonalRelease) {
  return (
    release.covers.find((cover) => cover.media !== release.disc?.media) ??
    release.covers[0] ??
    null
  )
}

function ReleaseCard({
  release,
  t,
  onOpen,
}: {
  release: PersonalRelease
  t: Translator
  onOpen: () => void
}) {
  const aside = [
    release.editions.length > 1
      ? t("works.editionCount", { count: release.editions.length })
      : "",
    release.cancelled ? t("works.cancelled") : "",
  ].filter(Boolean)
  return (
    <li className="release-card">
      <button type="button" aria-haspopup="dialog" onClick={onOpen}>
        <Sleeve
          cover={frontCover(release)}
          disc={release.disc}
          printed={release.printedDisc}
          t={t}
          sizes={WORKS_COVER_SIZES.card}
        />
        <span className="release-copy">
          <span className="works-meta">
            <time dateTime={release.date}>{dayLabel(release.date)}</time>
            <span>{releaseKind(release, t)}</span>
          </span>
          <strong>{release.title}</strong>
          {release.unit ? (
            <span className="release-unit">{release.unit}</span>
          ) : null}
          {aside.length ? (
            <span className="release-editions">{aside.join(" · ")}</span>
          ) : null}
        </span>
      </button>
    </li>
  )
}

const listenMarks = {
  niconico: Tv,
  tmbox: AudioLines,
  youtube: YouTubeLogo,
  bilibili: BilibiliLogo,
}

/** Small buttons to the same recording's uploads. */
function ListenLinks({ track, t }: { track: WorksTrack; t: Translator }) {
  if (!track.listen) return null
  const links = uploadLinks(track.listen)
  if (!links.length) return null
  return (
    <span className="works-listen">
      {links.map((link) => {
        const Mark = listenMarks[link.platform]
        const platform = t(`works.platform.${link.platform}`)
        return (
          <ExternalLink
            key={link.href}
            className={`works-listen-link is-${link.platform}`}
            href={link.href}
            aria-label={t(
              link.members ? "works.watchOnMembers" : "works.watchOn",
              { platform, title: track.title },
            )}
            title={
              link.members
                ? `${platform} · ${t("works.membersOnly")}`
                : platform
            }
          >
            <Mark aria-hidden="true" />
            {link.members ? (
              <YouTubeMembersMark
                className="works-members-mark"
                aria-hidden="true"
              />
            ) : null}
          </ExternalLink>
        )
      })}
    </span>
  )
}

/**
 * The tracklist by disc. A disc with a photo shows it beside its heading;
 * selecting it opens the edition's disc photos in the viewer. The disc the
 * header's record shows is marked when the record can show another.
 */
function Tracklist({
  tracks,
  photos,
  onRecord = null,
  title,
  t,
  onOpenCovers,
}: {
  tracks: WorksTrack[]
  photos: DiscImage[]
  /** The disc on the header's record, when there is a choice of discs. */
  onRecord?: number | null
  title: string
  t: Translator
  onOpenCovers: OpenCovers
}) {
  if (!tracks.length)
    return <p className="works-quiet">{t("works.noTracks")}</p>
  const discs = discsOf(tracks)
  const images = photos.map((item) => item.image)
  return (
    <div className="works-tracklist">
      {discs.map(({ disc, tracks: discTracks }) => {
        const label = worksText(discTracks[0]?.discLabel, t)
        const photo = photos.findIndex((item) => item.disc === disc)
        const heading = [
          discs.length > 1 ? t("works.disc", { disc }) : "",
          label,
        ].filter(Boolean)
        return (
          <div key={disc}>
            {heading.length || photo >= 0 ? (
              <div
                className={`works-disc-head${disc === onRecord ? " is-on-record" : ""}`}
              >
                {photo >= 0 ? (
                  <button
                    type="button"
                    className="media-opener works-disc-photo"
                    onClick={() => onOpenCovers(images, photo, title)}
                    aria-label={t("works.openDisc", { disc, title })}
                  >
                    <WorksCoverImage
                      cover={images[photo]}
                      alt=""
                      t={t}
                      sizes={WORKS_COVER_SIZES.discPhoto}
                    />
                  </button>
                ) : null}
                {heading.length ? (
                  <p className="works-disc">{heading.join(" · ")}</p>
                ) : null}
              </div>
            ) : null}
            <ol>
              {discTracks.map((track) => {
                const about = [
                  worksText(track.credit, t),
                  worksText(track.note, t),
                ].filter(Boolean)
                return (
                  <li key={`${disc}-${track.no}`}>
                    <span className="works-track-no">
                      {String(track.no).padStart(2, "0")}
                    </span>
                    <span className="works-track-copy">
                      <strong>{track.title}</strong>
                      {about.length ? <small>{about.join(" · ")}</small> : null}
                    </span>
                    <ListenLinks track={track} t={t} />
                  </li>
                )
              })}
            </ol>
          </div>
        )
      })}
    </div>
  )
}

/** Images that open in the viewer: package contents and store bonuses. */
function ImageStrip({
  images,
  title,
  t,
  onOpenCovers,
}: {
  images: WorksCover[]
  title: string
  t: Translator
  onOpenCovers: OpenCovers
}) {
  if (!images.length) return null
  return (
    <ul className="works-thumbs">
      {images.map((image, index) => {
        const caption = worksText(image.caption, t)
        return (
          <li key={image.media}>
            <button
              type="button"
              className="media-opener"
              onClick={() => onOpenCovers(images, index, title)}
              aria-label={t("works.openImage", {
                title: caption || title,
              })}
              title={caption || undefined}
            >
              <WorksCoverImage
                cover={image}
                alt=""
                t={t}
                sizes={WORKS_COVER_SIZES.edition}
              />
            </button>
          </li>
        )
      })}
    </ul>
  )
}

function uniqueImages(groups: WorksCover[][]) {
  const seen = new Map<string, WorksCover>()
  for (const image of groups.flat())
    if (!seen.has(image.media)) seen.set(image.media, image)
  return [...seen.values()]
}

/**
 * Where a release is streamed or sold as a download, as outlined chips that
 * open the store. Each item beyond the main one is named above its chips.
 */
function StoreLinks({
  groups,
  title,
  t,
}: {
  groups: StoreGroup[]
  title: string
  t: Translator
}) {
  return (
    <>
      {groups.map((group, index) => {
        const item = worksText(group.item, t)
        return (
          <div key={index} className="works-stores">
            {item ? <p className="works-bonus-scope">{item}</p> : null}
            <ul>
              {group.links.map((link) => {
                const platform = t(`works.store.${link.platform}`)
                return (
                  <li key={link.platform}>
                    <ExternalLink
                      className={`works-chip works-store is-${link.platform}`}
                      href={link.url}
                      aria-label={t(
                        link.platform === "smart_link"
                          ? "works.openAllStores"
                          : link.platform === "label_page"
                            ? "works.openLabelPage"
                            : "works.openStore",
                        {
                          platform,
                          title: item ? `${title} ${item}` : title,
                        },
                      )}
                    >
                      {platform}
                      {link.hiRes ? <small>Hi-Res</small> : null}
                      <ArrowUpRight aria-hidden="true" />
                    </ExternalLink>
                  </li>
                )
              })}
            </ul>
          </div>
        )
      })}
    </>
  )
}

function BonusList({ items, t }: { items: StoreBonus[]; t: Translator }) {
  return (
    <ul className="works-bonuses">
      {items.map((bonus, index) => (
        <li key={index}>
          <span className="works-bonus-store">{worksText(bonus.store, t)}</span>
          <span>{worksText(bonus.item, t)}</span>
        </li>
      ))}
    </ul>
  )
}

function Facts({ facts, t }: { facts: [string, WorksText][]; t: Translator }) {
  const shown = facts
    .map(([key, value]) => [key, worksText(value, t)])
    .filter(([, value]) => value)
  if (!shown.length) return null
  return (
    <dl className="works-facts">
      {shown.map(([key, value]) => (
        <div key={key}>
          <dt>{t(key)}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  )
}

/**
 * A picker under the sleeve that some editions have and others lack. It
 * opens and closes smoothly, so switching editions does not jolt the buttons
 * below it.
 */
function ArtSlot({ open, children }: { open: boolean; children: ReactNode }) {
  return (
    <div className={`release-sheet-slot${open ? " is-open" : ""}`}>
      <div>{open ? children : null}</div>
    </div>
  )
}

/** The time the record takes to slide back into its sleeve before a swap. */
const RECORD_SWAP_MS = 260

/**
 * Round photos of an edition's discs under the sleeve; the chosen one is the
 * record that turns in the header.
 */
function DiscPicker({
  photos,
  tracks,
  value,
  onChange,
  t,
}: {
  photos: DiscImage[]
  tracks: WorksTrack[]
  value: number | null
  onChange: (disc: number) => void
  t: Translator
}) {
  return (
    <div
      className="release-sheet-discs"
      role="group"
      aria-label={t("works.discPicker")}
    >
      {photos.map(({ disc, image }) => {
        const label = worksText(
          tracks.find((track) => track.disc === disc)?.discLabel,
          t,
        )
        const name = [t("works.disc", { disc }), label]
          .filter(Boolean)
          .join(" · ")
        return (
          <button
            key={disc}
            type="button"
            aria-pressed={disc === value}
            aria-label={t("works.showDisc", { disc: name })}
            title={name}
            onClick={() => onChange(disc)}
          >
            <WorksCoverImage
              cover={image}
              alt=""
              t={t}
              sizes={WORKS_COVER_SIZES.discPhoto}
            />
          </button>
        )
      })}
    </div>
  )
}

function EditionPicker({
  editions,
  value,
  onChange,
  t,
}: {
  editions: PersonalEdition[]
  value: number
  onChange: (index: number) => void
  t: Translator
}) {
  return (
    <div
      className="works-edition-picker"
      role="group"
      aria-label={t("works.editionPicker")}
    >
      {editions.map((edition, index) => {
        const cover = edition.covers[0] ?? null
        const detail = [
          worksText(edition.format, t),
          edition.cancelled ? t("works.cancelled") : "",
        ]
          .filter(Boolean)
          .join(" · ")
        return (
          <button
            key={index}
            type="button"
            aria-pressed={index === value}
            onClick={() => onChange(index)}
          >
            <span className="works-edition-art" aria-hidden="true">
              {cover ? (
                <WorksCoverImage
                  cover={cover}
                  alt=""
                  t={t}
                  sizes={WORKS_COVER_SIZES.edition}
                />
              ) : (
                <Disc3 />
              )}
            </span>
            <span className="works-edition-text">
              <span className="works-edition-name">
                {worksText(edition.name, t)}
              </span>
              {detail ? <small>{detail}</small> : null}
            </span>
          </button>
        )
      })}
    </div>
  )
}

export function ReleaseSheet({
  release,
  locale,
  t,
  onClose,
  onOpenCovers,
}: {
  release: PersonalRelease
  locale: Locale
  t: Translator
  onClose: () => void
  onOpenCovers: OpenCovers
}) {
  const [editionIndex, setEditionIndex] = useState(() =>
    firstEdition(release.editions),
  )
  const [shown, setShown] = useState(0)
  // The disc chosen for the record, or null for the edition's first.
  const [chosenDisc, setChosenDisc] = useState<number | null>(null)
  const [swapping, setSwapping] = useState(false)
  const swapTimer = useRef<number | undefined>(undefined)
  useEffect(() => () => window.clearTimeout(swapTimer.current), [])
  const edition = release.editions[editionIndex] ?? null
  const covers = edition?.covers.length ? edition.covers : release.covers
  const cover = covers[shown] ?? null
  const caption = worksText(cover?.caption, t)
  const editionName = worksText(edition?.name, t)
  const tracks = edition ? edition.tracks : release.tracks
  const discPhotos = edition ? edition.discs : release.discs
  // The record in the header is the chosen edition's first disc, drawn when
  // that edition's disc has no photo (another edition's may look different).
  // With photos of two or more discs, any of them can be put on the record.
  const discChoice = discPhotos.length > 1
  const pickedDisc = discChoice
    ? (discPhotos.find((item) => item.disc === chosenDisc) ?? null)
    : null
  const recordDisc = pickedDisc
    ? pickedDisc.image
    : edition
      ? (discPhotos.find((item) => item.disc === 1)?.image ?? null)
      : release.disc
  const discOnRecord = discChoice
    ? (pickedDisc?.disc ??
      discPhotos.find((item) => item.image.media === recordDisc?.media)?.disc ??
      null)
    : null
  const storeBonuses = edition?.storeBonuses ?? []
  // The chosen edition's own items, then the release's.
  const stores = [...(edition?.stores ?? []), ...release.stores]
  const bonusImages = uniqueImages([
    ...storeBonuses.map((bonus) => bonus.images),
    ...release.storeBonuses.map((bonus) => bonus.images),
  ])
  const listened = new Set(
    tracks.filter((track) => track.listen).map((track) => track.title),
  ).size
  const chooseEdition = (index: number) => {
    window.clearTimeout(swapTimer.current)
    setSwapping(false)
    setEditionIndex(index)
    setShown(0)
    setChosenDisc(null)
  }
  // The record slides back into the sleeve, changes and slides out again;
  // with reduced motion it changes in place.
  const chooseDisc = (disc: number) => {
    if (disc === discOnRecord) return
    window.clearTimeout(swapTimer.current)
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      setSwapping(false)
      setChosenDisc(disc)
      return
    }
    setSwapping(true)
    swapTimer.current = window.setTimeout(() => {
      setChosenDisc(disc)
      setSwapping(false)
    }, RECORD_SWAP_MS)
  }
  return (
    <WorksSheet label={release.title} onClose={onClose}>
      <article className="release-sheet">
        <header className="release-head">
          {cover ? (
            <span className="release-head-backdrop" aria-hidden="true">
              <FadingCover cover={cover} t={t} sizes="320px" skeleton={false} />
            </span>
          ) : null}
          <div className="release-head-inner">
            <div className="release-head-art">
              {cover ? (
                <button
                  type="button"
                  className="media-opener release-head-cover"
                  onClick={() => onOpenCovers(covers, shown, release.title)}
                  aria-label={t("works.openCover", { title: release.title })}
                >
                  <Sleeve
                    cover={cover}
                    disc={recordDisc}
                    printed={(edition ?? release).printedDisc}
                    t={t}
                    sizes={WORKS_COVER_SIZES.sheet}
                    eager
                    fade
                    className={`is-sheet${swapping ? " is-swapping" : ""}`}
                  />
                </button>
              ) : (
                <Sleeve
                  cover={null}
                  t={t}
                  sizes={WORKS_COVER_SIZES.sheet}
                  className="is-sheet"
                />
              )}
              <ArtSlot open={covers.length > 1}>
                <div
                  className="release-sheet-editions"
                  role="group"
                  aria-label={t("works.coverPicker")}
                >
                  {covers.map((item, index) => (
                    <button
                      key={item.media}
                      type="button"
                      aria-pressed={index === shown}
                      aria-label={t("works.editionNumber", {
                        number: index + 1,
                        count: covers.length,
                      })}
                      title={worksText(item.caption, t) || undefined}
                      onClick={() => setShown(index)}
                    >
                      <WorksCoverImage
                        cover={item}
                        alt=""
                        t={t}
                        sizes={WORKS_COVER_SIZES.edition}
                      />
                    </button>
                  ))}
                </div>
              </ArtSlot>
              <ArtSlot open={discChoice}>
                <DiscPicker
                  photos={discPhotos}
                  tracks={tracks}
                  value={discOnRecord}
                  onChange={chooseDisc}
                  t={t}
                />
              </ArtSlot>
              {caption || cover?.thirdParty || cover?.credit ? (
                <p key={cover?.media} className="release-sheet-caption">
                  {caption ? <span>{caption}</span> : null}
                  {cover?.credit ? (
                    <small>
                      <CreditLine credit={cover.credit} t={t} />
                    </small>
                  ) : cover?.thirdParty ? (
                    <small>{t("works.thirdPartyFile")}</small>
                  ) : null}
                </p>
              ) : null}
            </div>
            <div className="release-head-copy">
              <p className="works-eyebrow">
                <time dateTime={release.date}>
                  {fullDate(release.date, locale)}
                </time>
                <span>{releaseKind(release, t)}</span>
                {release.cancelled ? <span>{t("works.cancelled")}</span> : null}
              </p>
              <h2>{release.title}</h2>
              {release.unit ? (
                <p className="release-sheet-unit">{release.unit}</p>
              ) : null}
              <p className="release-head-label">
                {worksText(release.label, t)}
              </p>
              <p className="release-head-figures">
                <span>
                  <strong>{tracks.length}</strong>
                  {t("works.figureTracks")}
                </span>
                {release.editions.length > 1 ? (
                  <span>
                    <strong>{release.editions.length}</strong>
                    {t("works.editions")}
                  </span>
                ) : null}
                {listened ? (
                  <span>
                    <strong>{listened}</strong>
                    {t("works.figureListen")}
                  </span>
                ) : null}
              </p>
              {release.editions.length > 1 ? (
                <EditionPicker
                  editions={release.editions}
                  value={editionIndex}
                  onChange={chooseEdition}
                  t={t}
                />
              ) : null}
            </div>
          </div>
        </header>
        {/* A new edition's tracklist and facts fade in as a whole. */}
        <div key={editionIndex} className="release-body">
          <section className="release-tracks" aria-label={t("works.tracklist")}>
            <p className="works-field-label">
              {t("works.tracklist")}
              {edition && release.editions.length > 1 ? (
                <small>{editionName}</small>
              ) : null}
            </p>
            <Tracklist
              tracks={tracks}
              photos={discPhotos}
              onRecord={discOnRecord}
              title={release.title}
              t={t}
              onOpenCovers={onOpenCovers}
            />
          </section>
          <aside className="release-aside">
            {edition ? (
              <section className="release-edition">
                <h3 className="release-edition-name">
                  {editionName}
                  {edition.cancelled ? (
                    <span className="tag is-accent">
                      {t("works.cancelled")}
                    </span>
                  ) : null}
                </h3>
                <Facts
                  facts={[
                    [
                      "works.editionDate",
                      edition.date ? fullDate(edition.date, locale) : "",
                    ],
                    ["works.catalog", edition.catalog],
                    ["works.jan", edition.jan],
                    ["works.price", edition.price],
                    ["works.discFormat", edition.format],
                    ["works.packaging", edition.packaging],
                  ]}
                  t={t}
                />
                {edition.bonuses.length || edition.bonusImages.length ? (
                  <>
                    <p className="works-field-label">{t("works.inPackage")}</p>
                    {edition.bonuses.length ? (
                      <ul className="works-package">
                        {edition.bonuses.map((item, index) => (
                          <li key={index}>{worksText(item, t)}</li>
                        ))}
                      </ul>
                    ) : null}
                    <ImageStrip
                      images={edition.bonusImages}
                      title={release.title}
                      t={t}
                      onOpenCovers={onOpenCovers}
                    />
                  </>
                ) : null}
              </section>
            ) : (
              // A release sold in one version shows its own facts here.
              <section className="release-edition">
                <h3 className="release-edition-name">
                  {releaseKind(release, t)}
                </h3>
                <Facts
                  facts={[
                    ["works.editionDate", fullDate(release.date, locale)],
                    ["works.labelName", release.label],
                    ["works.catalog", release.catalog],
                  ]}
                  t={t}
                />
              </section>
            )}
            {stores.length ? (
              <section className="release-bonuses">
                <p className="works-field-label">{t("works.stores")}</p>
                <StoreLinks groups={stores} title={release.title} t={t} />
              </section>
            ) : null}
            {storeBonuses.length || release.storeBonuses.length ? (
              <section className="release-bonuses">
                <p className="works-field-label">{t("works.storeBonuses")}</p>
                {storeBonuses.length ? (
                  <BonusList items={storeBonuses} t={t} />
                ) : null}
                {release.storeBonuses.length ? (
                  <>
                    {edition ? (
                      <p className="works-bonus-scope">
                        {t("works.anyEdition")}
                      </p>
                    ) : null}
                    <BonusList items={release.storeBonuses} t={t} />
                  </>
                ) : null}
                <ImageStrip
                  images={bonusImages}
                  title={release.title}
                  t={t}
                  onOpenCovers={onOpenCovers}
                />
              </section>
            ) : null}
          </aside>
        </div>
      </article>
    </WorksSheet>
  )
}

/** A row of covers for each year, the year beside it. */
export function PersonalView({
  t,
  onOpenRelease,
}: {
  t: Translator
  onOpenRelease: (id: string) => void
}) {
  const [filter, setFilter] = useState<PersonalFilter>("all")
  const [order, setOrder] = useState<Order>("newest")
  const groups = useMemo(
    () =>
      groupByYear(
        byDate(
          personalReleases.filter((release) => keep(release, filter)),
          order,
        ),
      ),
    [filter, order],
  )
  return (
    <>
      <div className="works-toolbar">
        <FilterButtons
          label={t("works.personalFilter")}
          options={FILTERS}
          value={filter}
          onChange={setFilter}
          name={(item) =>
            item === "unit" ? "works.units" : `works.formats.${item}`
          }
          count={(item) =>
            personalReleases.filter((release) => keep(release, item)).length
          }
          t={t}
        />
        <OrderToggle order={order} onChange={setOrder} t={t} />
      </div>
      {groups.length ? (
        <ol className="release-years">
          {groups.map((group) => (
            <li key={group.year} className="release-year">
              <h3 className="works-year-label">
                <span>{group.year}</span>
                <small>
                  {t("works.releaseCount", { count: group.items.length })}
                </small>
              </h3>
              <ul className="release-grid">
                {group.items.map((release) => (
                  <ReleaseCard
                    key={release.id}
                    release={release}
                    t={t}
                    onOpen={() => onOpenRelease(release.id)}
                  />
                ))}
              </ul>
            </li>
          ))}
        </ol>
      ) : (
        <p className="works-empty">
          <Disc3 aria-hidden="true" />
          {t("works.empty")}
        </p>
      )}
    </>
  )
}
