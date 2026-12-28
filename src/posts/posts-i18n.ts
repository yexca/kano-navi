import { postMessages } from "../dashboard/post-i18n.ts"

// The page reuses the board's post wording (filters, cards, the viewer), not
// the rest of the board's copy, and adds its own heading and link preview.
const pageMessages = {
  "zh-CN": {
    "posts.metaTitle": "动态 · 鹿乃在做什么",
    "posts.metaDescription":
      "鹿乃 2010 年以来在 X 和 bilibili 上的动态，按月份和账号浏览。",
    "posts.skip": "跳到动态列表",
    "posts.title": "每一条动态",
    "posts.months": "按月份浏览",
    "posts.allAccounts": "全部账号",
    "posts.newer": "更新的动态",
    "posts.loadMore": "加载更早的动态",
    "posts.empty": "没有已保存的动态",
    "posts.emptyReplies": "没有已保存的回复",
    "posts.emptyReposts": "没有已保存的转发",
    "posts.kinds": "动态类型",
    "posts.kind.post": "动态",
    "posts.kind.reply": "回复",
    "posts.kind.repost": "转发",
    "posts.kind.all": "全部",
    "posts.replyingTo": ({ handle }: { handle: any }) => `回复 ${handle}`,
    "posts.replyingToPost": "回复一条动态",
    "posts.reposted": ({ account }: { account: any }) => `${account} 转发了`,
    "posts.repostedCount": ({ account, count }: { account: any; count: any }) =>
      `${account} 转发了 ${count} 条`,
    "posts.showMore": ({ count }: { count: any }) => `再显示 ${count} 条`,
    "posts.showFewer": "收起",
    "posts.openStatus": ({ name }: { name: any }) => `在 X 打开 ${name} 的动态`,
    "posts.repostDeletedOnX": "已从 X 删除转发",
  },
  ja: {
    "posts.metaTitle": "ポスト · 鹿乃ちゃん何してるか",
    "posts.metaDescription":
      "2010 年からの鹿乃の X と bilibili のポストを、月とアカウントごとに。",
    "posts.skip": "ポスト一覧へスキップ",
    "posts.title": "これまでのポスト",
    "posts.months": "月ごとに見る",
    "posts.allAccounts": "すべてのアカウント",
    "posts.newer": "新しいポスト",
    "posts.loadMore": "以前のポストを読み込む",
    "posts.empty": "保存されたポストはありません",
    "posts.emptyReplies": "保存された返信はありません",
    "posts.emptyReposts": "保存されたリポストはありません",
    "posts.kinds": "ポストの種類",
    "posts.kind.post": "ポスト",
    "posts.kind.reply": "返信",
    "posts.kind.repost": "リポスト",
    "posts.kind.all": "すべて",
    "posts.replyingTo": ({ handle }: { handle: any }) => `${handle} への返信`,
    "posts.replyingToPost": "ポストへの返信",
    "posts.reposted": ({ account }: { account: any }) =>
      `${account} がリポスト`,
    "posts.repostedCount": ({ account, count }: { account: any; count: any }) =>
      `${account} が ${count} 件リポスト`,
    "posts.showMore": ({ count }: { count: any }) => `さらに ${count} 件表示`,
    "posts.showFewer": "折りたたむ",
    "posts.openStatus": ({ name }: { name: any }) =>
      `${name} のポストを X で開く`,
    "posts.repostDeletedOnX": "リポストは X から削除済み",
  },
  en: {
    "posts.metaTitle": "Posts · What’s Kano Up To?",
    "posts.metaDescription":
      "Kano's posts on X and bilibili since 2010, by month and by account.",
    "posts.skip": "Skip to the posts",
    "posts.title": "Every post",
    "posts.months": "Browse by month",
    "posts.allAccounts": "All accounts",
    "posts.newer": "Newer posts",
    "posts.loadMore": "Load earlier posts",
    "posts.empty": "No stored posts",
    "posts.emptyReplies": "No stored replies",
    "posts.emptyReposts": "No stored reposts",
    "posts.kinds": "Post types",
    "posts.kind.post": "Posts",
    "posts.kind.reply": "Replies",
    "posts.kind.repost": "Reposts",
    "posts.kind.all": "All",
    "posts.replyingTo": ({ handle }: { handle: any }) =>
      `Replying to ${handle}`,
    "posts.replyingToPost": "Replying to a post",
    "posts.reposted": ({ account }: { account: any }) => `${account} reposted`,
    "posts.repostedCount": ({ account, count }: { account: any; count: any }) =>
      `${account} reposted ${count} posts`,
    "posts.showMore": ({ count }: { count: any }) => `Show ${count} more`,
    "posts.showFewer": "Show fewer",
    "posts.openStatus": ({ name }: { name: any }) => `Open ${name}’s post on X`,
    "posts.repostDeletedOnX": "Repost deleted from X",
  },
}

export const postsMessages = {
  "zh-CN": { ...postMessages["zh-CN"], ...pageMessages["zh-CN"] },
  ja: { ...postMessages.ja, ...pageMessages.ja },
  en: { ...postMessages.en, ...pageMessages.en },
}
