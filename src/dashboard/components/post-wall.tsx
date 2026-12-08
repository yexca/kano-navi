import type {
  Locale,
  MediaItem,
  Post,
  PostQuote,
  RichSegment,
  Translator,
} from "@/types"
import type { CSSProperties, ReactNode, RefObject } from "react"
import { useLayoutEffect, useMemo, useRef, useState } from "react"
import {
  ArrowUpRight,
  History,
  ImageOff,
  MessageSquareOff,
  Play,
  Repeat2,
  X,
} from "lucide-react"

import type { TranslatedTextState } from "@/components/translated-text"
import {
  TranslationToggle,
  useTranslatedText,
} from "@/components/translated-text"
import { EmptyNote, Placeholder, SectionTitle } from "@/site/site-shell"
import { BilibiliLogo, ExternalLink, followCardLink } from "@/site/links"
import { isMediaUrl, mediaSrcSet } from "@/lib/media"
import {
  formatJapanDay,
  formatJapanTime,
  formatRelative,
  formatStamp,
} from "../format"
import { usePostWallLayout } from "./post-wall-layout"
import { Engagement, PostOpenLink } from "./post-note-parts"
import { SheetDialog } from "./sheet-dialog"

// A post's images fill a card of the post grid or the posts page's column;
// a lone image can take the whole card.
const POST_MEDIA_SIZES =
  "(max-width: 640px) 100vw, (max-width: 1200px) 34vw, 420px"

/**
 * A video's or GIF's still. It plays in the viewer once its file is cached,
 * and opens its post on X until then.
 */
export function isPlayable(item: Pick<MediaItem, "kind">) {
  return item.kind === "video" || item.kind === "gif"
}

/** The accessible name of a video's or GIF's link. */
export function playLabel(item: Pick<MediaItem, "kind">, t: Translator) {
  return t(item.kind === "gif" ? "feed.playGif" : "feed.playVideo")
}

/**
 * A set for the viewer, its videos and GIFs without a cached file linked to
 * the page they play on; the rest, and every one without a page, open in the
 * viewer.
 */
function linkedMedia(media: MediaItem[], href: string | null): MediaItem[] {
  if (!href) return media
  return media.map((item) =>
    isPlayable(item) && !item.videoUrl ? { ...item, href } : item,
  )
}

/** The mark over a video's or GIF's still: a play button or a GIF tag. */
export function MediaKindMark({ kind }: { kind?: MediaItem["kind"] }) {
  if (kind === "video")
    return (
      <span className="media-kind-mark is-video" aria-hidden="true">
        <Play />
      </span>
    )
  if (kind === "gif")
    return (
      <span className="media-kind-mark is-gif" aria-hidden="true">
        GIF
      </span>
    )
  return null
}

/**
 * One image of a post in the viewer. A video or GIF with a cached file plays
 * there, a GIF looping without sound; one without carries its mark and opens
 * the page it plays on.
 */
export function PostMediaView({
  item,
  t,
}: {
  item: Pick<
    MediaItem,
    "url" | "alt" | "kind" | "href" | "videoUrl" | "width" | "height"
  >
  t: Translator
}) {
  if (item.videoUrl && isPlayable(item)) {
    const gif = item.kind === "gif"
    return (
      <video
        key={item.videoUrl}
        src={item.videoUrl}
        poster={item.url || undefined}
        width={item.width ?? undefined}
        height={item.height ?? undefined}
        aria-label={item.alt || playLabel(item, t)}
        controls={!gif}
        loop={gif}
        muted={gif}
        autoPlay
        playsInline
        preload="metadata"
      />
    )
  }
  const image = <img src={item.url || undefined} alt={item.alt || ""} />
  return item.href && isPlayable(item) ? (
    <ExternalLink
      className="media-dialog-play"
      href={item.href}
      aria-label={playLabel(item, t)}
    >
      {image}
      <MediaKindMark kind={item.kind} />
    </ExternalLink>
  ) : (
    image
  )
}

/** Ready local media can open in the viewer; anything else stays labelled. */
export function postMedia(post: Post): MediaItem[] {
  if (Array.isArray(post.media) && post.media.length) return post.media
  return post.mediaUrl
    ? [
        {
          id: null,
          url: post.mediaUrl,
          status: post.mediaStatus || "ready",
          sourceUrl: null,
        },
      ]
    : []
}

/**
 * The wording shown: a translation as text, or the original with its
 * stickers inline at text height, each a cached local picture named by its
 * caption, or the caption itself until the picture is cached.
 */
export function PostWording({
  wording,
  rich,
}: {
  wording: TranslatedTextState
  rich?: RichSegment[] | null
}) {
  if (wording.shown || !rich?.length) return <>{wording.text}</>
  return (
    <>
      {rich.map((segment, index) => {
        if ("text" in segment) return segment.text
        return segment.url && isMediaUrl(segment.url) ? (
          <img
            key={index}
            className="post-sticker"
            src={segment.url}
            alt={segment.emoji}
            title={segment.emoji}
            loading="lazy"
          />
        ) : (
          segment.emoji
        )
      })}
    </>
  )
}

/** Whether there is wording to show: text, or stickers in the original. */
function hasWording(wording: TranslatedTextState, rich?: RichSegment[] | null) {
  return Boolean(wording.text) || (!wording.shown && Boolean(rich?.length))
}

/**
 * Whether a post is a Bilibili dynamic: it names its source instead of a
 * handle and has no engagement counts. A forward quotes the dynamic it
 * forwards.
 */
export function isBilibiliPost(post: Pick<Post, "source">) {
  return post.source === "bilibili"
}

/** One account the post filters offer: an X handle or a Bilibili mid. */
export interface PostAccount {
  handle: string
  bilibili: boolean
}

/** The accounts in filter order: the X handles, then the Bilibili mids. */
export function postAccounts(xAccounts: string[], bilibiliAccounts: string[]) {
  return [
    ...xAccounts.map((handle) => ({ handle, bilibili: false })),
    ...bilibiliAccounts.map((handle) => ({ handle, bilibili: true })),
  ]
}

/** A filter's name: the @handle, or the bilibili mark for a Bilibili mid. */
export function PostAccountLabel({ account }: { account: PostAccount }) {
  return account.bilibili ? (
    <>
      <BilibiliLogo className="account-mark" aria-hidden="true" />
      bilibili
    </>
  ) : (
    <>@{account.handle}</>
  )
}

/** An account's avatar keyed by "<source>:<lowercase handle>". */
type AccountAvatars = Record<string, string | null>

/**
 * The account's entry in the avatar map: its cached image, null when the
 * operator hid it, or undefined when there is none.
 */
export function accountAvatar(
  source: string,
  handle: string | null | undefined,
  accountAvatars: AccountAvatars | undefined,
): string | null | undefined {
  const key = String(handle || "")
    .trim()
    .replace(/^@/u, "")
    .toLowerCase()
  if (!key || !accountAvatars) return undefined
  return Object.prototype.hasOwnProperty.call(
    accountAvatars,
    `${source}:${key}`,
  )
    ? accountAvatars[`${source}:${key}`]
    : undefined
}

/** A handle's first letter or digit, past "@" and leading underscores. */
export function handleInitial(handle: string | null | undefined) {
  const bare = String(handle || "").replace(/^@/u, "")
  return bare.match(/[\p{L}\p{N}]/u)?.[0] || bare.charAt(0) || "X"
}

/**
 * An account's portrait, or its initial on the sunken surface when there is
 * no image or the image fails to load. Keyed by its URL at the call site, so
 * a new image gets another try.
 */
export function AccountAvatar({
  url,
  handle,
  className,
  initial = true,
}: {
  url: string | null
  handle: string | null | undefined
  className?: string
  /** Whether a missing image leaves the initial or nothing at all. */
  initial?: boolean
}) {
  const [failed, setFailed] = useState(false)
  if (url && !failed)
    return (
      <img
        className={className}
        src={url}
        alt=""
        loading="lazy"
        onError={() => setFailed(true)}
      />
    )
  return initial ? (
    <span className="post-note-initial" aria-hidden="true">
      {handleInitial(handle)}
    </span>
  ) : null
}

// A post shows four images; the last tile counts the rest ("+N").
const MEDIA_TILES = 4
// A lone image keeps its own shape between these bounds; past them it sits
// whole on a blurred copy of itself.
const LONE_WIDEST = 2
const LONE_TALLEST_BOARD = 1
const LONE_TALLEST_FULL = 3 / 4

/** A lone image's frame, or null when its size is unknown. */
export function loneImageFrame(
  item: Pick<MediaItem, "width" | "height">,
  tallest: number,
): { ratio: number; letterboxed: boolean } | null {
  if (!item.width || !item.height || item.width <= 0 || item.height <= 0)
    return null
  const natural = item.width / item.height
  const ratio = Math.min(LONE_WIDEST, Math.max(tallest, natural))
  return { ratio, letterboxed: Math.abs(ratio - natural) / natural > 0.02 }
}

/**
 * A post's or a full quote's images: a lone image in its own shape, two to
 * four in one frame, and "+N" on the fourth for the rest. A photo opens the
 * viewer, which reaches every image; a video's or GIF's still plays on X
 * until its file is cached, then in the viewer.
 */
function MediaGrid({
  media,
  href,
  full,
  sizes,
  openLabel,
  onOpenMedia,
  t,
}: {
  /** The set with its videos linked (see linkedMedia). */
  media: MediaItem[]
  /**
   * The page a video or GIF without a cached file plays on; null opens its
   * still in the viewer.
   */
  href: string | null
  /** The archive and the full post allow a taller lone image. */
  full: boolean
  sizes: string
  /** The opener's accessible name before its number ("Open image 2"). */
  openLabel: string
  onOpenMedia: (media: MediaItem[], index: number) => void
  t: Translator
}) {
  if (!media.length) return null
  const ready = media.filter((item) => item.url)
  const shown = media.slice(0, MEDIA_TILES)
  const hidden = media.length - shown.length
  const lone =
    shown.length === 1 && shown[0].url
      ? loneImageFrame(shown[0], full ? LONE_TALLEST_FULL : LONE_TALLEST_BOARD)
      : null
  return (
    <div
      className={`post-note-media count-${shown.length}${lone ? " is-fitted" : ""}${lone?.letterboxed ? " is-letterboxed" : ""}`}
      style={
        lone ? ({ "--media-ratio": lone.ratio } as CSSProperties) : undefined
      }
    >
      {shown.map((item, index) => {
        if (!item.url)
          return (
            <span key={item.id || index} className="post-note-missing">
              <ImageOff aria-hidden="true" />
              <span>{t("media.unavailable")}</span>
            </span>
          )
        const more = hidden > 0 && index === shown.length - 1
        const content = (
          <>
            {lone?.letterboxed ? (
              <img
                className="post-media-backdrop"
                src={item.url}
                srcSet={mediaSrcSet(item.url, item.width)}
                sizes={sizes}
                alt=""
                aria-hidden="true"
                loading="lazy"
              />
            ) : null}
            <img
              src={item.url}
              srcSet={mediaSrcSet(item.url, item.width)}
              sizes={sizes}
              width={item.width ?? undefined}
              height={item.height ?? undefined}
              alt={item.alt || ""}
              loading="lazy"
            />
            <MediaKindMark kind={item.kind} />
            {more ? (
              <span className="post-media-more" aria-hidden="true">
                +{hidden}
              </span>
            ) : null}
          </>
        )
        // The tile that counts the hidden images opens the viewer, which
        // reaches them, whatever it shows; so does a video with a cached file.
        return href && item.href && isPlayable(item) && !more ? (
          <ExternalLink
            className="media-opener is-playable"
            key={item.id || item.url}
            href={href}
            aria-label={`${playLabel(item, t)} ${index + 1}`}
          >
            {content}
          </ExternalLink>
        ) : (
          <button
            className="media-opener"
            type="button"
            key={item.id || item.url}
            onClick={() => onOpenMedia(ready, ready.indexOf(item))}
            aria-label={`${openLabel} ${index + 1}`}
          >
            {content}
          </button>
        )
      })}
    </div>
  )
}

/**
 * The status a post quotes, nested in the note: author, time, wording and
 * images. On the board a quote with wording shows one thumbnail beside it,
 * counting the rest; the full post shows them as a post's images. The card
 * follows the quoted post's link (its x.com page, or the forwarded dynamic's
 * Bilibili page), while its images and translation switch keep their own
 * actions. A quote of a tracked account's post shows that post's
 * translation. An X author shows a cached avatar beside the name; a forwarded
 * dynamic's author shows by name beside the bilibili mark, never by mid.
 */
function QuoteCard({
  quote,
  bilibili,
  avatarUrl,
  wording,
  absoluteTime,
  clamp,
  textRef,
  locale,
  now,
  t,
  onOpenMedia,
}: {
  quote: PostQuote
  /** The quote of a Bilibili forward. */
  bilibili: boolean
  /** The quoted author's cached avatar, if any. */
  avatarUrl: string | null
  /** The note keeps the quote's switch, shared by the board and the dialog. */
  wording: TranslatedTextState
  absoluteTime: boolean
  /** The board clamps the wording; the full post shows all of it. */
  clamp: boolean
  textRef?: RefObject<HTMLParagraphElement | null>
  locale: Locale
  now: number
  t: Translator
  onOpenMedia: (media: MediaItem[], index: number) => void
}) {
  if (quote.unavailable) {
    return (
      <ExternalLink className="post-quote is-unavailable" href={quote.url}>
        <MessageSquareOff aria-hidden="true" />
        <span>{t("feed.quoteUnavailable")}</span>
        <ArrowUpRight aria-hidden="true" />
      </ExternalLink>
    )
  }
  const media = linkedMedia(
    quote.media.filter((item) => item.url),
    quote.url,
  )
  const hasText = Boolean(quote.text) || hasWording(wording, quote.rich)
  const thumb = clamp && hasText && media.length > 0
  const name = bilibili
    ? quote.authorName || "bilibili"
    : quote.authorName || (quote.authorHandle ? `@${quote.authorHandle}` : "X")
  return (
    <div
      className={`post-quote link-card${clamp ? "" : " is-full"}${thumb ? " has-thumb" : ""}`}
      onClick={followCardLink}
    >
      <p className="post-quote-head">
        {bilibili ? (
          <BilibiliLogo className="post-quote-mark" aria-hidden="true" />
        ) : avatarUrl ? (
          <AccountAvatar
            key={avatarUrl}
            url={avatarUrl}
            handle={quote.authorHandle}
            className="post-quote-avatar"
            initial={false}
          />
        ) : null}
        <ExternalLink
          className="card-link post-quote-name"
          href={quote.url}
          aria-label={t(
            bilibili ? "feed.openQuoteBilibili" : "feed.openQuote",
            {
              name,
            },
          )}
        >
          {name}
        </ExternalLink>
        {!bilibili && quote.authorName && quote.authorHandle ? (
          <span className="post-quote-handle">@{quote.authorHandle}</span>
        ) : null}
        {quote.publishedAt ? (
          <>
            <span aria-hidden="true">·</span>
            <time
              dateTime={quote.publishedAt}
              title={`${formatJapanDay(quote.publishedAt, locale)} ${formatJapanTime(quote.publishedAt)} ${t("common.timezoneShort")}`}
            >
              {absoluteTime
                ? formatStamp(quote.publishedAt)
                : formatRelative(quote.publishedAt, locale, now)}
            </time>
          </>
        ) : null}
        <TranslationToggle state={wording} t={t} />
      </p>
      {hasText ? (
        <p
          ref={textRef}
          className={`post-quote-text${clamp ? " is-clamped" : ""}`}
          lang={wording.lang}
        >
          <PostWording wording={wording} rich={quote.rich} />
        </p>
      ) : null}
      {thumb ? (
        <QuoteThumb media={media} t={t} onOpenMedia={onOpenMedia} />
      ) : (
        <MediaGrid
          media={media}
          href={quote.url}
          full={false}
          sizes={POST_MEDIA_SIZES}
          openLabel={t("feed.openQuoteMedia")}
          onOpenMedia={onOpenMedia}
          t={t}
        />
      )}
    </div>
  )
}

/**
 * A board quote's first image beside its wording; "+N" counts the rest,
 * which the viewer reaches. A lone video or GIF without a cached file plays
 * on X.
 */
function QuoteThumb({
  media,
  t,
  onOpenMedia,
}: {
  media: MediaItem[]
  t: Translator
  onOpenMedia: (media: MediaItem[], index: number) => void
}) {
  const [item] = media
  const rest = media.length - 1
  const content = (
    <>
      <img
        src={item.url || undefined}
        srcSet={mediaSrcSet(item.url, item.width)}
        sizes="96px"
        alt={item.alt || ""}
        loading="lazy"
      />
      <MediaKindMark kind={item.kind} />
      {rest > 0 ? (
        <span className="post-quote-count" aria-hidden="true">
          +{rest}
        </span>
      ) : null}
    </>
  )
  return (
    <div className="post-quote-media is-thumb">
      {item.href && isPlayable(item) && !rest ? (
        <ExternalLink
          className="media-opener is-playable"
          href={item.href}
          aria-label={`${playLabel(item, t)} 1`}
        >
          {content}
        </ExternalLink>
      ) : (
        <button
          className="media-opener"
          type="button"
          onClick={() => onOpenMedia(media, 0)}
          aria-label={`${t("feed.openQuoteMedia")} 1`}
        >
          {content}
        </button>
      )}
    </div>
  )
}

/** The reposting accounts as one list in the locale's form ("@a and @b"). */
export function repostingAccounts(accounts: string[], locale: Locale) {
  const handles = accounts.map((account) => `@${account.replace(/^@/u, "")}`)
  return new Intl.ListFormat(locale, { type: "conjunction" }).format(handles)
}

/**
 * A post's avatar: the account's cached image, none when the operator hid it,
 * or else the site portrait for an own post and none for a promoted one.
 */
function postAvatar(
  post: Post,
  accountAvatars: AccountAvatars | undefined,
  fallbackAvatarUrl: string | null,
): string | null {
  const entry = accountAvatar(post.source, post.accountHandle, accountAvatars)
  if (entry !== undefined) return entry
  return post.promoted ? null : fallbackAvatarUrl
}

export function PostNote({
  post,
  avatarUrl,
  accountAvatars,
  absoluteTime = false,
  clamp = true,
  locale,
  now,
  t,
  onOpenMedia,
}: {
  post: Post
  avatarUrl: string | null
  accountAvatars?: Record<string, string | null>
  /**
   * Archives show the Japan date and time ("10.24 21:00") rather than "3 days
   * ago"; "clock" shows only the time, under a day heading, while a quoted
   * post keeps its date.
   */
  absoluteTime?: boolean | "clock"
  /** The board shows six lines and opens long posts in a dialog. */
  clamp?: boolean
  locale: Locale
  now: number
  t: Translator
  onOpenMedia: (media: MediaItem[], index: number) => void
}) {
  const bilibili = isBilibiliPost(post)
  // A post X no longer has has no page to link: its head is marked instead
  // and its videos and GIFs open in the viewer.
  const postHref = !bilibili && post.deletedOnX ? null : post.url
  const media = linkedMedia(postMedia(post), postHref)
  const wording = useTranslatedText(
    post.text,
    post.translations,
    post.sourceLanguage,
  )
  const quoteWording = useTranslatedText(
    post.quote?.text || "",
    post.quote?.translations,
    post.quote?.sourceLanguage,
  )
  const textRef = useRef<HTMLParagraphElement>(null)
  const quoteRef = useRef<HTMLParagraphElement>(null)
  const [overflows, setOverflows] = useState(false)
  const [textClipped, setTextClipped] = useState(false)
  const [reading, setReading] = useState(false)
  // "Read more" appears only while the clamp hides some of the post's or
  // the quote's wording; the translation switch moves beside it while the
  // clamp hides the end of the post's own wording.
  useLayoutEffect(() => {
    const elements = [textRef.current, quoteRef.current].filter(
      (element): element is HTMLParagraphElement => Boolean(element),
    )
    if (!elements.length || !clamp) return
    const clipped = (element: HTMLParagraphElement | null) =>
      Boolean(element && element.scrollHeight > element.clientHeight + 1)
    const check = () => {
      setOverflows(elements.some(clipped))
      setTextClipped(clipped(textRef.current))
    }
    check()
    const observer = new ResizeObserver(check)
    for (const element of elements) observer.observe(element)
    return () => observer.disconnect()
  }, [clamp, wording.text, quoteWording.text])
  const quoteAvatar = bilibili
    ? null
    : accountAvatar("x", post.quote?.authorHandle, accountAvatars) || null
  const quote = (full: boolean) =>
    post.quote ? (
      <QuoteCard
        quote={post.quote}
        bilibili={bilibili}
        avatarUrl={quoteAvatar}
        wording={quoteWording}
        absoluteTime={Boolean(absoluteTime)}
        clamp={clamp && !full}
        textRef={full ? undefined : quoteRef}
        locale={locale}
        now={now}
        t={t}
        onOpenMedia={onOpenMedia}
      />
    ) : null

  const originalLabel = t(
    bilibili ? "feed.originalPostBilibili" : "feed.originalPost",
  )
  const engagement = bilibili ? null : (
    <Engagement post={post} locale={locale} t={t} />
  )
  const reposted = post.repostedBy?.length ? (
    <p className="post-note-reposted">
      <Repeat2 aria-hidden="true" />
      {t("feed.repostedBy", {
        accounts: repostingAccounts(post.repostedBy, locale),
      })}
    </p>
  ) : null
  const portrait = postAvatar(post, accountAvatars, avatarUrl)
  const head = (close?: ReactNode) => (
    <header className="post-note-head">
      <AccountAvatar
        key={portrait || ""}
        url={portrait}
        handle={bilibili ? "bilibili" : post.accountHandle}
      />
      {bilibili ? (
        <ExternalLink
          className="post-note-handle is-source"
          href={post.accountUrl || post.url}
        >
          <BilibiliLogo aria-hidden="true" />
          bilibili
        </ExternalLink>
      ) : post.accountHandle ? (
        <ExternalLink
          className="post-note-handle"
          href={post.accountUrl || `https://x.com/${post.accountHandle}`}
        >
          @{post.accountHandle}
        </ExternalLink>
      ) : (
        <span className="post-note-handle">X</span>
      )}
      <time
        dateTime={post.publishedAt}
        title={`${formatJapanDay(post.publishedAt, locale)} ${formatJapanTime(post.publishedAt)} ${t("common.timezoneShort")}`}
      >
        {absoluteTime === "clock"
          ? formatJapanTime(post.publishedAt)
          : absoluteTime
            ? formatStamp(post.publishedAt)
            : formatRelative(post.publishedAt, locale, now)}
      </time>
      <PostOpenLink href={postHref} label={originalLabel} t={t} />
      {close}
    </header>
  )
  const mediaGrid = (full: boolean) => (
    <MediaGrid
      media={media}
      href={postHref}
      full={full}
      sizes={POST_MEDIA_SIZES}
      openLabel={t("feed.openMedia")}
      onOpenMedia={onOpenMedia}
      t={t}
    />
  )

  return (
    <article className="post-note">
      {reposted}
      {head()}
      {hasWording(wording, post.rich) ? (
        <p
          ref={textRef}
          className={`post-note-text${clamp ? " is-clamped" : ""}`}
          lang={wording.lang}
        >
          <PostWording wording={wording} rich={post.rich} />
          <TranslationToggle
            state={wording}
            t={t}
            className={clamp && textClipped ? "is-clipped" : undefined}
          />
        </p>
      ) : null}
      {clamp && overflows ? (
        <div className="post-note-more">
          <button
            type="button"
            className="post-note-expand"
            aria-haspopup="dialog"
            onClick={() => setReading(true)}
          >
            {t("feed.readMore")}
          </button>
          {textClipped ? <TranslationToggle state={wording} t={t} /> : null}
        </div>
      ) : null}
      {mediaGrid(!clamp)}
      {quote(false)}
      {engagement}
      {reading ? (
        <SheetDialog
          label={t("feed.fullPost")}
          onClose={() => setReading(false)}
        >
          <article className="post-note is-full">
            {reposted}
            {head(
              <button
                type="button"
                className="round-button sheet-dialog-close"
                onClick={() => setReading(false)}
                aria-label={t("common.close")}
                title={t("common.close")}
              >
                <X aria-hidden="true" />
              </button>,
            )}
            {hasWording(wording, post.rich) ? (
              <p className="post-note-text" lang={wording.lang}>
                <PostWording wording={wording} rich={post.rich} />
                <TranslationToggle state={wording} t={t} />
              </p>
            ) : null}
            {mediaGrid(true)}
            {quote(true)}
            {engagement}
          </article>
        </SheetDialog>
      ) : null}
    </article>
  )
}

export function PostWall({
  posts,
  latestPost,
  accounts,
  bilibiliAccounts = [],
  avatarUrl,
  accountAvatars,
  windowDays,
  isLoading,
  locale,
  now,
  t,
  onOpenMedia,
  archiveHref,
}: {
  posts: Post[]
  latestPost: Post | null
  accounts: string[]
  /** The mids of stored Bilibili posts, filtered as one more account. */
  bilibiliAccounts?: string[]
  avatarUrl: string | null
  accountAvatars?: Record<string, string | null>
  windowDays: number
  isLoading: boolean
  locale: Locale
  now: number
  t: Translator
  onOpenMedia: (media: MediaItem[], index: number) => void
  /** The post archive page's address for the wall's chosen account. */
  archiveHref: (account: string | null) => string
}) {
  const [account, setAccount] = useState<string | null>(null)
  const visible = useMemo(
    () =>
      account
        ? posts.filter(
            (post) =>
              String(post.accountHandle || "").toLowerCase() ===
              account.toLowerCase(),
          )
        : posts,
    [account, posts],
  )
  const { setWall, candidates, packing } = usePostWallLayout(visible)
  const filters = postAccounts(accounts, bilibiliAccounts)

  return (
    <section className="section posts" id="feed" aria-labelledby="posts-title">
      <SectionTitle id="posts-title" title={t("feed.title")}>
        {filters.length > 1 ? (
          <div className="segmented" role="group" aria-label={t("feed.filter")}>
            <button
              type="button"
              aria-pressed={!account}
              onClick={() => setAccount(null)}
            >
              {t("common.all")}
            </button>
            {filters.map((item) => (
              <button
                type="button"
                key={item.handle}
                aria-pressed={account === item.handle}
                onClick={() => setAccount(item.handle)}
              >
                <PostAccountLabel account={item} />
              </button>
            ))}
          </div>
        ) : null}
        <a
          className="pill-button is-collapsible"
          href={archiveHref(account)}
          aria-label={t("feed.archive")}
          title={t("feed.archive")}
        >
          <History aria-hidden="true" />
          <span className="pill-label">{t("feed.archive")}</span>
        </a>
      </SectionTitle>

      {isLoading ? (
        <Placeholder lines={5} />
      ) : visible.length ? (
        <div
          className={`post-wall${packing ? " is-packed" : ""}`}
          ref={setWall}
        >
          {candidates.map((post, index) => {
            const place = packing?.places[index]
            const spare = Boolean(packing && !place)
            return (
              <div
                key={post.id}
                className={`post-wall-cell${spare ? " is-spare" : ""}`}
                style={
                  place
                    ? {
                        gridColumn: place.column + 1,
                        gridRow: `${place.top + 1} / span ${Math.max(1, place.height)}`,
                      }
                    : undefined
                }
                aria-hidden={spare || undefined}
                inert={spare}
              >
                <PostNote
                  post={post}
                  avatarUrl={avatarUrl}
                  accountAvatars={accountAvatars}
                  locale={locale}
                  now={now}
                  t={t}
                  onOpenMedia={onOpenMedia}
                />
              </div>
            )
          })}
        </div>
      ) : (
        <div className="post-empty">
          <EmptyNote title={t("feed.empty", { days: windowDays })} />
          {latestPost && !account ? (
            <div className="post-last">
              <p className="kicker">{t("feed.lastSeen")}</p>
              <PostNote
                post={latestPost}
                avatarUrl={avatarUrl}
                accountAvatars={accountAvatars}
                locale={locale}
                now={now}
                t={t}
                onOpenMedia={onOpenMedia}
              />
            </div>
          ) : null}
        </div>
      )}
    </section>
  )
}

/**
 * The cards the post timeline shows while its posts load: their text lines
 * and whether a picture follows, varied so they read as posts of different
 * lengths.
 */
export const ARCHIVE_SKELETON = [
  { lines: 3, media: true },
  { lines: 2, media: false },
  { lines: 4, media: false },
  { lines: 2, media: false },
  { lines: 3, media: true },
  { lines: 5, media: false },
  { lines: 3, media: false },
  { lines: 2, media: true },
  { lines: 4, media: false },
]

/** One stand-in card: a name line, text lines and maybe a picture. */
export function PostSkeleton({
  lines,
  media,
}: {
  lines: number
  media: boolean
}) {
  return (
    <div className="post-note is-skeleton" aria-hidden="true">
      <div className="placeholder">
        <span style={{ width: "38%" }} />
        {Array.from({ length: lines }, (_, index) => (
          <span
            key={index}
            style={{ width: index === lines - 1 ? "56%" : "92%" }}
          />
        ))}
      </div>
      {media ? <span className="post-skeleton-media" /> : null}
    </div>
  )
}
