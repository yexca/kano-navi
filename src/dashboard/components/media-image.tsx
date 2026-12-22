import type { MediaItem, Translator } from "@/types"
import { ImageOff } from "lucide-react"

import { FallbackImage, useImageFailure } from "@/components/fallback-image"
import { mediaSrcSet } from "@/lib/media"

/**
 * The unavailable state of an image without a ready or loadable file. It
 * fills its frame, so the layout keeps its size.
 */
export function MissingMedia({
  alt,
  compact = false,
  t,
}: {
  /** The image's own name, where nothing around it is labelled. */
  alt?: string | null
  /** A small square shows the mark alone. */
  compact?: boolean
  t: Translator
}) {
  return (
    <span
      className="media-missing"
      role={alt ? "img" : undefined}
      aria-label={alt || undefined}
    >
      <ImageOff aria-hidden="true" />
      {compact ? null : <span>{t("media.unavailable")}</span>}
    </span>
  )
}

/** A ticket's or the latest video's cover, or the gingham without one. */
export function TicketImage({
  url,
  sizes,
  lazy = false,
}: {
  url: string | null | undefined
  sizes: string
  lazy?: boolean
}) {
  return (
    <FallbackImage
      src={url}
      srcSet={mediaSrcSet(url)}
      sizes={sizes}
      alt=""
      loading={lazy ? "lazy" : undefined}
      fallback={<span className="ticket-art-fallback" />}
    />
  )
}

/**
 * An image inside its labelled opener: whole on a blurred copy of itself when
 * letterboxed, or the unavailable state when it fails to load.
 */
export function MediaImage({
  item,
  alt = item.alt,
  sizes,
  letterboxed = false,
  compact = false,
  t,
}: {
  item: Pick<MediaItem, "url" | "alt" | "width" | "height">
  alt?: string
  sizes: string
  letterboxed?: boolean
  compact?: boolean
  t: Translator
}) {
  const { failed, onError } = useImageFailure(item.url)
  if (!item.url || failed) return <MissingMedia compact={compact} t={t} />
  const source = {
    src: item.url,
    srcSet: mediaSrcSet(item.url, item.width),
    sizes,
    loading: "lazy",
    onError,
  } as const
  return (
    <>
      {letterboxed ? (
        <img
          {...source}
          className="post-media-backdrop"
          alt=""
          aria-hidden="true"
        />
      ) : null}
      <img
        {...source}
        width={item.width ?? undefined}
        height={item.height ?? undefined}
        alt={alt || ""}
      />
    </>
  )
}
