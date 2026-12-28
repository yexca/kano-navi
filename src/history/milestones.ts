// Curated public milestones for the /history page.
//
// Compiled from the maintainer's kano_official archive (PROFILE.md and
// TIMELINE.md, reviewed 2026-10-04/05; first album and the cancelled 2022 CD
// rechecked 2026-10-25; "one" and the ルル MV rechecked 2026-11-06 against
// the collection's discography and uploads). Dates keep their original precision:
// release days are label release dates, stream days are the original stream
// dates, and month/range entries are not narrowed to a guessed day. The array
// entries are sorted chronologically without inventing missing dates.
// `source` is the strongest public page for the
// entry; it is null when the only evidence is a third-party stream archive.
// `release` names the release on the Works page (src/works/personal.json)
// whose covers the milestone shows; see src/history/media.ts.
// Every external host here is listed in scripts/privacy-allowlist.json.

export const branches = [
  {
    id: "singer",
    tone: "honey",
    since: "2010",
    label: { "zh-CN": "歌手鹿乃", ja: "歌手・鹿乃", en: "Singer Kano" },
  },
  {
    id: "hanayori",
    tone: "leaf",
    since: "2019",
    label: { "zh-CN": "花寄女子寮", ja: "花寄女子寮", en: "Hanayori Joshiryo" },
  },
  {
    id: "mahoro",
    tone: "berry",
    since: "2021",
    label: { "zh-CN": "鹿乃まほろ", ja: "鹿乃まほろ", en: "Kano Mahoro" },
  },
  {
    id: "mklntic",
    tone: "lavender",
    since: "2022",
    label: { "zh-CN": "MKLNtic", ja: "MKLNtic", en: "MKLNtic" },
  },
  {
    id: "sona",
    tone: "sky",
    since: "2026",
    label: { "zh-CN": "ミリプロSONA", ja: "ミリプロSONA", en: "ミリプロSONA" },
  },
]

const originalMilestones = [
  {
    id: "first-covers",
    date: "2010",
    branch: "singer",
    kind: "start",
    highlight: true,
    title: {
      "zh-CN": "开始投稿翻唱",
      ja: "歌ってみた投稿をスタート",
      en: "First cover uploads",
    },
    detail: {
      "zh-CN": "在视频平台投稿翻唱，以歌い手身份起步。",
      ja: "動画サイトへの歌ってみた投稿から活動が始まる。",
      en: "Began posting song covers to video sites as an utaite.",
    },
    source: "https://www.teichiku.co.jp/artist/kano/profile/",
  },
  {
    id: "bambino",
    date: "2011-01-16",
    branch: "singer",
    kind: "release",
    highlight: true,
    title: {
      "zh-CN": "首张个人专辑《ばんび～の》",
      ja: "初のソロアルバム「ばんび～の」",
      en: "First solo album “ばんび～の”",
    },
    detail: {
      "zh-CN": "由 Sevencolors 发行，收录《ハロ/ハワユ》等 10 首歌曲。",
      ja: "Sevencolors より発売。「ハロ/ハワユ」など全 10 曲を収録。",
      en: "Released by Sevencolors with 10 tracks, including “ハロ/ハワユ”.",
    },
    release: "2011-01-16-fa0309",
    source: "https://www.suruga-ya.jp/product/detail/186110819",
  },
  {
    id: "stella-rium",
    date: "2015-05-20",
    branch: "singer",
    kind: "debut",
    highlight: true,
    title: {
      "zh-CN": "以《Stella-rium》主流出道",
      ja: "「Stella-rium」でメジャーデビュー",
      en: "Major debut with “Stella-rium”",
    },
    detail: {
      "zh-CN": "TV 动画《放課後のプレアデス》片头曲。",
      ja: "TV アニメ『放課後のプレアデス』オープニングテーマ。",
      en: "Opening theme of the TV anime Houkago no Pleiades.",
    },
    release: "2015-05-20-ad12ac",
    source:
      "https://whv-amusic.com/kano/sp/discography/single/index00030000.html",
  },
  {
    id: "dear-brave",
    date: "2015-11-18",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "单曲《ディアブレイブ》",
      ja: "シングル「ディアブレイブ」",
      en: "Single “ディアブレイブ”",
    },
    detail: {
      "zh-CN": "红围巾与书本的封面插画。",
      ja: "赤いマフラーと本のジャケット。",
      en: "Cover art with the red scarf and a book.",
    },
    release: "2015-11-18-f7fcf9",
    source: "https://kano-official.amebaownd.com/posts/3989240/",
  },
  {
    id: "nowhere",
    date: "2016-05-11",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "专辑《nowhere》",
      ja: "アルバム「nowhere」",
      en: "Album “nowhere”",
    },
    detail: {
      "zh-CN": "红围巾、白上衣与花束的封面。",
      ja: "赤いマフラーに白い服、花束のジャケット。",
      en: "Red scarf, white top, and a bouquet on the cover.",
    },
    release: "2016-05-11-20aeff",
    source: "https://kano-official.amebaownd.com/posts/3989227/",
  },
  {
    id: "nameless",
    date: "2016-09-07",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "《nameless》发行",
      ja: "「nameless」リリース",
      en: "“nameless” release",
    },
    detail: {
      "zh-CN": "歌手盘与通常盘使用不同构图。",
      ja: "歌い手盤と通常盤で異なるジャケット。",
      en: "Artist and standard editions use different covers.",
    },
    release: "2016-09-07-17d72f",
    source: "https://kano-official.amebaownd.com/posts/3989194/",
  },
  {
    id: "alstroemeria",
    date: "2017-12-20",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "《アルストロメリア》发行",
      ja: "「アルストロメリア」リリース",
      en: "“アルストロメリア” release",
    },
    detail: {
      "zh-CN": "初回限定盘封面陈列了以往的唱片。",
      ja: "初回限定盤のジャケットにこれまでの作品が並ぶ。",
      en: "The limited-edition cover lines up earlier releases.",
    },
    release: "2017-12-20-60cfba",
    source: "https://kano-official.amebaownd.com/posts/3988816/",
  },
  {
    id: "one",
    date: "2017-12-29",
    dateNote: "C93",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "同人专辑《one》",
      ja: "同人アルバム「one」",
      en: "Doujin album “one”",
    },
    detail: {
      "zh-CN": "C93 发布，封面是小鹿帽与吉他。",
      ja: "C93 で頒布。小鹿の帽子とギターのジャケット。",
      en: "Released at C93, with a fawn hat and guitar on the cover.",
    },
    release: "2017-12-29-7692c3",
    source: "https://booth.pm/ja/items/709759",
  },
  {
    id: "haru-ni-ochite",
    date: "2018-05-30",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "单曲《春に落ちて》",
      ja: "シングル「春に落ちて」",
      en: "Single “春に落ちて”",
    },
    detail: {
      "zh-CN": "部分平台的数字版于此日上线，其他平台为 6 月 6 日。",
      ja: "一部ストアでこの日から配信、ほかは 6 月 6 日から。",
      en: "Some stores carried it from this day; others from June 6.",
    },
    release: "2018-05-30-ad6dc1",
    source: "https://www.teichiku.co.jp/artist/kano/discography/D-C126.html",
  },
  {
    id: "rye",
    date: "2018-12-19",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "专辑《rye》",
      ja: "アルバム「rye」",
      en: "Album “rye”",
    },
    detail: {
      "zh-CN": "穿小鹿兜帽的 Q 版封面。",
      ja: "小鹿フードのデフォルメジャケット。",
      en: "A chibi cover in a fawn hood.",
    },
    release: "2018-12-19-bfac1a",
    source: "https://www.imperialrecords.jp/artist/kano/",
  },
  {
    id: "hanayori-debut",
    date: "2019-08-01",
    branch: "hanayori",
    kind: "character",
    highlight: true,
    title: {
      "zh-CN": "花寄女子寮的鹿乃登场",
      ja: "花寄女子寮の鹿乃が登場",
      en: "Kano joins Hanayori Joshiryo",
    },
    detail: {
      "zh-CN": "公开自我介绍歌：浅粉短发与红色制服。初配信为 8 月 3 日。",
      ja: "自己紹介ソングを公開。淡いピンクの髪と赤い制服。初配信は 8 月 3 日。",
      en: "A self-introduction song reveals the pink-haired, red-uniform design. First stream on August 3.",
    },
    source: "https://www.bilibili.com/video/BV1Gt411F7LW/",
  },
  {
    id: "itsuka-no-yakusoku",
    date: "2019-09-25",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "《いつかの約束を君に》发行",
      ja: "「いつかの約束を君に」リリース",
      en: "“いつかの約束を君に” release",
    },
    detail: {
      "zh-CN": "花寄活动开始后，歌手名义的发行仍在继续。",
      ja: "花寄の活動と並行して、歌手名義のリリースも続く。",
      en: "Releases under the singer name continue alongside Hanayori.",
    },
    release: "2019-09-25-44f278",
    source: "https://www.teichiku.co.jp/artist/kano/discography/TECI-1655.html",
  },
  {
    id: "bambi-live2d",
    date: "2020-02-07",
    branch: "singer",
    kind: "outfit",
    title: {
      "zh-CN": "歌手鹿乃的 Live2D 形象",
      ja: "歌手・鹿乃の Live2D",
      en: "Singer Kano in Live2D",
    },
    detail: {
      "zh-CN":
        "棕色短发、鹿角与红围巾。制作者当日发布署名，模型此前已在配信中亮相。",
      ja: "茶髪のショートに鹿の角と赤いマフラー。制作者がこの日に担当を公表。モデルはそれ以前の配信で登場済み。",
      en: "Short brown hair, antlers, and the red scarf. The rigger credited it this day; it had already appeared on stream.",
    },
    source: "https://x.com/fumi_411/status/1225746814768254978",
  },
  {
    id: "yuanfen",
    date: "2020-03-04",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "《yuanfen》发行",
      ja: "「yuanfen」リリース",
      en: "“yuanfen” release",
    },
    detail: {
      "zh-CN": "通常盘与初回限定盘两种封面。",
      ja: "通常盤と初回限定盤の 2 種類のジャケット。",
      en: "Standard and limited editions with two covers.",
    },
    release: "2020-03-04-c686b1",
    source: "https://www.teichiku.co.jp/artist/kano/discography/TECI-1676.html",
  },
  {
    id: "hanayori-kimono",
    date: "2020-03-21",
    branch: "hanayori",
    kind: "outfit",
    title: {
      "zh-CN": "花寄新衣装：和服",
      ja: "花寄の新衣装：和装",
      en: "Hanayori outfit: kimono",
    },
    detail: {
      "zh-CN": "浅蓝白花纹和服与编发，在配信中公开。",
      ja: "淡い青と白の花柄の着物と編み込み。配信でお披露目。",
      en: "A pale blue-and-white floral kimono with braids, revealed on stream.",
    },
    source: null,
  },
  {
    id: "rebirth-vr-live",
    date: "2020-03-29",
    branch: "singer",
    kind: "live",
    title: {
      "zh-CN": "VR 演唱会「ReBirth」",
      ja: "VR ライブ「ReBirth」",
      en: "VR concert “ReBirth”",
    },
    detail: {
      "zh-CN":
        "为专辑 yuanfen 举办，在 INSPIX LIVE、niconico 与 bilibili 同步配信；3 月 23 日先公开了部分彩排。",
      ja: "アルバム「yuanfen」の VR ライブ。INSPIX LIVE・ニコニコ・bilibili で同時配信し、3 月 23 日には公開リハーサルも。",
      en: "A VR concert for the album “yuanfen”, simulcast on INSPIX LIVE, niconico and bilibili after a public rehearsal on March 23.",
    },
    source: "https://kano-official.amebaownd.com/posts/7938521/",
  },
  {
    id: "hanayori-3d",
    date: "2020-08-07",
    branch: "hanayori",
    kind: "model3d",
    highlight: true,
    title: {
      "zh-CN": "一周年与 3D 公开",
      ja: "1 周年と 3D お披露目",
      en: "First anniversary and 3D debut",
    },
    detail: {
      "zh-CN": "花寄一周年配信中公开粉发红制服的 3D 模型。",
      ja: "花寄 1 周年配信で、ピンク髪と赤い制服の 3D モデルを公開。",
      en: "The anniversary stream unveiled a 3D model in the red uniform.",
    },
    source: null,
  },
  {
    id: "negotiation",
    date: "2020-09-02",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "《なだめスかし Negotiation》CD",
      ja: "「なだめスかし Negotiation」CD",
      en: "“なだめスかし Negotiation” CD",
    },
    detail: {
      "zh-CN": "此为 CD 发售日；数字版自 7 月起上线。",
      ja: "CD 発売日。デジタル配信は 7 月から。",
      en: "CD release date; digital release began in July.",
    },
    release: "2020-07-31-984b7a",
    source: "https://www.teichiku.co.jp/artist/kano/discography/TEI-144.html",
  },
  {
    id: "kilig",
    date: "2020-12-18",
    branch: "singer",
    kind: "outfit",
    title: {
      "zh-CN": "KILIG 新衣装",
      ja: "KILIG の新衣装",
      en: "KILIG outfit",
    },
    detail: {
      "zh-CN": "蓝紫短裙、白上衣与金色星饰，官网同时公开周边。",
      ja: "青紫のスカートに白いトップス、金の星飾り。公式サイトでグッズも公開。",
      en: "Blue-violet skirt, white top, and gold stars, shown with official goods.",
    },
    source: "https://kano-official.amebaownd.com/posts/12174130/",
  },
  {
    id: "compass-song",
    date: "2021-01-27",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "单曲《コンパスソング》",
      ja: "シングル「コンパスソング」",
      en: "Single “コンパスソング”",
    },
    detail: {
      "zh-CN": "封面使用歌手鹿乃的 3D 舞台形象。",
      ja: "歌手・鹿乃の 3D ステージ衣装のジャケット。",
      en: "The cover uses singer Kano’s 3D stage look.",
    },
    release: "2021-01-27-d42113",
    source: "https://kano-official.amebaownd.com/posts/11804060/",
  },
  {
    id: "mahoro-debut",
    date: "2021-05-29",
    branch: "mahoro",
    kind: "stream",
    highlight: true,
    title: {
      "zh-CN": "鹿乃まほろ 初配信",
      ja: "鹿乃まほろ 初配信",
      en: "Kano Mahoro’s first stream",
    },
    detail: {
      "zh-CN": "粉色双马尾、黑色大蝴蝶结的新角色形象开始活动。",
      ja: "ピンクのツインテールと大きな黒いリボンの新しい姿で活動開始。",
      en: "A new look with pink twin tails and a big black bow.",
    },
    source: "https://x.com/kanomahoro/status/1398833051098968065",
  },
  {
    id: "mklntic",
    date: "2022-08-12",
    branch: "mklntic",
    kind: "group",
    highlight: true,
    title: {
      "zh-CN": "MKLNtic 组合初配信",
      ja: "MKLNtic 初配信",
      en: "MKLNtic’s first stream",
    },
    detail: {
      "zh-CN":
        "与ろん组成音乐组合。8 月 10 日发布首个翻唱，此日公开组合衣装并进行初配信。",
      ja: "ろんと音楽ユニットを結成。8 月 10 日に初の歌ってみた、この日にユニット衣装と初配信。",
      en: "A music unit with Ron. Their first cover came out August 10; the unit outfit and first stream followed this day.",
    },
    source: "https://booth.pm/ja/items/4079674",
  },
  {
    id: "mklntic-guitar",
    date: "2022-11-20",
    branch: "mklntic",
    kind: "outfit",
    title: {
      "zh-CN": "吉他演奏 Live2D",
      ja: "ギター演奏 Live2D",
      en: "Guitar-playing Live2D",
    },
    detail: {
      "zh-CN": "抱着红色电吉他的演奏用模型。",
      ja: "赤いエレキギターを抱えた演奏用モデル。",
      en: "A performance model holding a red electric guitar.",
    },
    source: "https://x.com/_Kanotic/status/1594214353750093824",
  },
  {
    id: "ichigo-ichie",
    date: "2022-10-07",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "《いちごいちえ Celebration》MV 公开",
      ja: "「いちごいちえ Celebration」MV 公開",
      en: "“いちごいちえ Celebration” MV",
    },
    detail: {
      "zh-CN":
        "动画《宇崎ちゃんは遊びたい！ω》片头曲 MV。原定 11 月 30 日发行的鹿乃 / MKLNtic split EP 两版 CD，后于 11 月 7 日公告中止发售。",
      ja: "TV アニメ『宇崎ちゃんは遊びたい！ω』OP 曲の MV。11 月 30 日発売予定だった鹿乃 / MKLNtic のスプリット EP は、両 CD 盤とも 11 月 7 日に発売中止を発表。",
      en: "MV for the opening theme of Uzaki-chan Wants to Hang Out! ω. Both CD editions of the Kano / MKLNtic split EP, planned for November 30, were cancelled in a November 7 announcement.",
    },
    release: "2022-10-07-e77df8",
    source: "https://kano-official.amebaownd.com/posts/37992653/",
    links: [
      {
        href: "https://kano-official.amebaownd.com/posts/38571457/",
        label: "history.sourceName.cancelledRelease",
      },
    ],
  },
  {
    id: "stereophonic",
    date: "2024-04-20",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "数字单曲《ステレオフォニック》",
      ja: "配信シングル「ステレオフォニック」",
      en: "Digital single “ステレオフォニック”",
    },
    detail: {
      "zh-CN": "此后由 Sony Music 陆续发行数字单曲。",
      ja: "ここから Sony Music で配信シングルが続く。",
      en: "The first of a run of digital singles via Sony Music.",
    },
    release: "2024-04-20-e993c6",
    source: "https://www.sonymusic.co.jp/artist/Kano/discography/SRXX04946B01A",
  },
  {
    id: "jr-nakano",
    date: "2024-06-25",
    dateEnd: "2024-09-30",
    branch: "mklntic",
    kind: "collab",
    title: {
      "zh-CN": "MKLNtic × JR 中野站",
      ja: "MKLNtic × JR 中野駅",
      en: "MKLNtic × JR Nakano Station",
    },
    detail: {
      "zh-CN": "车站合作展示，两人的 Q 版插画登场。",
      ja: "駅コラボ展示に 2 人のデフォルメイラストが登場。",
      en: "A station collaboration featuring chibi art of the duo.",
    },
    source: "https://x.com/suguharu_86/status/1815620128014541202",
  },
  {
    id: "metome",
    date: "2024-08-28",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "数字单曲《メトメ》",
      ja: "配信シングル「メトメ」",
      en: "Digital single “メトメ”",
    },
    detail: null,
    release: "2024-08-28-dc475d",
    source: "https://www.sonymusic.co.jp/artist/Kano/discography/SRXX05051B01A",
  },
  {
    id: "xr-concert",
    date: "2024-09-14",
    branch: "singer",
    kind: "live",
    title: {
      "zh-CN": "XR 演出《虹色ラプソディ 星空ノクターン》",
      ja: "XR ライブ「虹色ラプソディ 星空ノクターン」",
      en: "XR concert “虹色ラプソディ 星空ノクターン”",
    },
    detail: {
      "zh-CN": "歌手鹿乃与 MKLNtic 均出演；主办方 8 月 9 日公布。",
      ja: "歌手・鹿乃と MKLNtic がそろって出演。主催発表は 8 月 9 日。",
      en: "Both singer Kano and MKLNtic performed; announced August 9.",
    },
    source: "https://prtimes.jp/main/html/rd/p/000000089.000034713.html",
  },
  {
    id: "ai-to-ai",
    date: "2024-10-23",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "数字单曲《愛と哀》",
      ja: "配信シングル「愛と哀」",
      en: "Digital single “愛と哀”",
    },
    detail: null,
    release: "2024-10-23-46e237",
    source: "https://www.sonymusic.co.jp/artist/Kano/discography/SRXX05112B01A",
  },
  {
    id: "doppel",
    date: "2025-02-12",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "数字单曲《ドッペル原画と複製ゲンガー》",
      ja: "配信シングル「ドッペル原画と複製ゲンガー」",
      en: "Digital single “ドッペル原画と複製ゲンガー”",
    },
    detail: {
      "zh-CN": "封面中歌手鹿乃与まほろ同框。",
      ja: "ジャケットに歌手・鹿乃とまほろが並ぶ。",
      en: "The cover pairs singer Kano with Mahoro.",
    },
    release: "2025-02-12-48c9ff",
    source: "https://www.sonymusic.co.jp/artist/Kano/discography/SRXX05173B01A",
  },
  {
    id: "hiraeth",
    date: "2025-07-02",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "数字单曲《Hiraeth》",
      ja: "配信シングル「Hiraeth」",
      en: "Digital single “Hiraeth”",
    },
    detail: null,
    release: "2025-07-02-90ad1e",
    source: "https://www.sonymusic.co.jp/artist/Kano/discography/SRXX05316B01A",
  },
  {
    id: "mahoro-2025-outfit",
    date: "2025-11-24",
    branch: "mahoro",
    kind: "outfit",
    title: {
      "zh-CN": "まほろ 新衣装",
      ja: "まほろ 新衣装",
      en: "New Mahoro outfit",
    },
    detail: {
      "zh-CN": "白色贝雷帽、粉色开衫与绿色格纹裙，在配信中公开。",
      ja: "白いベレー帽、ピンクのカーディガン、緑のチェックスカート。配信でお披露目。",
      en: "White beret, pink cardigan, and a green plaid skirt, revealed on stream.",
    },
    source: "https://www.youtube.com/watch?v=NQgv7lhRe64",
  },
  {
    id: "sona-teaser",
    date: "2026-08-16",
    branch: "sona",
    kind: "character",
    title: {
      "zh-CN": "新形象预告",
      ja: "新ビジュアルのティザー",
      en: "New look teased",
    },
    detail: {
      "zh-CN": "棕色短发、鹿角与垂耳，白蓝帽子与草莓元素。",
      ja: "茶髪のショートに鹿の角とたれ耳、白と青の帽子といちごのモチーフ。",
      en: "Short brown hair, antlers, floppy ears, a white-and-blue hat, and strawberries.",
    },
    source: "https://www.youtube.com/watch?v=Q-KAvQqUD7I",
  },
  {
    id: "sona-join",
    date: "2026-08-17",
    branch: "sona",
    kind: "agency",
    highlight: true,
    title: {
      "zh-CN": "加入ミリプロSONA",
      ja: "ミリプロSONA に所属",
      en: "Joins ミリプロSONA",
    },
    detail: {
      "zh-CN": "Million Production 发布新闻稿，宣布加入新组别 SONA。",
      ja: "Million Production がプレスリリースで新グループ SONA への所属を発表。",
      en: "Million Production announced Kano Mahoro as a member of its new group, SONA.",
    },
    source: "https://prtimes.jp/main/html/rd/p/000000011.000152339.html",
  },
  {
    id: "sona-debut",
    date: "2026-08-22",
    branch: "sona",
    kind: "stream",
    highlight: true,
    title: {
      "zh-CN": "以新身份初配信",
      ja: "新しい姿で初配信",
      en: "First stream in the new look",
    },
    detail: {
      "zh-CN":
        "棕发鹿角、白蓝水手风裙装与红色蝴蝶结。「みんなの毎日を、まほろばに。」",
      ja: "茶髪に鹿の角、白と青のセーラー風衣装に赤いリボン。「みんなの毎日を、まほろばに。」",
      en: "Brown hair and antlers in a white-and-blue sailor-style dress. “みんなの毎日を、まほろばに。”",
    },
    source: "https://milpr.com/talents/kano-mahoro",
  },
  {
    id: "ruru",
    date: "2026-08-13",
    branch: "singer",
    kind: "release",
    title: {
      "zh-CN": "《ルル（タンフルタイム）》MV",
      ja: "「ルル（タンフルタイム）」MV",
      en: "“ルル（タンフルタイム）” MV",
    },
    detail: {
      "zh-CN":
        "手机游戏《フルーツ飴の達人》的官方歌曲，由鹿乃演唱。MV 发布在游戏角色频道，本人于 8 月 25 日在 X 上介绍。",
      ja: "スマートフォンゲーム『フルーツ飴の達人』の公式ソングを鹿乃が歌唱。MV はゲームのキャラクターチャンネルで公開され、本人は 8 月 25 日に X で紹介。",
      en: "Kano sings the official song of the mobile game Tanghulu Master. The MV went up on the game character’s channel; she introduced it on X on August 25.",
    },
    source: "https://www.youtube.com/watch?v=KFwVvGiAx_c",
    links: [
      {
        href: "https://x.com/kano_2525/status/2092160057542582386",
        label: "history.sourceName.x",
      },
    ],
  },
]

const visualMilestones = [
  {
    id: "hanayori-hated-by-life",
    date: "2019-11-05",
    branch: "hanayori",
    kind: "artwork",
    title: {
      "zh-CN": "《命に嫌われている》翻唱插画",
      ja: "「命に嫌われている」のイラスト",
      en: "Artwork for “命に嫌われている”",
    },
    detail: {
      "zh-CN": "カグラナナ发布委托翻唱插画，保留粉发红制服的花寄形象。",
      ja: "カグラナナが担当イラストを公開。花寄のピンク髪と赤い制服の姿。",
      en: "Kagura Nana published commissioned cover artwork featuring the pink-haired Hanayori design.",
    },
    source: "https://x.com/nana_kaguraaa/status/1191706487489355776",
  },
  {
    id: "hanayori-birthday",
    date: "2019-12-24",
    branch: "hanayori",
    kind: "outfit",
    title: {
      "zh-CN": "生日配信：侧编发造型",
      ja: "誕生日配信の編み込みヘア",
      en: "Braided hairstyle on the birthday stream",
    },
    detail: {
      "zh-CN": "原制服搭配侧编发；配图为原配信 01:05:00 截帧。",
      ja: "いつもの制服に編み込み。画像は元配信の 01:05:00 のフレーム。",
      en: "The familiar uniform with a side braid; the archived frame comes from 01:05:00.",
    },
    source: null,
  },
  {
    id: "hanayori-hitorigoto",
    date: "2020-02-14",
    branch: "hanayori",
    kind: "artwork",
    title: {
      "zh-CN": "《ヒトリゴト》双人翻唱插画",
      ja: "「ヒトリゴト」のデュエットイラスト",
      en: "Duet artwork for “ヒトリゴト”",
    },
    detail: {
      "zh-CN": "鹿乃与カグラナナ同框；日期为画师原帖公开日。",
      ja: "鹿乃とカグラナナの 2 人。日付は画師の公開投稿による。",
      en: "Kano and Kagura Nana together; dated to the illustrator’s original post.",
    },
    source: "https://x.com/nana_kaguraaa/status/1228216027109969922",
  },
  {
    id: "hanayori-anniversary-goods",
    date: "2020-08-01",
    branch: "hanayori",
    kind: "goods",
    title: {
      "zh-CN": "一周年泳装周边插画",
      ja: "1 周年の水着グッズイラスト",
      en: "Anniversary swimsuit merchandise artwork",
    },
    detail: {
      "zh-CN": "官方亚克力立牌的两张夏日插画，日期为 BOOTH 商品页公开日。",
      ja: "公式アクリルスタンドの夏のイラスト 2 点。日付は BOOTH の商品ページ公開日。",
      en: "Two summer artworks from the official acrylic stand, dated to the day the BOOTH listing went up.",
    },
    source: "https://booth.pm/ja/items/2258381",
  },
  {
    id: "kilig-goods",
    date: "2020-12-26",
    branch: "singer",
    kind: "goods",
    title: {
      "zh-CN": "KILIG：手办样品与 SD ばんび",
      ja: "KILIG：フィギュアサンプルと SD ばんび",
      en: "KILIG: figure preview and SD Bambi",
    },
    detail: {
      "zh-CN":
        "官网公开彩色手办样品及 stickits 联动图案，保留商品照片与插画的区别。",
      ja: "公式サイトで彩色フィギュアサンプルと stickits 図案を公開。写真とイラストを区別して収録。",
      en: "The official site shared a painted figure preview and stickits artwork, recorded separately as product photography and illustration.",
    },
    source: "https://kano-official.amebaownd.com/posts/12437391/",
  },
  {
    id: "singer-keyvisual",
    date: "2021-05-28",
    branch: "singer",
    kind: "artwork",
    title: {
      "zh-CN": "歌手鹿乃的新宣传立绘",
      ja: "歌手・鹿乃の新しい立ち絵",
      en: "New promotional illustration for singer Kano",
    },
    detail: {
      "zh-CN": "へちま绘制蓝紫星光舞台服全身图；衣装此前已见于 KILIG 周边。",
      ja: "へちまによる星をあしらった青紫の舞台服。衣装は以前の KILIG グッズにも登場。",
      en: "Hechima’s full-body illustration in the starry blue-violet stage outfit, already seen in KILIG merchandise.",
    },
    source: "https://kano-official-cn.amebaownd.com/posts/17957621/",
  },
  {
    id: "mahoro-yukata",
    date: "2021-06-03",
    branch: "mahoro",
    kind: "artwork",
    title: {
      "zh-CN": "まほろ的浅蓝浴衣插画",
      ja: "まほろの水色の浴衣イラスト",
      en: "Mahoro in a pale-blue yukata",
    },
    detail: {
      "zh-CN": "本人发布的和装绘图；现有证据未确定对应模型的首次公开日。",
      ja: "本人が公開した和装イラスト。対応するモデルの初公開日は未確認。",
      en: "Artwork posted by the artist; the first reveal of a corresponding model remains unverified.",
    },
    source: "https://x.com/kanomahoro/status/1400311205160394752",
  },
  {
    id: "mahoro-kimono-recap",
    date: "2021-06-11",
    branch: "mahoro",
    kind: "artwork",
    title: {
      "zh-CN": "和装配信回顾图",
      ja: "和装配信の振り返り画像",
      en: "A look back at the kimono stream",
    },
    detail: {
      "zh-CN": "本人在配信感谢帖中附上此图。记录的是回顾帖日期。",
      ja: "配信のお礼投稿に添えられた画像。日付は振り返り投稿のもの。",
      en: "An image attached to the artist’s thank-you post; the date belongs to that recap post.",
    },
    source: "https://x.com/_Kanotic/status/1403257630844280834",
  },
  {
    id: "mahoro-keyvisual",
    date: "2022-07-17",
    branch: "mahoro",
    kind: "artwork",
    title: {
      "zh-CN": "まほろ的 2022 主视觉",
      ja: "まほろの 2022 キービジュアル",
      en: "Mahoro’s 2022 key visual",
    },
    detail: {
      "zh-CN": "本人公开彩色背景版本，へちま于 7 月 19 日另发白背景版本。",
      ja: "本人が背景付きの画像を公開。へちまは 7 月 19 日に白背景版を投稿。",
      en: "The artist shared a version with a colored background; Hechima posted the white-background version on July 19.",
    },
    source: "https://x.com/kanomahoro/status/1548646948521267201",
  },
  {
    id: "bambino-promo",
    date: "2024-04-20",
    branch: "singer",
    kind: "artwork",
    title: {
      "zh-CN": "Bambino 2024 演出宣传",
      ja: "Bambino 2024 の告知ビジュアル",
      en: "Bambino 2024 promotional visual",
    },
    detail: {
      "zh-CN": "本人原帖中的棕发歌手形象；日期为宣传帖日期。",
      ja: "本人の告知投稿に登場した茶髪の歌手ビジュアル。日付は投稿日のもの。",
      en: "The brown-haired singer design in the artist’s promotional post, dated to the post itself.",
    },
    source: "https://x.com/kano_2525/status/1781563117530673572",
  },
]

export const milestones = [...originalMilestones, ...visualMilestones]
  .map((item) =>
    item.id === "sona-debut"
      ? {
          ...item,
          source: "https://www.youtube.com/watch?v=YzfwW0zTSpE",
          links: [
            {
              href: "https://milpr.com/talents/kano-mahoro",
              label: "history.sourceName.agency",
            },
          ],
        }
      : item,
  )
  .sort((left, right) => left.date.localeCompare(right.date))
