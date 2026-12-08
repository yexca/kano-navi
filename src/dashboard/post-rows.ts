/** The board lists at least this many posts, and two rows' worth when wider. */
export const POST_WALL_MIN = 6

/** A single-column wall, as on phones, lists this many posts. */
export const POST_WALL_ONE_COLUMN = 3

/** A wider wall lists at most this many posts per column. */
export const POST_WALL_MAX_PER_COLUMN = 3

/**
 * How many of the available posts the wall lays out at a column count: one
 * column takes up to POST_WALL_ONE_COLUMN; wider walls up to three per
 * column, of which packPostWall shows those that fit.
 */
export function postWallCandidates(available: number, columns: number) {
  const width = Math.max(1, Math.floor(columns))
  const limit =
    width === 1 ? POST_WALL_ONE_COLUMN : width * POST_WALL_MAX_PER_COLUMN
  return Math.min(Math.max(0, available), limit)
}

/**
 * Where a packed post sits: its column, and its top edge and height in whole
 * pixels.
 */
export type PostWallPlace = { column: number; top: number; height: number }

/**
 * Later posts may fill a wall at least this tall, so a wall of short posts,
 * whose columns end level, still lists more of them.
 */
export const POST_WALL_MIN_HEIGHT = 560

export type PostWallPacking = {
  /** The column count the posts were packed into. */
  columns: number
  /** The places of the shown posts, newest first. */
  places: PostWallPlace[]
  /** The wall's height, its tallest column's. */
  height: number
}

/**
 * Packs posts of the given heights, newest first, into columns as a masonry:
 * each goes to the column that ends highest, the leftmost on a tie, so the
 * newest posts start the top row left to right. The first POST_WALL_MIN, or
 * two per column when wider, always show; later ones join while they end
 * within the tallest column or POST_WALL_MIN_HEIGHT, whichever is lower down,
 * so a wall of short posts lists more of them, up to the candidates, and
 * stops at the first that would stand out below.
 */
export function packPostWall(
  heights: number[],
  columns: number,
  gap: number,
): PostWallPacking {
  const width = Math.max(1, Math.floor(columns))
  const base = Math.min(heights.length, Math.max(POST_WALL_MIN, width * 2))
  const ends: number[] = Array.from({ length: width }, () => 0)
  const places: PostWallPlace[] = []
  const shortest = () => ends.indexOf(Math.min(...ends))
  const topOf = (column: number) => (ends[column] ? ends[column] + gap : 0)
  const place = (index: number, limit = Infinity) => {
    const column = shortest()
    const top = topOf(column)
    const height = Math.ceil(heights[index])
    if (top + height > limit) return false
    places.push({ column, top, height })
    ends[column] = top + height
    return true
  }
  for (let index = 0; index < base; index++) place(index)
  const limit = Math.max(POST_WALL_MIN_HEIGHT, ...ends)
  for (let index = base; index < heights.length; index++) {
    if (!place(index, limit)) break
  }
  return { columns: width, places, height: Math.max(0, ...ends) }
}
