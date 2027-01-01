// Packaged upload covers: an image of one of the upload's own videos that the
// collection found and checked (an official large image where the platform
// keeps only a small thumbnail, the archived thumbnail of a deleted video, or
// for a deleted niconico video without one, an image of a re-upload of it or
// the illustration the video showed),
// read from the optional uploads/upload_covers.csv and packaged into
// data/works/ like release covers.
import type { Upload, WorksMedia } from "../src/works/types.ts"

/**
 * The video a page of one of the platforms shows, or undefined for any other
 * page: a YouTube watch or Shorts page, a niconico watch page or a Bilibili
 * video page, over HTTPS.
 */
function videoOfPage(page: URL) {
  if (page.protocol !== "https:") return undefined
  switch (page.hostname) {
    case "www.youtube.com":
      return page.pathname === "/watch"
        ? (page.searchParams.get("v") ?? undefined)
        : /^\/shorts\/([\w-]{11})\/?$/u.exec(page.pathname)?.[1]
    case "www.nicovideo.jp":
      return /^\/watch\/([a-z]{2}[0-9]+)\/?$/u.exec(page.pathname)?.[1]
    case "www.bilibili.com":
      return /^\/video\/(BV[0-9A-Za-z]{10})\/?$/u.exec(page.pathname)?.[1]
  }
  return undefined
}

/**
 * Third-party pages a deleted niconico video's cover may name: a re-upload
 * on Youku or Bilibili, or the illustration the video showed on e-shuushuu.
 */
const thirdPartyPages = [
  /^https:\/\/v\.youku\.com\/v_show\/id_[A-Za-z0-9]+={0,2}\.html$/u,
  /^https:\/\/www\.bilibili\.com\/video\/BV[0-9A-Za-z]{10}\/?$/u,
  /^https:\/\/e-shuushuu\.net\/image\/[0-9]+\/$/u,
]

/** The upload a video ID belongs to. */
function uploadOfVideo(uploaded: Upload[], video: string) {
  return uploaded.find((upload) =>
    [
      upload.niconico,
      upload.bilibili,
      ...upload.youtube,
      ...upload.youtubeMembers,
    ].includes(video),
  )
}

/**
 * Gives each upload named in the table (`video`, `file`, `source_page`; the
 * collection also keeps `image_url` and a `note`, which are not published)
 * its packaged cover. The file lies in uploads/covers/, the source page is
 * the page of one of the upload's own videos, and an upload has one cover.
 * A deleted niconico video may instead name a re-upload's page or an
 * illustration's page; its image is then a third-party copy.
 * `read` packages a file of the collection and returns its media.
 */
export async function attachUploadCovers(
  rows: Record<string, string>[],
  uploaded: Upload[],
  read: (relative: string) => Promise<WorksMedia>,
) {
  for (const row of rows) {
    const upload = row.video ? uploadOfVideo(uploaded, row.video) : undefined
    if (!upload)
      throw new Error(`An upload cover names no upload: ${row.video}`)
    if (upload.cover) throw new Error(`An upload has two covers: ${row.video}`)
    if (!/^covers\/[^/\\]+\.(?:jpe?g|png)$/u.test(row.file))
      throw new Error(`An upload cover lies outside covers/: ${row.file}`)
    let page: URL
    try {
      page = new URL(row.source_page)
    } catch {
      throw new Error(`An upload cover has no source page: ${row.video}`)
    }
    const own = videoOfPage(page) === row.video
    const thirdParty =
      !own &&
      row.video === upload.niconico &&
      Boolean(upload.gone?.includes("niconico")) &&
      thirdPartyPages.some((pattern) => pattern.test(page.href))
    if (!own && !thirdParty)
      throw new Error(
        `An upload cover's source is not its video's page: ${row.video}`,
      )
    const media = await read(`uploads/${row.file}`)
    upload.cover = {
      media: media.name,
      width: media.width,
      height: media.height,
      source: page.href,
      thirdParty,
    }
  }
}
