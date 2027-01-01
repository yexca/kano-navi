import assert from "node:assert/strict"
import test from "node:test"

import { attachUploadCovers } from "../scripts/works-upload-covers.ts"
import type { Upload, WorksMedia } from "../src/works/types.ts"

const media: WorksMedia = {
  name: "0123456789ab.jpg",
  mimeType: "image/jpeg",
  byteSize: 10,
  sha256: "0123456789ab".padEnd(64, "0"),
  width: 1280,
  height: 720,
}

function uploads() {
  return [
    {
      niconico: "sm9",
      youtube: ["aaaaaaaaaaa"],
      youtubeMembers: [],
      bilibili: "BV1xx411c7mD",
    },
  ] as unknown as Upload[]
}

test("an upload takes the packaged cover of one of its own videos", async () => {
  const uploaded = uploads()
  const read: string[] = []
  await attachUploadCovers(
    [
      {
        video: "BV1xx411c7mD",
        file: "covers/a.jpg",
        source_page: "https://www.bilibili.com/video/BV1xx411c7mD",
        note: "not published",
      },
    ],
    uploaded,
    async (relative) => {
      read.push(relative)
      return media
    },
  )
  assert.deepEqual(read, ["uploads/covers/a.jpg"])
  assert.deepEqual(uploaded[0].cover, {
    media: media.name,
    width: 1280,
    height: 720,
    source: "https://www.bilibili.com/video/BV1xx411c7mD",
    thirdParty: false,
  })
})

test("a YouTube watch or Shorts page is its video's page", async () => {
  for (const page of [
    "https://www.youtube.com/watch?v=aaaaaaaaaaa",
    "https://www.youtube.com/shorts/aaaaaaaaaaa",
  ]) {
    const uploaded = uploads()
    await attachUploadCovers(
      [{ video: "aaaaaaaaaaa", file: "covers/a.jpg", source_page: page }],
      uploaded,
      async () => media,
    )
    assert.equal(uploaded[0].cover?.source, page)
  }
})

test("an upload cover must name its upload, its folder and its video's page", async () => {
  const row = {
    video: "sm9",
    file: "covers/a.jpg",
    source_page: "https://www.nicovideo.jp/watch/sm9",
  }
  const read = async () => media
  const attach = (changes: Record<string, string>, uploaded = uploads()) =>
    attachUploadCovers([{ ...row, ...changes }], uploaded, read)
  await assert.rejects(attach({ video: "sm10" }), /names no upload: sm10/u)
  await assert.rejects(attach({ file: "../a.jpg" }), /outside covers/u)
  await assert.rejects(attach({ file: "covers/a.gif" }), /outside covers/u)
  for (const page of [
    "http://www.nicovideo.jp/watch/sm9",
    "https://example.com/watch/sm9",
    "https://www.nicovideo.jp/watch/sm8",
    // The ID must be the page's own video, not part of another one's.
    "https://www.nicovideo.jp/watch/sm90",
    "https://www.nicovideo.jp/watch/sm8?from=sm9",
    "https://www.youtube.com/results?search_query=sm9",
    "not a page",
  ])
    await assert.rejects(attach({ source_page: page }), /source/u, page)
  await assert.rejects(
    attachUploadCovers(
      [row, { ...row, file: "covers/b.jpg" }],
      uploads(),
      read,
    ),
    /two covers: sm9/u,
  )
})

test("a deleted niconico video may take a re-upload's image or its illustration as a third-party cover", async () => {
  const row = (source_page: string) => ({
    video: "sm9",
    file: "covers/a.jpg",
    source_page,
  })
  const youku = "https://v.youku.com/v_show/id_XMTAbCdEf12.html"
  const reupload = "https://www.bilibili.com/video/BV1yy411c7mD"
  const illustration = "https://e-shuushuu.net/image/315389/"
  for (const page of [youku, reupload, illustration]) {
    const [upload] = uploads()
    upload.gone = ["niconico"]
    await attachUploadCovers([row(page)], [upload], async () => media)
    assert.equal(upload.cover?.source, page)
    assert.equal(upload.cover?.thirdParty, true)
  }

  // A live niconico video, another platform's ID or another site is refused.
  await assert.rejects(
    attachUploadCovers([row(youku)], uploads(), async () => media),
  )
  const [other] = uploads()
  other.gone = ["niconico", "bilibili"]
  await assert.rejects(
    attachUploadCovers(
      [{ ...row(youku), video: "BV1xx411c7mD" }],
      [other],
      async () => media,
    ),
  )
  for (const page of [
    "https://v.youku.com/v_show/id_XMTAbCdEf12.html?spm=1",
    "https://example.com/v_show/id_XMTAbCdEf12.html",
    "https://example.invalid/video/sm9",
    "https://e-shuushuu.net/images?id=315389",
  ]) {
    const [upload] = uploads()
    upload.gone = ["niconico"]
    await assert.rejects(
      attachUploadCovers([row(page)], [upload], async () => media),
      page,
    )
  }
})
