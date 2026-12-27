import type { Run } from "@/admin/types"

/** The answer to a request that starts a run when the queue is free. */
export interface StartedRun {
  run: Run | null
  /** The queue was busy with run; the request waits for the next one. */
  busy: boolean
}

export interface PostReprocessResult extends StartedRun {
  state: unknown
}

export interface PostsReprocessResult extends StartedRun {
  queued: number
}

export interface TranslationRequestResult extends StartedRun {
  queued: number
}

/** An action's success notice: a message key, or one its result decides. */
export type Notice<T> = string | ((result: T) => string)

export const noticeKey = <T>(notice: Notice<T>, result: T) =>
  typeof notice === "function" ? notice(result) : notice

/** The notice of a request that either started a run or waits for the next
 * one. */
export const runNotice =
  (started: string, waiting: string) =>
  ({ run, busy }: StartedRun) =>
    run && !busy ? started : waiting
