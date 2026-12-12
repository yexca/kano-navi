# Unreleased

<details>
<summary><strong>Public pages</strong></summary>

- Works filters count what each choice would show with the search and the
  other filters applied, so the separate result count under them is gone.
  A section's choices share one outlined track, and the Uploads narrowings
  (Not on an album, Members only, Deleted) sit below it as check boxes with
  a **Clear** that resets the filters and the search.
- The post archive offers an archive-only account only while it lists
  something of the account's, so an account whose posts X no longer has gets
  no empty card while those posts are hidden.
- The All view's Shorts rail on phones holds four cards instead of six.

</details>

<details>
<summary><strong>Runtime and development</strong></summary>

- `kano-go x-archive import` adds the archive's machine translations to the
  locales the board has none for, and `-keep-stored` leaves the posts and
  reposts the board already stores as they are.
- The backend and the release image build with Go 1.26.12, which fixes
  `net/http` CPU exhaustion in HTTP/2 trailer handling (GO-2026-7052) and
  IDNA processing (GO-2026-7051), and HTTP/2 connections through an HTTPS
  proxy being pooled under the target's authority (GO-2026-7049).

</details>
