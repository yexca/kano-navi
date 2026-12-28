import type { Translator } from "@/types"
import { eventStatusCode } from "@/lib/event-text"
import {
  intlLocale,
  toDate,
  tokyoClock,
  tokyoDay,
  tokyoFormatter,
} from "@/lib/tokyo-time"

// All operator times are shown in Japan time, whatever the browser zone, and
// every date as YYYY-MM-DD.
const relativeFormatters = new Map<string, Intl.RelativeTimeFormat>()

export function formatTime(value: string | null | undefined, locale: string) {
  const date = toDate(value)
  return date
    ? tokyoFormatter(locale, {
        hour: "2-digit",
        minute: "2-digit",
        hourCycle: "h23",
      }).format(date)
    : ""
}

/** A stored Japan date (YYYY-MM-DD) shown as is, with its weekday. */
export function formatDay(day: string | null | undefined, locale: string) {
  if (!day || !/^\d{4}-\d{2}-\d{2}$/u.test(day)) return day || ""
  return `${day} ${formatWeekday(day, locale)}`
}

/** A stored Japan date's short weekday name. */
export function formatWeekday(day: string, locale: string) {
  return tokyoFormatter(locale, { weekday: "short" }).format(
    new Date(`${day}T12:00:00+09:00`),
  )
}

/** The month and year of a stored Japan date. */
export function formatMonth(day: string, locale: string) {
  return tokyoFormatter(locale, { year: "numeric", month: "long" }).format(
    new Date(`${day}T12:00:00+09:00`),
  )
}

export function formatRelative(
  value: string | null | undefined,
  locale: string,
  now = Date.now(),
) {
  const date = toDate(value)
  if (!date) return ""
  let relative = relativeFormatters.get(locale)
  if (!relative) {
    relative = new Intl.RelativeTimeFormat(intlLocale(locale), {
      numeric: "auto",
      style: "short",
    })
    relativeFormatters.set(locale, relative)
  }
  const seconds = Math.round((date.getTime() - now) / 1000)
  for (const [unit, size] of [
    ["day", 86_400],
    ["hour", 3_600],
    ["minute", 60],
  ] as [Intl.RelativeTimeFormatUnit, number][]) {
    if (Math.abs(seconds) >= size)
      return relative.format(Math.round(seconds / size), unit)
  }
  return relative.format(0, "minute")
}

export function formatDuration(
  startedAt: string | null | undefined,
  finishedAt: string | null | undefined,
) {
  const start = Date.parse(startedAt || "")
  const end = finishedAt ? Date.parse(finishedAt) : Date.now()
  if (Number.isNaN(start) || Number.isNaN(end)) return ""
  const seconds = Math.max(0, Math.round((end - start) / 1000))
  if (seconds < 60) return `${seconds}s`
  return `${Math.floor(seconds / 60)}m ${String(seconds % 60).padStart(2, "0")}s`
}

/** A stored code's label, or the code itself when the console has none. */
function codeLabel(prefix: string, code: string, t: Translator) {
  const key = `${prefix}.${code}`
  const text = t(key)
  return text === key ? code : text
}

/** A video's kind in words. */
export const videoKindLabel = (kind: string, t: Translator) =>
  codeLabel("admin.videos.kindName", kind, t)

/** A video's content tag in words. */
export const videoTagLabel = (tag: string, t: Translator) =>
  codeLabel("admin.videos.tagName", tag, t)

export function formatInterval(minutes: number, t: Translator) {
  if (minutes % 1440 === 0)
    return t("admin.interval.days", { count: minutes / 1440 })
  if (minutes % 60 === 0)
    return t("admin.interval.hours", { count: minutes / 60 })
  return t("admin.interval.minutes", { count: minutes })
}

/** Today's date in Japan time as YYYY-MM-DD. */
export function japanToday(now = new Date()) {
  return japanDay(now.toISOString())
}

/** An ISO instant as its Japan date "YYYY-MM-DD". */
export function japanDay(value: string | null | undefined) {
  return tokyoDay(value)
}

/** An ISO instant as the Japan wall-clock time "HH:mm". */
export function japanClock(value: string | null | undefined) {
  return tokyoClock(value)
}

/** An ISO instant as its Japan date and time "YYYY-MM-DD HH:mm". */
export function japanStamp(value: string | null | undefined) {
  const day = japanDay(value)
  return day ? `${day} ${japanClock(value)}` : ""
}

/** Combine a Japan date and wall-clock time into an ISO instant. */
export function japanInstant(day: string, clock: string) {
  if (!day || !clock) return ""
  return `${day}T${clock}:00+09:00`
}

const tones: Record<string, string> = {
  running: "running",
  queued: "running",
  pending: "neutral",
  completed: "success",
  succeeded: "success",
  success: "success",
  processed: "success",
  schedule: "success",
  partial: "warning",
  skipped: "neutral",
  dismissed: "neutral",
  uncertain: "warning",
  never: "neutral",
  unreviewed: "neutral",
  not_schedule: "neutral",
  failed: "danger",
  blocked: "danger",
  cancelled: "danger",
}

/** Normalize run, step, model and review statuses to one tone vocabulary. */
export function statusTone(status: string | null | undefined): any {
  return tones[String(status || "").toLowerCase()] || "neutral"
}

export function statusLabel(status: string | null | undefined, t: Translator) {
  const value = String(status || "").toLowerCase()
  return value in tones ? t(`admin.status.${value}`) : t("admin.status.unknown")
}

/** An event's stored status: a translated code, or the operator's note. */
export function eventStatusLabel(status: string, t: Translator) {
  const code = eventStatusCode(status)
  return code ? t(`admin.event.status.${code}`) : status
}
