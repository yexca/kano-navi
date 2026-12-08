import type { Locale, MediaItem, PostStatus, Translator } from "@/types"
import { Link2Off } from "lucide-react"

import { ExternalLink } from "@/site/links"
import { mediaSrcSet } from "@/lib/media"
import {
  AccountAvatar,
  isPlayable,
  MediaKindMark,
} from "@/dashboard/components/post-wall"
import {
  dateKey,
  formatJapanDay,
  formatJapanTime,
  formatStamp,
} from "@/dashboard/format"

/**
 * A status's media for the viewer: a video or GIF without a cached file
 * links to the status, where it plays, unless X no longer has that status.
 */
export function statusMedia(status: PostStatus): MediaItem[] {
  return status.media
    .filter((item) => item.url)
    .map((item) =>
      isPlayable(item) && !item.videoUrl && !status.deletedOnX
        ? { ...item, href: status.url }
        : item,
    )
}

/** A status's name: its author's display name, else the @handle. */
export function statusName(status: PostStatus) {
  return (
    status.authorName || (status.authorHandle ? `@${status.authorHandle}` : "X")
  )
}

/**
 * A status's time beside the post or repost that shows it: the Japan date
 * and time, with the year when it is not the year of `reference`.
 */
export function StatusTime({
  value,
  reference,
  locale,
  t,
}: {
  value: string | null
  reference: string
  locale: Locale
  t: Translator
}) {
  if (!value) return null
  const year = dateKey(value).slice(0, 4)
  const stamp = formatStamp(value)
  return (
    <time
      dateTime={value}
      title={`${formatJapanDay(value, locale)} ${formatJapanTime(value)} ${t("common.timezoneShort")}`}
    >
      {year && year !== dateKey(reference).slice(0, 4)
        ? `${year}.${stamp}`
        : stamp}
    </time>
  )
}

/** A status author's small portrait, or the handle's initial. */
export function StatusAvatar({ status }: { status: PostStatus }) {
  return (
    <AccountAvatar
      key={status.authorAvatarUrl || ""}
      url={status.authorAvatarUrl}
      handle={status.authorHandle}
      className="posts-status-avatar"
    />
  )
}

/**
 * A status's images as small square thumbnails, each opening the viewer
 * with all of them; `limit` shows the first ones and counts the rest on the
 * last.
 */
export function StatusThumbs({
  media,
  limit,
  className,
  t,
  onOpenMedia,
}: {
  media: MediaItem[]
  limit: number
  className: string
  t: Translator
  onOpenMedia: (media: MediaItem[], index: number) => void
}) {
  if (!media.length) return null
  const shown = media.slice(0, limit)
  const rest = media.length - shown.length
  return (
    <div className={className}>
      {shown.map((item, index) => (
        <button
          key={item.id || item.url}
          type="button"
          className="media-opener"
          onClick={() => onOpenMedia(media, index)}
          aria-label={`${t("feed.openMedia")} ${index + 1}`}
        >
          <img
            src={item.url || undefined}
            srcSet={mediaSrcSet(item.url, item.width)}
            sizes="96px"
            alt={item.alt || ""}
            loading="lazy"
          />
          <MediaKindMark kind={item.kind} />
          {rest > 0 && index === shown.length - 1 ? (
            <span className="posts-thumb-more" aria-hidden="true">
              +{rest}
            </span>
          ) : null}
        </button>
      ))}
    </div>
  )
}

/**
 * A link to a status's page, named for screen readers by its author, or plain
 * text when X no longer has the status.
 */
export function StatusLink({
  status,
  className,
  t,
}: {
  status: PostStatus
  className: string
  t: Translator
}) {
  const name = statusName(status)
  if (status.deletedOnX) return <span className={className}>{name}</span>
  return (
    <ExternalLink
      className={`card-link ${className}`}
      href={status.url}
      aria-label={t("posts.openStatus", { name })}
    >
      {name}
    </ExternalLink>
  )
}

/** A quiet Deleted mark for a repost or status X no longer has. */
export function StatusDeletedMark({
  title,
  t,
}: {
  title: string
  t: Translator
}) {
  return (
    <span className="post-note-deleted" title={title}>
      <Link2Off aria-hidden="true" />
      {t("feed.deleted")}
    </span>
  )
}
