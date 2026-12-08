import type { Locale, MediaItem, PostRepost, Translator } from "@/types"
import { useId, useState } from "react"
import { ChevronDown, ChevronUp, Repeat2 } from "lucide-react"

import {
  TranslationToggle,
  useTranslatedText,
} from "@/components/translated-text"
import { followCardLink } from "@/site/links"
import { formatJapanTime } from "@/dashboard/format"
import {
  StatusAvatar,
  StatusDeletedMark,
  StatusLink,
  StatusThumbs,
  StatusTime,
  statusMedia,
} from "./status-parts"

/** How many of a group's reposts show before the rest are asked for. */
export const REPOSTS_SHOWN = 2

/**
 * One reposted status as a compact row: a small portrait, the author and
 * the original time, two lines of wording, and its first image on the right.
 * The row follows the status's link; the image opens the viewer.
 */
function RepostRow({
  repost,
  locale,
  t,
  onOpenMedia,
}: {
  repost: PostRepost
  locale: Locale
  t: Translator
  onOpenMedia: (media: MediaItem[], index: number) => void
}) {
  const { status } = repost
  const wording = useTranslatedText(
    status.text || "",
    status.translations,
    status.sourceLanguage,
  )
  const media = statusMedia(status)
  const linked = !status.deletedOnX
  const deletedTitle = status.deletedOnX
    ? t("feed.deletedOnX")
    : repost.deletedOnX
      ? t("posts.repostDeletedOnX")
      : null
  return (
    <article
      className={`posts-repost${linked ? " link-card" : ""}${media.length ? " has-thumb" : ""}`}
      onClick={linked ? followCardLink : undefined}
    >
      <StatusAvatar status={status} />
      <div className="posts-repost-body">
        <p className="posts-status-head">
          <StatusLink status={status} className="posts-status-name" t={t} />
          {status.authorName && status.authorHandle ? (
            <span className="posts-status-handle">@{status.authorHandle}</span>
          ) : null}
          {status.publishedAt ? <span aria-hidden="true">·</span> : null}
          <StatusTime
            value={status.publishedAt}
            reference={repost.repostedAt}
            locale={locale}
            t={t}
          />
          <TranslationToggle state={wording} t={t} />
          {deletedTitle ? (
            <StatusDeletedMark title={deletedTitle} t={t} />
          ) : null}
        </p>
        {wording.text ? (
          <p className="posts-status-text" lang={wording.lang}>
            {wording.text}
          </p>
        ) : null}
      </div>
      <StatusThumbs
        media={media}
        limit={1}
        className="posts-repost-media"
        t={t}
        onOpenMedia={onOpenMedia}
      />
    </article>
  )
}

/**
 * The reposts one account made in a row on one day, newest first: a header
 * naming the account (with the count and the time span when there are
 * more than one), then the reposted statuses, the first two at once and the
 * rest on request.
 */
export function RepostGroup({
  reposts,
  locale,
  t,
  onOpenMedia,
}: {
  reposts: PostRepost[]
  locale: Locale
  t: Translator
  onOpenMedia: (media: MediaItem[], index: number) => void
}) {
  const [open, setOpen] = useState(false)
  const listId = useId()
  const account = `@${String(reposts[0].accountHandle || "").replace(/^@/u, "")}`
  const count = reposts.length
  const newest = formatJapanTime(reposts[0].repostedAt)
  const oldest = formatJapanTime(reposts[count - 1].repostedAt)
  const hidden = count - REPOSTS_SHOWN
  const shown = open || hidden <= 0 ? reposts : reposts.slice(0, REPOSTS_SHOWN)
  return (
    <section className="posts-reposts" aria-labelledby={`${listId}-head`}>
      <p className="posts-reposts-head" id={`${listId}-head`}>
        <Repeat2 aria-hidden="true" />
        <span className="posts-reposts-who">
          {count > 1
            ? t("posts.repostedCount", { account, count })
            : t("posts.reposted", { account })}
        </span>
        <span aria-hidden="true">·</span>
        <time dateTime={reposts[count - 1].repostedAt}>
          {count > 1 && oldest !== newest ? `${oldest}–${newest}` : newest}
        </time>
      </p>
      <ul className="posts-reposts-list" id={listId}>
        {shown.map((repost) => (
          <li key={repost.id} data-post-id={repost.id}>
            <RepostRow
              repost={repost}
              locale={locale}
              t={t}
              onOpenMedia={onOpenMedia}
            />
          </li>
        ))}
      </ul>
      {hidden > 0 ? (
        <button
          type="button"
          className="posts-reposts-more"
          aria-expanded={open}
          aria-controls={listId}
          onClick={() => setOpen((value) => !value)}
        >
          {open ? (
            <ChevronUp aria-hidden="true" />
          ) : (
            <ChevronDown aria-hidden="true" />
          )}
          {open ? t("posts.showFewer") : t("posts.showMore", { count: hidden })}
        </button>
      ) : null}
    </section>
  )
}
