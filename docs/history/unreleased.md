# Unreleased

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
