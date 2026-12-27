import {
  useId,
  useMemo,
  useState,
  type ReactNode,
  type SubmitEvent,
} from "react"
import {
  CalendarCheck,
  CalendarDays,
  CalendarRange,
  Check,
  CheckCircle2,
  ExternalLink,
  History,
  ImageOff,
  RotateCcw,
  Sparkles,
  TriangleAlert,
  X,
} from "lucide-react"

import { useAppSettings } from "@/app-settings"
import type { ViewProps } from "@/admin"
import { formatDay, japanStamp } from "@/admin/format"
import type { ScheduleDecision, ScheduleImage } from "@/admin/types"
import {
  Badge,
  Button,
  Empty,
  Facts,
  Field,
  Loading,
  Modal,
  Segmented,
  StatusBadge,
  type Tone,
} from "@/admin/ui"
import { useAdmin, useResource } from "@/admin/use-admin-data"

/** Whether the image waits in the Review queue, as the server decides. A
 * record without an image URL (mediaStatus "none") never does; the operator
 * can still label it. */
export function needsReview(image: ScheduleImage) {
  return image.needsReview
}

/** A label or check as status, reason and time on one line. */
function decisionText(
  decision: ScheduleDecision,
  t: ReturnType<typeof useAppSettings>["t"],
) {
  return [
    t(`admin.status.${decision.status}`),
    decision.reason,
    japanStamp(decision.at),
  ]
    .filter(Boolean)
    .join(" · ")
}

export function mediaLabel(image: ScheduleImage) {
  if (image.mediaStatus === "none")
    return image.periodBasis === "legacy" ? "noneLegacy" : "none"
  return ["pending", "failed"].includes(image.mediaStatus)
    ? image.mediaStatus
    : "missing"
}

/** The post that published an image: its time and wording, folded to a few
 * lines unless full. */
export function SourcePost({
  image,
  full = false,
}: {
  image: ScheduleImage
  full?: boolean
}) {
  const post = image.sourcePost
  if (!post) return null
  return (
    <blockquote className={`adm-source-post${full ? " is-full" : ""}`}>
      <time dateTime={post.publishedAt}>{japanStamp(post.publishedAt)}</time>
      <p>{post.text}</p>
    </blockquote>
  )
}

/** Correct an image's dates beside the image and its post, for reference.
 * With label, the reason of a schedule label, saving the dates also labels
 * the image: an undated one never reaches the board. */
function PeriodDialog({
  image,
  label,
  onClose,
}: {
  image: ScheduleImage
  label?: string
  onClose: (changed?: ScheduleImage) => void
}) {
  const { t } = useAppSettings()
  const { api, act } = useAdmin()
  const [start, setStart] = useState(image.periodStart || "")
  const [end, setEnd] = useState(image.periodEnd || "")
  const [reason, setReason] = useState(image.periodReason || label || "")
  const [busy, setBusy] = useState(false)
  const save = async (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault()
    setBusy(true)
    const dated = await act(
      () => api.setImagePeriod(image.id, start, end, reason),
      label ? undefined : "admin.notice.periodSaved",
    )
    // A label that fails leaves the image dated and still waiting for it.
    const labelled =
      dated && label
        ? await act(
            () => api.reviewImage(image.id, "schedule", reason),
            "admin.notice.imageReviewed",
          )
        : undefined
    setBusy(false)
    if (dated) onClose((labelled || dated).image)
  }
  return (
    <Modal
      open
      wide
      title={t("admin.review.periodTitle")}
      onClose={() => onClose()}
    >
      <div className="adm-period-reference">
        <a
          className="adm-period-image"
          href={image.previewUrl || undefined}
          target="_blank"
          rel="noreferrer"
        >
          {image.previewUrl ? (
            <img src={image.previewUrl} alt={image.alt || ""} />
          ) : (
            <span>
              <ImageOff aria-hidden />
              {t(`admin.review.media.${mediaLabel(image)}`)}
            </span>
          )}
        </a>
        <div className="adm-period-post">
          {image.sourceUrl ? (
            <a
              className="adm-link"
              href={image.sourceUrl}
              target="_blank"
              rel="noreferrer"
            >
              {image.sourceAccount
                ? `@${image.sourceAccount}`
                : t("admin.review.sourcePost")}
              <ExternalLink aria-hidden />
            </a>
          ) : null}
          <SourcePost image={image} full />
        </div>
      </div>
      <form className="adm-form" onSubmit={save}>
        <p className="adm-muted">{t("admin.review.periodHint")}</p>
        <div className="adm-form-row">
          <Field label={t("admin.review.periodStart")}>
            <input
              type="date"
              value={start}
              onChange={(e) => setStart(e.target.value)}
              required
            />
          </Field>
          <Field label={t("admin.review.periodEnd")}>
            <input
              type="date"
              value={end}
              min={start}
              onChange={(e) => setEnd(e.target.value)}
              required
            />
          </Field>
        </div>
        <Field label={t("admin.review.reason")}>
          <input
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            maxLength={500}
            required
          />
        </Field>
        <div className="adm-form-actions">
          <Button onClick={() => onClose()}>{t("admin.action.cancel")}</Button>
          <Button type="submit" variant="primary" busy={busy}>
            {t(label ? "admin.review.isSchedule" : "admin.action.save")}
          </Button>
        </div>
      </form>
    </Modal>
  )
}

/** The board lists an approved image by its dates, so one without them
 * stays off it. */
function onBoard(image: ScheduleImage) {
  return image.approved && Boolean(image.periodStart)
}

/** Where an image stands, as the colour of its card's edge. */
function imageTone(image: ScheduleImage): Tone {
  if (needsReview(image)) return "honey"
  if (onBoard(image)) return "leaf"
  return image.manualStatus === "not_schedule" ? "neutral" : "sky"
}

/** A model's confidence as a short bar beside the percentage. */
export function ConfidenceMeter({
  value,
  tone,
}: {
  value: number
  tone: Tone
}) {
  const percent = Math.round(value * 100)
  return (
    <span className={`adm-confidence adm-tone-${tone}`}>
      <span className="adm-confidence-bar" aria-hidden>
        <i style={{ width: `${percent}%` }} />
      </span>
      <strong>{percent}%</strong>
    </span>
  )
}

/** One schedule image as a decision card: the model's verdict, the covered
 * dates and the operator's label. The Review queue lists those that need a
 * decision and the Schedule page's list all of them. With navigate, a dated
 * card opens its week on the Schedule calendar. */
export function ImageCard({
  image,
  onChanged,
  navigate,
}: {
  image: ScheduleImage
  onChanged: (image: ScheduleImage) => void
  navigate?: ViewProps["navigate"]
}) {
  const { t, locale } = useAppSettings()
  const { api, act } = useAdmin()
  const [reason, setReason] = useState("")
  const [busy, setBusy] = useState("")
  const [editing, setEditing] = useState<"" | "period" | "schedule">("")
  const reasonId = useId()
  const noImage = image.mediaStatus === "none"
  const reasonFor = (status: string) =>
    reason.trim() || t(`admin.review.defaultReason.${status}`)
  const review = async (status: string) => {
    setBusy(status)
    const result = await act(
      () => api.reviewImage(image.id, status, reasonFor(status)),
      "admin.notice.imageReviewed",
    )
    setBusy("")
    if (result) {
      setReason("")
      onChanged(result.image)
    }
  }
  const tone = imageTone(image)
  return (
    <article className={`adm-decision adm-tone-${tone}`}>
      <a
        className="adm-decision-media"
        href={image.previewUrl || undefined}
        target="_blank"
        rel="noreferrer"
      >
        {image.previewUrl ? (
          <img src={image.previewUrl} alt={image.alt || ""} loading="lazy" />
        ) : (
          <span>
            <ImageOff aria-hidden />
            {t(`admin.review.media.${mediaLabel(image)}`)}
          </span>
        )}
      </a>
      <div className="adm-decision-body">
        <header className="adm-decision-head">
          <div className="adm-chip-row">
            <StatusBadge status={image.effectiveStatus} />
            {onBoard(image) ? (
              <Badge tone="leaf" icon={Check}>
                {t("admin.review.approved")}
              </Badge>
            ) : null}
            {image.manualStatus !== "unreviewed" ? (
              <Badge tone="sky">{t("admin.review.manualLabel")}</Badge>
            ) : null}
            {image.previousDecision ? (
              <Badge tone="honey" icon={History}>
                {t("admin.review.imageChanged")}
              </Badge>
            ) : null}
            {!image.sourceMatchesBoard ? (
              <Badge tone="honey" icon={TriangleAlert}>
                {t("admin.review.textMismatch")}
              </Badge>
            ) : null}
          </div>
          {image.sourceUrl ? (
            <a
              className="adm-link"
              href={image.sourceUrl}
              target="_blank"
              rel="noreferrer"
            >
              {image.sourceAccount
                ? `@${image.sourceAccount}`
                : t("admin.review.sourcePost")}
              <ExternalLink aria-hidden />
            </a>
          ) : image.sourceAccount ? (
            <span className="adm-muted">@{image.sourceAccount}</span>
          ) : null}
        </header>
        <SourcePost image={image} />
        <section className="adm-verdict">
          <div className="adm-verdict-head">
            <span className="adm-verdict-label">
              <Sparkles aria-hidden />
              {t("admin.review.model")}
            </span>
            <strong>
              {noImage
                ? t("admin.review.media.none")
                : image.llmCheckedAt
                  ? t(`admin.status.${image.llmStatus}`)
                  : t("admin.review.notChecked")}
            </strong>
            {!noImage && image.llmConfidence != null ? (
              <ConfidenceMeter value={image.llmConfidence} tone={tone} />
            ) : null}
          </div>
          {noImage ? (
            image.manualStatus === "unreviewed" ? (
              <p className="adm-muted">{t("admin.review.noImageHint")}</p>
            ) : null
          ) : image.llmReason ? (
            <p className="adm-verdict-reason">{image.llmReason}</p>
          ) : null}
          {image.llmText ? (
            <div className="adm-verdict-text">
              <strong>{t("admin.review.extractedText")}</strong>
              <pre>{image.llmText}</pre>
            </div>
          ) : null}
          {image.manualReason ? (
            <p className="adm-quote is-manual">{image.manualReason}</p>
          ) : null}
        </section>
        <Facts
          items={[
            [
              t("admin.review.period"),
              image.periodStart ? (
                <>
                  {`${formatDay(image.periodStart, locale)} – ${formatDay(image.periodEnd, locale)}`}
                  {image.periodBasis === "manual" ? (
                    <Badge tone="sky">{t("admin.review.periodManual")}</Badge>
                  ) : image.periodBasis === "events" ? (
                    <Badge tone="neutral">
                      {t("admin.review.periodEvents")}
                    </Badge>
                  ) : null}
                </>
              ) : null,
            ],
            [t("admin.review.checked"), japanStamp(image.llmCheckedAt) || null],
            ...(image.lastCheck
              ? [
                  [
                    t("admin.review.lastCheck"),
                    decisionText(image.lastCheck, t),
                  ] as [string, string],
                ]
              : []),
            ...(image.previousDecision
              ? [
                  [
                    t("admin.review.previousDecision"),
                    decisionText(image.previousDecision, t),
                  ] as [string, string],
                ]
              : []),
          ]}
        />
        <footer className="adm-decision-bar">
          <label className="adm-visually-hidden" htmlFor={reasonId}>
            {t("admin.review.reason")}
          </label>
          <input
            id={reasonId}
            value={reason}
            onChange={(event) => setReason(event.target.value)}
            placeholder={t("admin.review.reasonPlaceholder")}
            maxLength={500}
          />
          <div className="adm-actions">
            <Button
              size="sm"
              variant="primary"
              icon={CalendarCheck}
              busy={busy === "schedule"}
              onClick={() =>
                image.periodStart ? review("schedule") : setEditing("schedule")
              }
            >
              {t("admin.review.isSchedule")}
            </Button>
            <Button
              size="sm"
              icon={X}
              busy={busy === "not_schedule"}
              onClick={() => review("not_schedule")}
            >
              {t("admin.review.notSchedule")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              icon={CalendarRange}
              onClick={() => setEditing("period")}
            >
              {t("admin.review.fixPeriod")}
            </Button>
            {navigate && image.periodStart ? (
              <Button
                size="sm"
                variant="ghost"
                icon={CalendarDays}
                onClick={() => navigate("schedule", image.periodStart!)}
              >
                {t("admin.review.showWeek")}
              </Button>
            ) : null}
            {image.manualStatus !== "unreviewed" ? (
              <Button
                size="sm"
                variant="ghost"
                icon={RotateCcw}
                busy={busy === "unreviewed"}
                onClick={() => review("unreviewed")}
              >
                {t("admin.review.clearLabel")}
              </Button>
            ) : null}
          </div>
        </footer>
      </div>
      {editing ? (
        <PeriodDialog
          image={image}
          label={editing === "schedule" ? reasonFor("schedule") : undefined}
          onClose={(changed) => {
            setEditing("")
            if (!changed) return
            if (editing === "schedule" && changed.manualStatus === "schedule")
              setReason("")
            onChanged(changed)
          }}
        />
      ) : null}
    </article>
  )
}

type ImageFilter = "active" | "approved" | "undated" | "rejected"

/** Active is every image an operator has not labelled Not a schedule;
 * those wait under Rejected, where the label can be cleared. Undated are
 * those without covered dates, which the calendar cannot show. */
function matches(image: ScheduleImage, filter: ImageFilter) {
  if (filter === "approved") return image.approved
  if (filter === "undated") return !image.periodStart
  const rejected = image.manualStatus === "not_schedule"
  return filter === "rejected" ? rejected : !rejected
}

/**
 * The newest stored schedule images under the first of the filters, or
 * those whose period overlaps range; more than one filter shows them as
 * tabs, Undated with its count. A card that leaves the filter after a
 * decision leaves the list, and the overview's review count reads again.
 */
export function ScheduleImageList({
  filters,
  actions,
  range,
  empty = "admin.schedule.images.empty",
  navigate,
}: {
  filters: ImageFilter[]
  actions?: ReactNode
  range?: { from: string; to: string }
  /** The message key when no image matches. */
  empty?: string
  navigate?: ViewProps["navigate"]
}) {
  const { t } = useAppSettings()
  const { api, refreshOverview } = useAdmin()
  const [filter, setFilter] = useState(filters[0])
  const images = useResource(
    () => api.scheduleImages(range),
    [range?.from, range?.to],
  )
  const items = useMemo(() => images.data?.items || [], [images.data])
  const visible = useMemo(
    () => items.filter((image) => matches(image, filter)),
    [items, filter],
  )
  if (!images.data) return <Loading />
  return (
    <>
      {filters.length > 1 || actions ? (
        <div className="adm-toolbar">
          {filters.length > 1 ? (
            <Segmented
              label={t("admin.review.filter")}
              value={filter}
              onChange={setFilter}
              options={filters.map((value) => ({
                value,
                label: t(`admin.review.filter.${value}`),
                count:
                  value === "undated"
                    ? items.filter((image) => matches(image, value)).length ||
                      undefined
                    : undefined,
              }))}
            />
          ) : (
            <span />
          )}
          {actions}
        </div>
      ) : null}
      {visible.length ? (
        <div className="adm-decision-list">
          {visible.map((image) => (
            <ImageCard
              key={image.id}
              image={image}
              navigate={navigate}
              onChanged={(next) => {
                images.setData({
                  items: items.map((item) =>
                    item.id === next.id ? next : item,
                  ),
                })
                void refreshOverview().catch(() => {})
              }}
            />
          ))}
        </div>
      ) : (
        <Empty icon={CheckCircle2} title={t(empty)} />
      )}
    </>
  )
}
