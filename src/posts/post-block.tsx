import type { Locale, MediaItem, Post, PostStatus, Translator } from "@/types"
import { Repeat2 } from "lucide-react"

import {
  TranslationToggle,
  useTranslatedText,
} from "@/components/translated-text"
import { ExternalLink, followCardLink } from "@/site/links"
import { PostNote } from "@/dashboard/components/post-wall"
import { dateKey } from "@/dashboard/format"
import { shownPost } from "./blocks"
import {
  StatusAvatar,
  StatusDeletedMark,
  StatusLink,
  StatusThumbs,
  StatusTime,
  statusMedia,
} from "./status-parts"

/**
 * The status a reply answers, above it: a small portrait, the author, the
 * time, two lines of wording and small thumbnails, the card following the
 * status's link. A status the pool does not hold is one line naming whom
 * the reply answers. A connector joins either to the reply's portrait.
 */
function ReplyParent({
  status,
  reference,
  locale,
  t,
  onOpenMedia,
}: {
  status: PostStatus
  /** The reply's time, which decides whether the parent's names its year. */
  reference: string
  locale: Locale
  t: Translator
  onOpenMedia: (media: MediaItem[], index: number) => void
}) {
  const wording = useTranslatedText(
    status.text || "",
    status.translations,
    status.sourceLanguage,
  )
  if (status.unavailable)
    return (
      <p className="posts-parent is-unavailable">
        <span className="posts-parent-dot" aria-hidden="true" />
        <ExternalLink className="posts-parent-missing" href={status.url}>
          {status.authorHandle
            ? t("posts.replyingTo", { handle: `@${status.authorHandle}` })
            : t("posts.replyingToPost")}
        </ExternalLink>
      </p>
    )
  const linked = !status.deletedOnX
  return (
    <div
      className={`posts-parent${linked ? " link-card" : ""}`}
      onClick={linked ? followCardLink : undefined}
    >
      <StatusAvatar status={status} />
      <div className="posts-parent-body">
        <p className="posts-status-head">
          <StatusLink status={status} className="posts-status-name" t={t} />
          {status.authorName && status.authorHandle ? (
            <span className="posts-status-handle">@{status.authorHandle}</span>
          ) : null}
          <span aria-hidden="true">·</span>
          <StatusTime
            value={status.publishedAt}
            reference={reference}
            locale={locale}
            t={t}
          />
          <TranslationToggle state={wording} t={t} />
          {status.deletedOnX ? (
            <StatusDeletedMark title={t("feed.deletedOnX")} t={t} />
          ) : null}
        </p>
        {wording.text ? (
          <p className="posts-status-text" lang={wording.lang}>
            {wording.text}
          </p>
        ) : null}
        <StatusThumbs
          media={statusMedia(status)}
          limit={4}
          className="posts-parent-media"
          t={t}
          onOpenMedia={onOpenMedia}
        />
      </div>
    </div>
  )
}

/**
 * The own accounts' reposts of an own post, under it, oldest first: a self
 * repost puts the post on the timeline again, where the Reposts and All
 * lists show it at the repost, so the post names each with the repeat mark,
 * the account and the repost's time (with the year when it is not the
 * post's).
 */
function OwnReposts({
  post,
  locale,
  t,
}: {
  post: Post
  locale: Locale
  t: Translator
}) {
  const reposts = post.ownReposts || []
  if (!reposts.length) return null
  return (
    <ul className="posts-own-reposts">
      {reposts.map((repost) => (
        <li key={`${repost.accountHandle}-${repost.repostedAt}`}>
          <Repeat2 aria-hidden="true" />
          <span className="posts-own-reposts-who">
            {t("posts.reposted", { account: `@${repost.accountHandle}` })}
          </span>
          <span aria-hidden="true">·</span>
          <StatusTime
            value={repost.repostedAt}
            reference={post.publishedAt}
            locale={locale}
            t={t}
          />
          {repost.deletedOnX ? (
            <StatusDeletedMark title={t("posts.repostDeletedOnX")} t={t} />
          ) : null}
        </li>
      ))}
    </ul>
  )
}

/**
 * A post, or an own thread oldest post first, as the archive shows it. A
 * reply opens with the status it answers; a thread's later posts show only
 * their time (with the date when the thread has run past its first day),
 * joined to the first by a connector. A post an own account reposted names
 * those reposts under it.
 */
export function PostBlock({
  posts,
  avatarUrl,
  accountAvatars,
  locale,
  now,
  t,
  onOpenMedia,
}: {
  posts: Post[]
  avatarUrl: string | null
  accountAvatars?: Record<string, string | null>
  locale: Locale
  now: number
  t: Translator
  onOpenMedia: (media: MediaItem[], index: number) => void
}) {
  const firstDay = dateKey(posts[0].publishedAt)
  return (
    <div className={`posts-block${posts.length > 1 ? " is-thread" : ""}`}>
      {posts.map((post, index) => {
        const parent =
          index === 0 && post.kind === "reply" ? post.replyTo : null
        return (
          <div
            key={post.id}
            className={`posts-block-item${index ? " is-follow" : ""}${parent ? " is-reply" : ""}`}
            data-post-id={post.id}
          >
            {parent ? (
              <ReplyParent
                status={parent}
                reference={post.publishedAt}
                locale={locale}
                t={t}
                onOpenMedia={onOpenMedia}
              />
            ) : null}
            <PostNote
              post={shownPost(post)}
              avatarUrl={avatarUrl}
              accountAvatars={accountAvatars}
              absoluteTime={
                index && dateKey(post.publishedAt) !== firstDay ? true : "clock"
              }
              clamp={false}
              locale={locale}
              now={now}
              t={t}
              onOpenMedia={onOpenMedia}
            />
            <OwnReposts post={post} locale={locale} t={t} />
          </div>
        )
      })}
    </div>
  )
}
