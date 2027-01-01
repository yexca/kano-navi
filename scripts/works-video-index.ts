// The index of upload videos the server embeds (backend/internal/works):
// each upload's videos in cover order, with the packaged covers of deleted
// niconico videos, and the name of an upload's packaged cover in data/works/,
// which the page shows first, so the server's cover step leaves the upload
// alone while that file is installed.
import type { Upload, WorksVideoRef } from "../src/works/types.ts"

/**
 * An upload's videos in the order the page and the cover step try them. A
 * niconico video carries its packaged cover, if the collection has one.
 */
export function uploadVideoRefs(
  upload: Upload,
  covers: ReadonlyMap<string, string> = new Map(),
): WorksVideoRef[] {
  const cover = upload.niconico ? covers.get(upload.niconico) : undefined
  return [
    ...upload.youtube.map((id) => ({ platform: "youtube" as const, id })),
    ...upload.youtubeMembers.map((id) => ({
      platform: "youtube" as const,
      id,
      members: true,
    })),
    ...(upload.niconico
      ? [
          {
            platform: "niconico" as const,
            id: upload.niconico,
            ...(cover ? { cover } : {}),
          },
        ]
      : []),
    ...(upload.bilibili
      ? [{ platform: "bilibili" as const, id: upload.bilibili }]
      : []),
  ]
}

export function worksVideoIndex(
  uploads: Upload[],
  updatedAt: string,
  covers: ReadonlyMap<string, string> = new Map(),
) {
  return {
    updatedAt,
    uploads: uploads.map((upload) => ({
      id: upload.id,
      date: upload.date,
      ...(upload.cover ? { packaged: upload.cover.media } : {}),
      videos: uploadVideoRefs(upload, covers),
    })),
  }
}

/** Whether a cover address is an HTTPS Bilibili cover file named by its hash. */
export function isBilibiliCover(raw: string) {
  let url: URL
  try {
    url = new URL(raw)
  } catch {
    return false
  }
  return (
    url.protocol === "https:" &&
    !url.username &&
    !url.password &&
    !url.port &&
    !url.search &&
    !url.hash &&
    /^i[0-9]\.hdslb\.com$/u.test(url.hostname) &&
    /^\/bfs\/archive\/[0-9a-f]{40}\.(?:jpg|png)$/u.test(url.pathname)
  )
}

/**
 * The covers of `uploads/nico_covers.csv` (`niconico`, `cover_url`; the
 * collection also keeps the re-upload it came from and a note, which are not
 * published), by niconico ID. Each video must be one of the uploads.
 */
export function nicoCoversOf(
  rows: Record<string, string>[],
  uploaded: Upload[],
) {
  const covers = new Map<string, string>()
  const known = new Set(uploaded.map((upload) => upload.niconico))
  for (const row of rows) {
    const id = row.niconico
    if (!id || !known.has(id))
      throw new Error(`A niconico cover names no upload: ${id}`)
    if (!isBilibiliCover(row.cover_url))
      throw new Error(`A niconico cover is not a Bilibili cover file: ${id}`)
    if (covers.has(id)) throw new Error(`A niconico cover is repeated: ${id}`)
    covers.set(id, row.cover_url)
  }
  return covers
}
