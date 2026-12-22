import type { ComponentProps, ReactNode } from "react"
import { useState } from "react"

/**
 * Whether the image at `url` failed to load, and the handler that records
 * it. Another URL in the same place gets a try of its own.
 */
export function useImageFailure(url: string | null | undefined) {
  const [state, setState] = useState({ url, failed: false })
  if (state.url !== url) setState({ url, failed: false })
  return {
    failed: state.url === url && state.failed,
    onError: () => setState({ url, failed: true }),
  }
}

/** An image that gives way to `fallback` when it is missing or fails to load. */
export function FallbackImage({
  src,
  alt,
  fallback = null,
  ...image
}: Omit<ComponentProps<"img">, "src" | "alt" | "onError"> & {
  src: string | null | undefined
  alt: string
  fallback?: ReactNode
}) {
  const { failed, onError } = useImageFailure(src)
  return src && !failed ? (
    <img {...image} src={src} alt={alt} onError={onError} />
  ) : (
    fallback
  )
}
