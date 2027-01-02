# Unreleased

> [!IMPORTANT]
> Install the 18 new Works cover files in `./data/works/` with the release,
> from a fresh `npm run works:package` or the `works-media.tar` and
> `works-uploads.tar` archives; until then 16 releases show no cover.

<details>
<summary><strong>Public pages</strong></summary>

- The Journey page is about half as long on a desktop and starts its timeline
  on the first screen. Five portraits replace the introduction and the
  identity cards and filter by identity, and a year map that stays in view
  replaces the year rail, with a dot for each milestone. Key milestones keep a
  large picture and the others are short rows. The visual archive fits five
  columns, with its image types in the same bar as the tabs.
- MKLNtic's portrait on the Journey page and in `GET /api/journey` is the
  MKLNtic edition cover of いちごいちえ Celebration.
- The Works page starts its covers on the first screen: the trilogy, the title
  and the section tabs share a header half as tall, and the notes on the
  collection close the page. Own releases keep a row for each year, with
  smaller covers and less space between years. Featured On lists
  one line per work with Kano's tracks on it, and the line opens the source
  link and every track. Featured On and Uploads have a year rail with a bar for
  each year's count (a strip at the top on a phone), and Uploads fit five
  columns on a desktop.
- Works lists 324 uploads, checked through 2027-01-02: Kano's covers of
  初めての恋が終わる時 by ryo(supercell), EGOIST's
  Departures～あなたにおくるアイの歌～ and See-Saw's あんなに一緒だったのに join
  it, each with its YouTube and Bilibili video, as do
  宝物はひとつだけあればいい（Special Ver.） and
  数え切れないくらいの from the game メメントモリ, and the deleted niconico
  covers うたうたいのうた (2011) and 如月アテンション (2012). The Japanese and
  Chinese versions of 海怪红色预警 are listed apart.
- Eight uploads from 2019 to 2022 that listed only a Bilibili video also name
  their YouTube version, marked as deleted, and 蛮殻ミックスモダン links to its
  Bilibili video. FlowerPop Girl is listed as an original, ほらほら credits
  スタッフロールP and どりーみんチュチュ credits emon(Tes.).
- Sixteen releases on Works show a larger cover, up to 3000 pixels wide: six
  of Kano's own, such as I am who I am and はっぴーらいふ, and ten on Featured
  On, seven of which now link to the page their cover came from. The upload 奏
  has a larger cover too.
- The Posts page opens faster the first time: its posts are requested as the
  page starts to load instead of after its code has arrived, they come 20 at a
  time instead of 30, the server has them ready soon after each update, and a
  phone draws the ones on screen before it lays out the rest.
- The Posts page asks for older posts well before you reach the end, so a fast
  scroll no longer stops there for the next batch to appear at once. On a slow
  connection, stand-ins shaped like posts hold the place until they arrive.
- The three languages name the same things the same way. Japanese says ポスト
  for a post in the board's headings too; Chinese says 配信 for a stream, 首映
  for a premiere and 数字版 for a digital release; and bilibili and niconico
  are written the same on every page. The calendar and Atom feeds follow.
- A cover's pixel size on the Works page is labelled as dimensions, not as a
  file size, in English and Japanese.
- The button that returns the week guide to the current week reads **This
  week** in English.

</details>

<details>
<summary><strong>Operator console</strong></summary>

- The console is fully translated into Japanese, and the parts that showed in
  English to Chinese readers are translated too.
- A video's kind and content tag read as words in the console's language on
  the Videos and Works pages, instead of the stored codes.
- **Sync everything** reads each source through the method order saved on the
  Sources page, as its timer and **Run now** do. It used the built-in order,
  so it could start with a Bilibili list the saved order leaves for last, or
  skip an X API fallback the saved order turns on. MCP full syncs and
  `kano-go sync` do the same.
- **This is a schedule** on an image without dates asks for the dates first,
  then labels it. The image used to leave the Review queue marked as reaching
  the board while the board left it out.
- **Process again** starts a schedule scan at once when nothing else runs,
  instead of waiting for the next one. Its notice and the one of **Translate
  again** say whether the work started or waits.

</details>

<details>
<summary><strong>Synchronization and extraction</strong></summary>

- An upcoming YouTube premiere is recognized before it airs even when the Data
  API reports no length for it: the YouTube step asks its watch page, at most
  once every six hours. Until then it counted as a stream, so the posts
  announcing it stayed on the schedule as entries of their own.
- A release that a Bilibili post announces without naming a platform merges
  into the only YouTube release starting within 30 minutes of it, as an X
  post's does. A schedule image posted on both X and Bilibili no longer lists
  the same song three times.
- A YouTube stream made private or removed while on air, such as a waiting room
  started by mistake, reads as over at once instead of staying on air on the
  schedule for up to three hours.
- Two streams are never on at once, and the schedule now relies on it. An
  announcement near several streams merges into the nearest one that was not
  taken down, where it used to stay on the schedule as an entry of its own. Posts
  that announce a stream for the same time (within 30 minutes) become one entry
  even without a YouTube reservation. An entry whose post is hidden or deleted
  on X never takes the place of a visible one, and two streams that one post
  lists stay two. Uploads and releases, which may come out
  during a stream or together, are left as they were.
- A post that gives only the day of an upload, such as 「明日投稿の楽曲」,
  merges into the YouTube premiere or upload of that day once the schedule has
  it: the one naming the same work, or the only one when the post names none. It used to
  stay on the schedule as an entry of its own. CD, album and streaming releases
  stay apart from a video of the same song.
- A YouTube waiting room that only counts down to the deadline of a sale, such
  as 「コレクション 2026【〆11/24】」, merges into the sale of those goods that
  closes on that day. It used to stand as the next stream for weeks, and could
  hide a real stream announced for the same evening. One without such a sale
  stays a stream, but takes no other announcement; one that goes on air becomes
  a stream again.
- Two sales are no longer taken for one because both titles carry the name of
  Kano's group.

</details>

<details>
<summary><strong>Runtime and development</strong></summary>

- `make sensitive-check` also reports model provider keys, Telegram bot tokens
  and the Bilibili login cookie, a value for any secret variable of
  `.env.example`, SQLite's `-wal`, `-shm` and `-journal` files, and secrets in
  SVG images, in UTF-16 text and in files committed from an ignored folder
  such as `data/`.
- `make docs-check` reads every Markdown file Git can see and also checks links
  whose text wraps, reference links and HTML `href` and `src`.
  `make test-doc-links`, part of `make ci-style`, tests it.
- `make pattern-check` holds `EventSource`, `WebSocket`, `XMLHttpRequest`,
  beacons and a renamed `fetch` in `src/` to the listed request owners, as it
  does a `fetch` call.
- A shard of the Go race suite fails when `go test` lists no tests, where it
  used to pass without running any.
- `npm run works:package` reads the collection's `uploads/`, `participation/`
  and `cutouts/` folders in place of their Chinese names, accepts a Wayback
  address that keeps the page's `:80`, and leaves out and names an upload that
  is on no site, such as a fan-club video.

</details>
