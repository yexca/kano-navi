import assert from "node:assert/strict"
import test from "node:test"
import { packPostWall, postWallCandidates } from "../src/dashboard/post-rows.ts"

test("the post wall lays out three posts in one column, else three per column", () => {
  const cases: [columns: number, available: number, laid: number][] = [
    [1, 9, 3],
    [1, 2, 2],
    [1, 0, 0],
    [2, 9, 6],
    [2, 5, 5],
    [3, 12, 9],
    [3, 7, 7],
    [4, 20, 12],
  ]
  for (const [columns, available, laid] of cases) {
    assert.equal(
      postWallCandidates(available, columns),
      laid,
      `${available} posts in ${columns} columns`,
    )
  }
})

test("the newest posts start the top row left to right, then fill the column that ends highest", () => {
  const packing = packPostWall([100, 300, 60, 60, 200, 80], 3, 16)
  assert.deepEqual(
    packing.places.map(({ column, top }) => [column, top]),
    [
      [0, 0],
      [1, 0],
      [2, 0],
      [2, 76],
      [0, 116],
      [2, 152],
    ],
  )
  assert.equal(packing.height, 316)
})

test("the wall always shows six posts, or two per column when wider", () => {
  assert.equal(packPostWall([900, 10, 10, 10, 10, 10], 3, 16).places.length, 6)
  assert.equal(packPostWall(Array(8).fill(50), 4, 16).places.length, 8)
  assert.equal(packPostWall([40, 40], 3, 16).places.length, 2)
})

test("later posts join while they end within the tallest column and stop at the first that would not", () => {
  // Two short columns beside a tall one take the next short posts.
  const filled = packPostWall([400, 60, 60, 60, 60, 60, 60, 60, 60], 3, 16)
  assert.equal(filled.places.length, 9)
  assert.equal(filled.height, 400)
  // A tall eighth post stops the wall even if a ninth would fit.
  const stopped = packPostWall([400, 60, 60, 60, 60, 60, 60, 500, 60], 3, 16)
  assert.equal(stopped.places.length, 7)
  // An even wall of tall posts takes no more.
  const even = packPostWall(Array(9).fill(300), 3, 16)
  assert.equal(even.places.length, 6)
})

test("a wall of short posts fills up to the minimum height though its columns end level", () => {
  const short = packPostWall(Array(9).fill(120), 3, 16)
  assert.equal(short.places.length, 9)
  assert.equal(short.height, 3 * 120 + 2 * 16)
  // Past the minimum height, a level wall stops.
  assert.equal(packPostWall(Array(9).fill(200), 3, 16).places.length, 6)
})

test("pixel heights round up so packed posts never overlap", () => {
  const packing = packPostWall([10.2, 10.2, 10.2, 10.2], 2, 16)
  assert.deepEqual(packing.places[2], { column: 0, top: 27, height: 11 })
})
