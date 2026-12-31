import type { Locale, Translator } from "@/types"
import type { CSSProperties } from "react"
import { useLayoutEffect, useRef, useState } from "react"
import { ArrowUpRight, ImageOff, Images } from "lucide-react"

import { mediaSrcSet } from "@/lib/media"
import { ExternalLink } from "@/site/links"
import { worksText } from "@/works/works-text"
import {
  localized,
  sourceName,
  type FixedMediaItem,
  type HistoryMediaItem,
  type ReleaseCoverItem,
} from "./media"

export type { HistoryMediaItem }

/** How wide each history picture shows (src/history/history.css). */
export const HISTORY_IMAGE_SIZES = {
  identity: "(max-width: 760px) 190px, 420px",
  lead: "(max-width: 760px) 310px, 306px",
  leadRest: "57px",
  thumb: "(max-width: 760px) 68px, 100px",
  gallery: "(max-width: 760px) 50vw, 240px",
} as const

/**
 * A Journey image or a Works cover; a missing file shows an explicit
 * unavailable state.
 * With sizes it offers the server's smaller copies; without, as in the
 * viewer, it loads the original.
 * Until the file arrives the image stays hidden, its frame under a sheen
 * (src/history/history.css), and then fades in; one already in the cache
 * shows at once.
 */
export function HistoryImage({
  item,
  locale,
  t,
  eager = false,
  decorative = false,
  sizes,
  focus,
}: {
  item: HistoryMediaItem
  locale: Locale
  t: Translator
  eager?: boolean
  decorative?: boolean
  sizes?: string
  /** Where a cropping box anchors the image (CSS object-position). */
  focus?: string
}) {
  const [failed, setFailed] = useState(false)
  const [load, setLoad] = useState<"loading" | "shown" | "cached">("loading")
  const imageRef = useRef<HTMLImageElement>(null)
  useLayoutEffect(() => {
    const image = imageRef.current
    setLoad(image?.complete && image.naturalWidth > 0 ? "cached" : "loading")
  }, [item.url])
  if (failed) {
    return (
      <span
        className="history-missing"
        role={decorative ? undefined : "img"}
        aria-label={decorative ? undefined : localized(item.title, locale)}
      >
        <ImageOff aria-hidden="true" />
        <span>{t("history.imageUnavailable")}</span>
      </span>
    )
  }
  return (
    <img
      ref={imageRef}
      className={`history-image${load === "cached" ? "" : ` is-${load}`}`}
      src={item.url}
      srcSet={sizes ? mediaSrcSet(item.url, item.width) : undefined}
      sizes={sizes}
      alt={decorative ? "" : localized(item.title, locale)}
      width={item.width}
      height={item.height}
      loading={eager ? "eager" : "lazy"}
      decoding="async"
      style={focus ? { objectPosition: focus } : undefined}
      onLoad={() =>
        setLoad((current) => (current === "loading" ? "shown" : current))
      }
      onError={() => setFailed(true)}
    />
  )
}

/** A picture that opens the image viewer. */
function HistoryOpener({
  item,
  locale,
  t,
  sizes,
  onOpen,
  more = 0,
  className = "",
  ratio,
}: {
  item: HistoryMediaItem
  locale: Locale
  t: Translator
  sizes: string
  onOpen: () => void
  /** How many further pictures this one stands for on a phone. */
  more?: number
  className?: string
  /** The width of the frame over its height, where its height is set. */
  ratio?: number
}) {
  return (
    <button
      type="button"
      className={`history-opener media-opener ${className}`}
      style={ratio ? ({ "--ratio": ratio } as CSSProperties) : undefined}
      onClick={onOpen}
      aria-label={t("history.openImage", {
        title: localized(item.title, locale),
      })}
    >
      <HistoryImage
        item={item}
        locale={locale}
        t={t}
        decorative
        sizes={sizes}
        focus={item.origin === "fixed" ? item.focus : undefined}
      />
      {more ? (
        <span className="history-opener-more" aria-hidden="true">
          <Images />+{more}
        </span>
      ) : null}
    </button>
  )
}

/**
 * A key milestone leads with one large picture, whole, and keeps the others
 * as a column of thumbnails. Every other milestone has a row of thumbnails,
 * of which a phone shows the first with a count of the rest.
 */
export function MilestoneMedia({
  media,
  highlight,
  locale,
  t,
  onOpen,
}: {
  media: HistoryMediaItem[]
  highlight: boolean
  locale: Locale
  t: Translator
  onOpen: (index: number) => void
}) {
  if (highlight) {
    const [lead, ...rest] = media
    return (
      <div className="milestone-lead">
        <HistoryOpener
          item={lead}
          locale={locale}
          t={t}
          sizes={HISTORY_IMAGE_SIZES.lead}
          onOpen={() => onOpen(0)}
          className="is-lead"
          ratio={lead.width / lead.height}
        />
        {rest.length ? (
          <div className="milestone-lead-rest">
            {rest.map((item, index) => (
              <HistoryOpener
                key={item.id}
                item={item}
                locale={locale}
                t={t}
                sizes={HISTORY_IMAGE_SIZES.leadRest}
                onOpen={() => onOpen(index + 1)}
              />
            ))}
          </div>
        ) : null}
      </div>
    )
  }
  return (
    <div className="milestone-thumbs">
      {media.map((item, index) => (
        <HistoryOpener
          key={item.id}
          item={item}
          locale={locale}
          t={t}
          sizes={HISTORY_IMAGE_SIZES.thumb}
          onOpen={() => onOpen(index)}
          more={index === 0 ? media.length - 1 : 0}
          // Neither a tall figure nor a wide frame takes the row over.
          ratio={Math.min(1.6, Math.max(0.75, item.width / item.height))}
        />
      ))}
    </div>
  )
}

export function GalleryTile({
  item,
  locale,
  t,
  onOpen,
}: {
  item: HistoryMediaItem
  locale: Locale
  t: Translator
  onOpen: () => void
}) {
  // A release's covers share its title, so each names its edition.
  const note =
    item.origin === "release"
      ? item.cover.caption
        ? worksText(item.cover.caption, t)
        : null
      : item.credit
  return (
    <figure className="gallery-tile">
      <HistoryOpener
        item={item}
        locale={locale}
        t={t}
        sizes={HISTORY_IMAGE_SIZES.gallery}
        onOpen={onOpen}
      />
      <figcaption>
        <strong>{localized(item.title, locale)}</strong>
        {note ? <small>{note}</small> : null}
        <small className="gallery-tile-date">
          {item.date || t("history.dateUnknown")}
        </small>
      </figcaption>
    </figure>
  )
}

/** Provenance panel for the shared image dialog. */
export function ImageDetails({
  item,
  locale,
  t,
}: {
  item: HistoryMediaItem
  locale: Locale
  t: Translator
}) {
  return item.origin === "release" ? (
    <ReleaseCoverDetails item={item} t={t} />
  ) : (
    <FixedImageDetails item={item} locale={locale} t={t} />
  )
}

/**
 * A release cover's panel, with the Works page's provenance: the file's page,
 * whether it is the publisher's or a third party's, and who scanned or gave
 * it.
 */
function ReleaseCoverDetails({
  item,
  t,
}: {
  item: ReleaseCoverItem
  t: Translator
}) {
  const { cover } = item
  const credit = cover.credit
  const note = item.cancelled
    ? "cancelledRelease"
    : cover.thirdParty
      ? "thirdPartyCover"
      : "cover"
  return (
    <div className="image-details">
      <p className="kicker">{t("history.mediaKind.cover")}</p>
      <h2>{item.title.en}</h2>
      {cover.caption ? <p>{worksText(cover.caption, t)}</p> : null}
      <dl>
        <div>
          <dt>{t("history.dateKind.release")}</dt>
          <dd>{item.date}</dd>
        </div>
        <div>
          <dt>{t("history.imageSize")}</dt>
          <dd>
            {cover.width} × {cover.height} ·{" "}
            {cover.media.split(".").pop()?.toUpperCase()}
          </dd>
        </div>
        <div>
          <dt>{t("history.imageSource")}</dt>
          <dd>
            {t(
              cover.thirdParty
                ? "history.sourceKind.thirdPartyCover"
                : "history.sourceKind.officialCover",
            )}
          </dd>
        </div>
        {credit ? (
          <div>
            <dt>{t("history.creator")}</dt>
            <dd>
              {credit.url && credit.name ? (
                <ExternalLink className="text-link" href={credit.url}>
                  {t(`history.coverCredit.${credit.role}`, {
                    name: credit.name,
                  })}
                </ExternalLink>
              ) : (
                t(`history.coverCredit.${credit.role}`, {
                  name: credit.name ?? "",
                })
              )}
            </dd>
          </div>
        ) : null}
      </dl>
      <p className="image-details-note">{t(`history.imageNote.${note}`)}</p>
      <div className="image-details-links">
        <a
          className="pill-button"
          href={`/works?release=${encodeURIComponent(item.releaseId)}`}
        >
          {t("history.openRelease")}
        </a>
        {cover.source ? (
          <ExternalLink className="text-link" href={cover.source}>
            {t("history.openSource")} · {sourceName(cover.source, t)}
            <ArrowUpRight aria-hidden="true" />
          </ExternalLink>
        ) : cover.sourceLabel ? (
          <span className="text-link">{cover.sourceLabel}</span>
        ) : null}
      </div>
      <p className="image-details-rights">{t("history.imageRights")}</p>
    </div>
  )
}

function FixedImageDetails({
  item,
  locale,
  t,
}: {
  item: FixedMediaItem
  locale: Locale
  t: Translator
}) {
  return (
    <div className="image-details">
      <p className="kicker">{t(`history.mediaKind.${item.category}`)}</p>
      <h2>{localized(item.title, locale)}</h2>
      <dl>
        <div>
          <dt>{t(`history.dateKind.${item.dateKind}`)}</dt>
          <dd>{item.date || t("history.dateUnknown")}</dd>
        </div>
        <div>
          <dt>{t("history.imageSize")}</dt>
          <dd>
            {item.width} × {item.height} ·{" "}
            {item.mimeType.slice(6).toUpperCase()}
          </dd>
        </div>
        <div>
          <dt>{t("history.imageSource")}</dt>
          <dd>{t(`history.sourceKind.${item.sourceKind}`)}</dd>
        </div>
        {item.creator ? (
          <div>
            <dt>{t("history.creator")}</dt>
            <dd>{item.creator}</dd>
          </div>
        ) : null}
        {item.frameTime ? (
          <div>
            <dt>{t("history.frameTime")}</dt>
            <dd>{item.frameTime}</dd>
          </div>
        ) : null}
      </dl>
      {item.note ? (
        <p className="image-details-note">
          {t(`history.imageNote.${item.note}`)}
        </p>
      ) : null}
      <div className="image-details-links">
        <ExternalLink className="pill-button" href={item.sourcePage}>
          {t("history.openSource")} · {sourceName(item.sourcePage, t)}
          <ArrowUpRight aria-hidden="true" />
        </ExternalLink>
        <ExternalLink className="text-link" href={item.sourceUrl}>
          {t(
            item.sourceKind === "streamArchive"
              ? "history.originalStream"
              : item.frameTime
                ? "history.videoAtFrame"
                : "history.sourceImage",
          )}
          <ArrowUpRight aria-hidden="true" />
        </ExternalLink>
      </div>
      {item.credit ? (
        <p className="image-details-credit">{item.credit}</p>
      ) : null}
      <p className="image-details-rights">{t("history.imageRights")}</p>
    </div>
  )
}
