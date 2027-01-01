// Deleted uploads: the platforms whose video the collection found deleted,
// read from the optional gone column of uploads/works.csv, and from its
// archive column the Wayback copy of a deleted niconico watch page or TmBox
// track page.
import type { Upload, UploadPlatform } from "../src/works/types.ts"

/** The platforms a gone list may name, in the order it is written. */
const platforms: UploadPlatform[] = ["niconico", "tmbox", "youtube", "bilibili"]

/** Whether the upload has a video on the platform. */
const hasVideo: Record<UploadPlatform, (upload: Upload) => boolean> = {
  niconico: (upload) => Boolean(upload.niconico),
  tmbox: (upload) => Boolean(upload.tmbox),
  youtube: (upload) => upload.youtube.length + upload.youtubeMembers.length > 0,
  bilibili: (upload) => Boolean(upload.bilibili),
}

/**
 * The uploads the page lists, and the date and song of each one left out: an
 * upload with no video or track on any site, deleted or not, such as a
 * fan-club video, gives a reader nothing to open.
 */
export function splitUploads(items: Upload[]) {
  const listed = (upload: Upload) =>
    platforms.some((platform) => hasVideo[platform](upload))
  return {
    uploaded: items.filter(listed),
    closed: items
      .filter((upload) => !listed(upload))
      .map((upload) => `${upload.date} ${upload.song}`),
  }
}

/**
 * Wayback captures of the pages an archive may copy, by 14-digit timestamp.
 * The Wayback Machine writes some early captures with HTTP's own port, `:80`.
 */
const archivedPages = {
  niconico:
    /^https:\/\/web\.archive\.org\/web\/[0-9]{14}\/https?:\/\/(?:www\.)?nicovideo\.jp(?::80)?\/watch\/([a-z]{2}[0-9]+)$/u,
  tmbox:
    /^https:\/\/web\.archive\.org\/web\/[0-9]{14}\/https?:\/\/(?:www\.)?tmbox\.net(?::80)?\/pl\/([0-9]+)$/u,
} as const

/**
 * Gives the upload its deleted platforms (`gone`, semicolon-separated, every
 * one a platform the upload has a video on; youtube covers its members-only
 * videos too) and the Wayback copy of its deleted niconico video's watch
 * page or TmBox track's page (`archive`, only with that platform gone).
 * Anything else stops packaging.
 */
export function markGone(
  upload: Upload,
  row: { gone?: string; archive?: string },
) {
  const named = (row.gone ?? "")
    .split(";")
    .map((item) => item.trim())
    .filter(Boolean)
  for (const platform of named) {
    if (!platforms.includes(platform as UploadPlatform))
      throw new Error(`Unknown deleted platform: ${upload.song} ${platform}`)
    if (!hasVideo[platform as UploadPlatform](upload))
      throw new Error(
        `A deleted platform has no video: ${upload.song} ${platform}`,
      )
  }
  if (new Set(named).size !== named.length)
    throw new Error(`A deleted platform is named twice: ${upload.song}`)
  const gone = platforms.filter((platform) => named.includes(platform))
  const archive = (row.archive ?? "").trim()
  if (gone.length) upload.gone = gone
  if (!archive) return
  const site = (["niconico", "tmbox"] as const).find((platform) =>
    archivedPages[platform].test(archive),
  )
  if (!site || archivedPages[site].exec(archive)?.[1] !== upload[site])
    throw new Error(
      `An archive is not a Wayback copy of the upload's niconico or TmBox page: ${upload.song}`,
    )
  if (!gone.includes(site))
    throw new Error(`An archive needs a deleted ${site} video: ${upload.song}`)
  upload.archives = { [site]: archive }
}
