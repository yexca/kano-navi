import assert from "node:assert/strict"
import test from "node:test"

import { groupByYear, kanoTracks, yearBars } from "../src/works/content.ts"

test("the year rail keeps years the filters empty and scales to the busiest", () => {
  const all = [
    { date: "2021-03-01" },
    { date: "2021-01-01" },
    { date: "2019-05-01" },
    { date: "2018-02-01" },
    { date: "2018-01-01" },
    { date: "2018-01-02" },
    { date: "2018-04-01" },
  ]
  const shown = groupByYear([all[0], all[3], all[4], all[5], all[6]])
  assert.deepEqual(yearBars(all, shown, "newest"), [
    { year: "2021", count: 1, share: 0.25 },
    { year: "2019", count: 0, share: 0 },
    { year: "2018", count: 4, share: 1 },
  ])
  assert.deepEqual(
    yearBars(all, shown, "oldest").map((bar) => bar.year),
    ["2018", "2019", "2021"],
  )
  assert.deepEqual(yearBars([], [], "newest"), [])
})

test("a release's line leads with the track a search names", () => {
  const tracks = [
    { title: "rain", credit: "first circle", kano: true },
    { title: "sun", credit: "second circle", kano: false },
    { title: "snow", credit: "third circle", kano: true },
  ]
  const titles = (query: string) =>
    kanoTracks(tracks, query).map((track) => track.title)
  assert.deepEqual(titles(""), ["rain", "snow"])
  assert.deepEqual(titles("snow"), ["snow", "rain"])
  assert.deepEqual(titles("third"), ["snow", "rain"])
  // A search the title or the label matched leaves the album's order.
  assert.deepEqual(titles("album"), ["rain", "snow"])
})
