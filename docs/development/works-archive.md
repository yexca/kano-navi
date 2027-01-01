# Works Collection Maintenance

The [Works](../user/works.md) page lists Kano's discography in three
sections: her own releases (solo and unit works), the works by other artists
she sang, wrote lyrics for or guested on, and her video-site uploads. The
records and cover images come from the maintainer's `kano_official`
reference collection. This page covers where that content lives, how it is
packaged, and how an instance gets its covers.

## Content and Media

- `src/works/personal.json` lists the personal works: Japan release date,
  title, format code (`album`, `single`, `ep` or `doujin`), whether it
  was released digitally, whether every edition was cancelled, the unit name
  for a unit work, label, catalog numbers, covers, the disc photo for the
  shelf and the cutout when the collection has them, the tracklist every
  edition shares (with disc names and tie-in notes such as the anime a song
  opens), the photos of the discs every edition shares, the editions, and the
  store bonuses for any edition.
- Each edition (such as a limited and a standard edition) has its name, its
  own Japan date when it came out after the release, whether it was
  cancelled, catalog number, JAN, price, format, packaging, covers, what
  comes in the package with its images, the store bonuses given with it
  (store, item and images), its full tracklist and the photos of its discs.
  An edition's tracklist is
  its own discs plus the shared discs whose number it does not replace, so a
  DVD adds a disc and an edition with a different CD replaces disc 1. A
  release sold in one plain version has no editions.
- A personal track also carries the videos of the uploads of the same
  recording: an upload whose albums name the release (with or without a
  trailing year) and whose song matches the track title, ignoring width,
  case, spacing, quotes and heart marks, and then parenthetical asides.
- `src/works/participation.json` lists the participation works: role codes
  (`vocal`, `lyrics`, `composition`, `voice`, `guest`), form codes (such as
  `digital`, `bonus`, `drama`), the group Kano belongs to when that group
  released the work, label, event, catalog number, the page the record
  follows, its cover, and every track with whether Kano is on it and any
  database credit for her (`lyrics`, `composition`, `arrangement`,
  `animation`, `other`).
- `src/works/uploads.json` lists the uploads: date, song, original artist,
  kind code (`cover`, `original`, `mv`, `project`, `compilation`, `game`,
  `composition`), collaborators, the niconico, YouTube, YouTube
  members-only and bilibili video
  IDs, the bilibili title, the track number on TmBox (a closed
  audio-sharing site Kano posted to in 2012 and 2013), the albums that include the recording, for a
  compilation its songs, a packaged cover when the collection has one
  (see [Upload Covers](#upload-covers)), and the platforms whose video is
  deleted with the Wayback copy of a deleted niconico video's or TmBox
  track's page (see [Deleted Uploads](#deleted-uploads)). One recording posted to several
  sites is one record.
- `src/works/summary.json` holds the counts and the first and last years the
  page header shows before the longer sections load, and `updatedAt`, the
  Japan date the collection was checked through, which the header names
  under its caveat.
- `backend/internal/works/videos.json` is the server's copy of the upload
  list: `updatedAt` and each upload's ID, date and videos (`platform`
  `youtube`, `niconico` or `bilibili`, `id`, `members` for a
  members-only YouTube video, and `cover` for a deleted niconico video whose
  own thumbnail the collection found larger) in cover order: YouTube,
  YouTube members-only, niconico, then bilibili. TmBox tracks are not
  videos and stay out, so a TmBox-only upload lists none. The server embeds
  it to join the list with stored videos (see
  [Upload Covers](#upload-covers)).
- `backend/internal/works/catalog.json` and `upload-list.json` are the
  bodies of `GET /api/works` and `GET /api/works/upload-list`
  ([Public API](../architecture/public-api/journey.md)).
  `npm run works:export` writes them from the tables above with the page's
  own modules, rendering the phrase-coded wording in every language, and the
  server embeds them; `tests/works-api.test.ts` fails when they differ from
  the tables.
- `src/works/media-catalog.json` lists each cover and bonus image with its
  MIME type, size, SHA-256, width and height.
- `src/works/types.ts` holds the shapes. Titles and other names keep the
  collection's wording. Descriptive fields (image captions, edition names,
  formats, packaging, bonuses, store bonuses, store items, disc names,
  labels, catalog numbers, prices, track credits and notes) are `WorksText`:
  names as written between phrase codes for the generic words around them
  (see [Wording](#wording)). Prices write yen and yuan amounts with their
  signs. The interface translates only the codes.

Covers and bonus images are named by the first 12 hex
digits of the SHA-256 of their bytes plus `.jpg` or `.png`. The files (about 200 MiB) are ignored runtime data in
`data/works/`, too large for the repository and the image. The server reads
them through `GET /media/works/<name>`, which serves them like the LINE BLOG
archive media
([Immutable fixed files](../architecture/media-cache/layout-and-model.md#immutable-fixed-files),
[Resized copies](../architecture/media-cache/resized-copies.md)): the grids,
rows and the release sheet request smaller copies through `srcset`, and the
image viewer loads the original. A cover that is not on the server shows an
unavailable state; the page never loads it from the address it came from.

The page bundles the personal works with its own code. The participation and
upload sections each load their code and data the first time a visitor opens
them, and a failed load offers to try again.

## Provenance

Personal-work covers and bonus images carry the collection manifest's
caption, the page the file was taken from and whether the file is a third-party copy (a
store, database or collector file of the release's own artwork) or the
publisher's file. The manifest's evidence class decides that flag; the
singer's own circle shop (bambi-no on BOOTH) and the label's
`whv-amusic.com/kano/` pages count as the publisher.

A photo from a second-hand marketplace listing (メルカリ, Yahoo!オークション,
Yahoo!フリマ) names the marketplace but does not link to the seller's
listing; the collection keeps the listing as evidence.

A file from a person's own copy names them instead of a page. The manifest's
`credit_role` is `scan`, `photo` or `fan`, with `credit_name` and an optional
`credit_url` (the person's profile, shown as a link on the name). A credited
file publishes no source page: its record's page is evidence for the
collection, and a fan's file keeps the site it came from private. A scan or
photo needs a name, a link needs a name, and any other role stops packaging.

Participation covers are third-party files; those the
collection matched against a music service or database name it. Release
dates are the first release's Japan date; doujin releases use the Comic
Market date.

## Upload Covers

An upload can carry a packaged cover: an image of one of its own videos,
found and checked by the collection. It is an official large image where the
platform keeps only a small thumbnail, or, for a deleted video, its own
thumbnail as a web archive kept it. A deleted niconico video that no web
archive kept a thumbnail of may instead take the image of a re-upload of it
on Youku or Bilibili, or, for a video of a single illustration, that
illustration from an image board; that cover is marked as a third-party
file. The optional `uploads/upload_covers.csv` (`video`, `file`,
`source_page`; the collection also keeps the image's `image_url` and a
`note`, which are not published) names the video, the file in
`uploads/covers/` and the video's page. Packaging adds the file to the
covers in `data/works/` and gives the upload a `cover` (a Works image whose
source is that page). A row whose video is no upload's, whose file lies
elsewhere or is not a JPEG or PNG, whose page is neither that video's own
(an HTTPS YouTube watch or Shorts page, niconico watch page or Bilibili video
page whose video ID is exactly the row's) nor, for a deleted niconico video, a re-upload's
page (`https://v.youku.com/v_show/id_<id>.html` or
`https://www.bilibili.com/video/<BV id>`) or illustration's page
(`https://e-shuushuu.net/image/<number>/`), or a second cover for one upload
stops packaging. The page shows a packaged cover before anything the server
caches. Packaging also names the cover's file as the upload's `packaged` in
`videos.json`; while that file is in the instance's `data/works/`, the media
step neither looks up nor downloads anything for the upload and the console
counts it covered
([Works upload covers](../architecture/media-cache/packaged-media.md#works-upload-covers)).

Packaging publishes no other video thumbnails; each instance caches them. The
upload list is the packaged one whatever an instance stored, and the server
joins it with its own data by video ID on every read
(`GET /api/works/uploads`, see
[Public API](../architecture/public-api/works.md#works-uploads)). An upload's cover
is the first of its videos, in cover order, with a ready image: the stored
video's own thumbnail, else the image the media step downloaded for the list
([Works upload covers](../architecture/media-cache/packaged-media.md#works-upload-covers)).
A YouTube cover is the largest size YouTube has, up to 1280×720; a niconico
one is the `.L` size (360×270), or the plain 130×100 that older videos
have, and a larger niconico image comes only as a packaged cover.
Until one is ready, and for an upload whose every video is gone, the page
prints a sleeve with its title; an upload only on TmBox, which has no video,
shows as a jewel case with its title instead.

A deleted niconico video's thumbnail can live on as the cover of a
re-upload on Bilibili, at a larger size. The optional
`uploads/nico_covers.csv` (`niconico`, `cover_url`; the collection also
keeps the re-upload's `source` and a `note`, which are not published) names
that cover file once the collection has checked that it is the same image as
an archived copy of the niconico thumbnail. Packaging writes it as the
video's `cover` in `videos.json` and nowhere else, so the page never carries
the address. It must be an HTTPS file under `/bfs/archive/` on a numbered
`hdslb.com` image host (`i0` to `i9`), named by its 40-digit hash, and its
video one of the uploads; anything else stops packaging. A stored YouTube or bilibili video also adds
its current title, length and who can watch it. The join never writes a video row or
a merge; a stored bilibili upload whose merge disagrees with the list's
pairing is listed for the operator
([Admin API](../architecture/admin-api/videos.md)).

## Deleted Uploads

The optional `tmbox` column of `uploads/works.csv` is the upload's track
number on TmBox. The optional `gone` column lists, separated by
semicolons, the platforms (`niconico`, `tmbox`, `youtube`, `bilibili`) whose
video of the upload is deleted; `youtube` covers its members-only videos
too. The optional `archive` column is the Wayback copy of a deleted
niconico video's or TmBox track's page,
`https://web.archive.org/web/<14-digit timestamp>/` followed by that video's
own `nicovideo.jp/watch/<id>` or `tmbox.net/pl/<number>` page, whose host may
carry the `:80` some captures keep. Packaging
writes them as the upload's `tmbox`, `gone` and `archives.niconico` or
`archives.tmbox`. A track number that is not a number, an unknown platform,
one named twice or one the upload has no video on, an archive of another
page or without its platform in `gone`, stops packaging.

The page counts a video as deleted when the collection lists its platform in
`gone` or the server stored it as `removed`. A deleted video's site mark is
dimmed, and a deleted niconico video or TmBox track with an archive links to
its Wayback copy instead of its site. TmBox has closed, so a TmBox track
without an archive links to the web archive's 2013 copy of its page. An upload whose every video is deleted is marked
deleted and kept by the deleted filter; otherwise an upload whose stored
YouTube videos are all private or removed is marked as no longer watchable.

The console's Works page has a **Show deleted uploads** switch
(`works_show_deleted`, off by default; see
[Works settings](../architecture/admin-api/overview.md#works-settings)).
While it is off, the page leaves out the uploads whose every video is deleted,
from the list and its counts, and the deleted filter with them; one with a
video left stays. The packaged data, `GET /api/works/upload-list` and the
section tab's count keep every upload.

## Uploads After the Collection Date

The packaged list stops at `updatedAt`. The server lists the uploads posted
after it on each read of `GET /api/works/uploads` (as `recent`, see
[Public API](../architecture/public-api/works.md#works-uploads)) and stores no
list of its own. A stored video is listed when all of these hold:

1. its Japan date, `COALESCE(scheduled_at, published_at)` in Asia/Tokyo, is
   after `updatedAt`;
2. public readers list it (a YouTube video, or an unmerged Bilibili upload
   whose form is settled, see
   [Video merging](../architecture/data-model/videos.md#video-merging)), its shown
   availability is not `private` or `removed`, and it is no longer upcoming
   (a waiting premiere appears once it has aired);
3. it is not merged into another video (a merged Bilibili upload is its
   YouTube video's alternate);
4. its ID is not a video of `videos.json`, so a late re-upload of a listed
   work stays out;
5. the operator's Works decision (`videos.manual_work`) includes it, or,
   without a decision, its shown content tag is `song`, its form is
   `upload` or `premiere`, and it is not a Short.

The title inference asks about public Bilibili uploads as about YouTube
videos (see
[Video form and tags](../architecture/data-model/video-form.md#video-form-and-tags)),
so a Bilibili-only song upload can be listed without the operator.

The decision is the operator's override of rule 5. Include lists a song the
tag missed; exclude takes off a video tagged `song` that is not a work, such
as an album trailer or a crossfade. Neither overrides rules 1 to 4: a
decision on an earlier video stays stored and has no effect. The Works page
of the console lists the listed and excluded videos with their origin, and
the video editor sets the decision on any video
([Admin API](../architecture/admin-api/videos.md)); a change advances the
dashboard revision.

A release that moves `updatedAt` drops the earlier videos by rule 1, and
rule 4 drops those the new list names; nothing is cleaned up. Each read
scans the videos after `updatedAt` and returns the newest 48 listed ones
with the count of all, and the console reviews the newest 200; a list left
without a release for long therefore stays bounded, while the block names
how many it holds. Covers are the videos' cached thumbnails; no lookup or
download runs for them. The page shows the listed videos as their own block
above the packaged list, each marked as found automatically or added by
hand, outside the kind filters and the header's counts. The block shows two
rows of its grid (four rows of the phone list) until the reader opens the
rest. Works no source reads, such as a niconico-only
upload or one on another creator's channel, wait for the next collection
update.

## Store Listings

Where a release is streamed or sold as a download comes from the optional
`discography_stores.csv` (`date`, `release`, `edition`, `item`, `platform`,
`url`; the collection also keeps `checked_at` and `notes`, which are not
published). A row without an edition belongs to every edition; a row with
one belongs to that edition alone, such as a 先行配信 download. `item` names
a digital item beyond a release's or edition's main one, such as a TV-size
or instrumental single; an edition may show only one unnamed item between
its own rows and the release's. `platform` is one of `smart_link` (the
official page listing every store), `apple_music`, `spotify`,
`amazon_music`, `line_music`, `youtube_music`, `awa`, `itunes`, `mora`,
`recochoku`, `ototoy`, `qq_music`, `kugou` or `label_page`, the order the
page lists them in; `mora_hires` and `ototoy_hires` mark their store's
listing as also sold in high resolution. Each address must be HTTPS on its
platform's host with no query, fragment or credentials, except a YouTube
Music album playlist's `list`, so no referral or sharer's token is
published. Only listings whose label and rights line match the collection's
record belong in the table.

## Disc Photos and Cutouts

Disc photos come from the optional `discography_discs.csv` (`date`,
`release`, `edition`, `disc`, `image_file`), with each image in the
manifest. A row without an edition is a shared disc: every edition that keeps
that disc shows it, except a digital edition and an edition that replaces
the disc with its own tracks. A row with an edition is that edition's own
disc, such as a limited edition's DVD or a CD whose design differs. Packaging
stops at a row whose release, edition or disc does not exist. Disc photos
show beside their discs and leave the cover lists, unless a release has no
other image; then its disc is its cover.

A personal release's record on the shelf shows a photo of the real disc when
the collection has one: the file in an optional `disc_file` column of
`discography.csv`, else the first disc 1 photo (shared, then by edition),
else an image whose manifest caption is `盘面`. In a release's sheet, the
record is the chosen edition's disc 1 photo, and the sheet opens on the
edition with the most disc photos, the earlier one on a tie. A later edition
that holds every disc photo of the earlier pick plus more (a store set of
the limited edition with a bonus disc) bundles it and does not take over.
Without a disc photo, a record prints the
cover on a disc where no disc was pressed: a download or withdrawn edition,
and a release whose editions are all such, or a download sold in one
version. The optional `printed_disc` column of `discography.csv` asks for
the same with `封面` (any other value stops packaging). Other records are
drawn.

A figure cut out of a release's cover goes in `cutouts/<release title>.png`: a
PNG with an alpha channel, named by the release's exact title. The page
header shows the cutouts of the acoustic cover trilogy. A file in `cutouts/`
that names no personal release, or that is not a transparent PNG, stops
packaging.

## Published Fields

The collection's notes columns are the maintainer's checking record, so
packaging publishes none of them: no release, edition, participation or
upload notes and no participation track notes. The one fact it takes from an
edition note is a later edition date written as `YYYY-MM-DD 发售` alone. In the fields it does publish, packaging
removes the parentheticals that say where a fact was checked or where a
cover file came from (a database or shop name, "NAS" for the maintainer's
own discs, a file's size, the label's page or a marketplace shop for an
image, how two official pages disagree), and drops a
personal track note that only records an open question and a package line
that only says there is no bonus. A catalog number or event the collection
marks as doubtful is left blank, and an event keeps only its name. Packaging stops
when checking wording remains in a published field. Share links that carry a
sharer's token (Taobao `m.tb.cn`) are dropped from records. A participation
catalog number drops an aside in Chinese and keeps one on its format, such
as `（CD-R）`.

## Wording

The collection writes its records in Japanese with Simplified Chinese notes.
Packaging keeps every name as the collection writes it: people, quoted
titles, stores, platforms, labels, official edition names such as
`初回限定盤`, and bonus items such as `缶バッジ`. It turns the generic words
around them into phrase codes from `scripts/works-phrases.ts`: what an image
shows (`cover`, `disc`), bonus and store wording, formats and digital
editions, packaging, credit roles (`lyrics`, `music`) and track notes
(`coverSong`, `tvAnime`). A phrase may wrap a name or a number, such as
`boughtWith` and `setOf`. `src/works/works-phrases.ts` holds each code's
English, Japanese and Chinese wording, which the Works and Journey pages
share. Edition names the collection spells in Chinese, such as `初回限定盘`
and `歌手盘`, take their Japanese spelling (`初回限定盤`, `アーティスト盤`).

The page shows the phrases in the interface language and the names as
written. English puts a space between a phrase and the names beside it,
capitalizes a leading phrase but never a name, and reads Japanese brackets,
colons and list marks in their ASCII forms; Japanese and Chinese keep the
collection's spacing.

Chinese wording left outside a phrase or a quoted title stops packaging, so
a new note needs a phrase before it is published. Labels and credits are
names, which may be Chinese, and are not checked.

## Packaging

To rebuild the tables and `data/works/` from a local copy of the collection,
run:

```bash
npm run works:package -- --from /path/to/kano_official
```

`updatedAt` is the newest upload's date. When the collection was checked
through a later day, name it with `--through YYYY-MM-DD`; a date before the
newest upload stops packaging.

Packaging reads `discography.csv`, `discography_editions.csv`,
`discography_store_bonuses.csv`, `discography_tracks.csv`, `manifest.json`,
the optional `discography_discs.csv`, the optional
`discography_stores.csv`, the optional `cutouts/` directory,
`participation/participation.csv`,
`participation/participation_tracks.csv`, `uploads/works.csv`, the optional
`uploads/nico_covers.csv` and the optional `uploads/upload_covers.csv`
with its `uploads/covers/`. It reads the
whole selection before writing anything: every table must have its columns,
every date must be a Japan date, every category, kind, role, form, credit
and upload kind must map to a code, descriptive wording must hold no Chinese
outside its phrases (see [Wording](#wording)), every edition, track and bonus row must
name a listed release and edition, every store listing must have a known
platform and a canonical address, every video ID must have its platform's
shape, and every image must be listed in the manifest and be a JPEG or PNG
inside the collection within the size limit. An image in another format
(such as a GIF) is left out and named in packaging's output. An upload row
whose optional `format` column is `Shorts` is a YouTube Short, which the page
does not list, so packaging leaves it out; any other non-empty `format` stops
packaging, and the `gone` and `archive` columns follow
[Deleted Uploads](#deleted-uploads). An upload row with no niconico, YouTube,
YouTube members-only, bilibili or TmBox ID, such as a fan-club video, gives a
reader nothing to open, so packaging leaves it out and names it in its output;
a deleted upload keeps its ID and stays listed. Covers already in `data/works/` whose size and hash match are
left alone. Packaging also writes `backend/internal/works/videos.json`; a run
with another content directory must name its own index file. Packaging performs no network requests and does not change the
collection.

After packaging, run `npm run works:export` and `npm run journey:export`,
which rewrite the API bodies of both pages from the new tables.

The [Journey](history-archive.md) page names releases by their `id` and
shows their covers, so `tests/history-media.test.ts` fails when packaging
changes the ID or covers of a named release; update the milestone with it.

When moving a deployment, preserve the ignored `data/` directory, or run the
packaging again on the new machine.

### Archives

An instance without the collection installs the covers from archives whose
paths start with `data/`: `works-media.tar` holds the release covers and
bonus images, `works-uploads.tar` the packaged upload covers, and
`works-variants.tar` and `works-uploads-variants.tar` their copies under
`data/cache/variants/`. Make the copies first (`npm run variants`), then
pack the archives in a checkout whose `data/works/` holds the packaged
covers:

```bash
npm run archive:pack -- works-media works-variants works-uploads works-uploads-variants --out-dir <dir>
```

Each archive gets its checksum beside it, in `sha256sum -c` form. The packer
sorts the paths and gives every entry the same time, owner and mode, so the
same files always give the same archive: an unchanged checksum means an
installed archive need not be replaced. A cover without copies stops it.

## Related Docs

- [Frontend](../architecture/frontend.md)
- [Media cache](../architecture/media-cache.md)
- [Testing](testing.md)
