import { ChevronDown } from "lucide-react"

import { japanToday } from "@/dashboard/format"

/*
 * What holds the posts page's places while its first reads load. Each
 * stand-in takes the class names of the part it stands for, with bars in
 * place of its words, so both keep the same sizes.
 */

/** The year the rail's stand-in map starts from, the archive's first. */
const FIRST_YEAR = 2010
/** The stand-in account cards under All. */
const ACCOUNTS = [0, 1, 2, 3]

/** A bar in place of words, as tall as a line of the text around it. */
function Bar({ width }: { width: string }) {
  return (
    <span className="posts-skeleton-bar" style={{ width }}>
      {"\u00a0"}
    </span>
  )
}

function Portrait() {
  return <span className="is-avatar posts-skeleton-portrait" />
}

function AccountCardSkeleton({ all = false }: { all?: boolean }) {
  return (
    <div className={`posts-account${all ? " is-all" : ""}`}>
      {all ? null : <Portrait />}
      <span className="posts-account-text">
        <span className="posts-account-name">
          <Bar width="5.5em" />
        </span>
        <span className="posts-account-meta">
          <span>
            <Bar width="9ch" />
          </span>
          <span>
            <Bar width="5ch" />
          </span>
        </span>
      </span>
    </div>
  )
}

/** The wide windows' rail before the month index: account cards and a map. */
export function RailSkeleton() {
  const years = Math.max(1, japanToday().getFullYear() - FIRST_YEAR + 1)
  return (
    <div className="posts-rail is-skeleton" aria-hidden="true">
      <div className="posts-accounts is-rail">
        <AccountCardSkeleton all />
        {ACCOUNTS.map((index) => (
          <AccountCardSkeleton key={index} />
        ))}
      </div>
      <div className="posts-map">
        <div className="posts-map-names">{"\u00a0"}</div>
        <div className="posts-map-years">
          {Array.from({ length: years }, (_, year) => (
            <div key={year} className="posts-map-year">
              <span className="posts-map-label">
                <Bar width="4ch" />
              </span>
              {Array.from({ length: 12 }, (_, month) => (
                <span key={month} className="posts-map-cell" />
              ))}
              <span className="posts-map-total">
                <Bar width="3ch" />
              </span>
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

/** The narrower windows' account button before the month index. */
export function AccountMenuSkeleton({ chosen }: { chosen: boolean }) {
  return (
    <span className="posts-account-trigger is-skeleton" aria-hidden="true">
      <span className="posts-account-faces">
        {(chosen ? [0] : [0, 1, 2]).map((index) => (
          <span key={index} className="posts-account-face">
            <Portrait />
          </span>
        ))}
      </span>
      <ChevronDown />
    </span>
  )
}

/**
 * The stand-in days, each post by the widths of its wording's lines and
 * whether a picture follows, varied so they read as posts of different
 * lengths.
 */
const DAYS: { lines: string[]; media?: boolean }[][] = [
  [{ lines: ["96%", "92%", "38%"] }, { lines: ["64%"] }],
  [{ lines: ["94%", "52%"] }],
  [{ lines: ["58%", "76%"], media: true }],
]

function PostSkeleton({ lines, media }: { lines: string[]; media?: boolean }) {
  return (
    <div className="posts-block">
      <div className="post-note">
        <div className="post-note-head">
          <Portrait />
          <Bar width="6em" />
          <Bar width="2.5em" />
        </div>
        <div className="post-note-text">
          {lines.map((width, index) => (
            <div key={index}>
              <Bar width={width} />
            </div>
          ))}
        </div>
        {media ? <span className="posts-skeleton-media" /> : null}
        <div className="post-engagement">
          <Bar width="3em" />
          <Bar width="3em" />
          <Bar width="3em" />
        </div>
      </div>
    </div>
  )
}

/** A page of the timeline on its way: a few days of posts. */
export function TimelineSkeleton() {
  return (
    <div className="posts-month is-skeleton" aria-hidden="true">
      {DAYS.map((posts, day) => (
        <div key={day} className="posts-day">
          <div className="posts-day-date">
            <span className="posts-day-number">
              <Bar width="1em" />
            </span>
            <span className="posts-day-weekday">
              <Bar width="2em" />
            </span>
          </div>
          <div className="posts-day-list">
            {posts.map((post, index) => (
              <PostSkeleton key={index} {...post} />
            ))}
          </div>
        </div>
      ))}
    </div>
  )
}
