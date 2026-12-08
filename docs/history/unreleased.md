# Unreleased

<details>
<summary><strong>Upgrade notes</strong></summary>

- Startup adds `x_reposts.upstream_deleted_at` and
  `x_statuses.upstream_deleted_at`; no row changes.
  `kano-go x-archive import` writes the archive's deletion marks of reposts
  and referenced statuses into them where the board has none, and its
  summary adds the reposts newly marked deleted upstream.
- Public post items, in the post archive and MCP, add `deletedOnX: true` to
  a repost item, its `status`, a `replyTo` parent and an `ownReposts` entry
  X no longer has. Reposts X no longer has, or of a status it no longer has,
  follow `posts_show_deleted`.

</details>

<details>
<summary><strong>Public pages</strong></summary>

- A short post of words alone on Recent Posts uses the same type as every
  other post.
- Reposts undone on X, from deleted accounts or of deleted posts stay out of
  Posts unless the site shows deleted posts; then they carry the **Deleted**
  mark. A deleted post a reply answers carries the mark too, and a deleted
  post no longer links to X.

</details>
