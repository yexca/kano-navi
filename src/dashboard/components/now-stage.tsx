import type { ComponentType, ReactNode } from "react"
import type { Dashboard, Locale, Profile, Translator } from "@/types"
import {
  ArrowUpRight,
  BadgeCheck,
  CalendarDays,
  MessageSquare,
  Play,
  Radio,
  ShoppingBag,
  Sparkles,
} from "lucide-react"

import { FallbackImage } from "@/components/fallback-image"
import {
  BilibiliLogo,
  ExternalLink,
  followCardLink,
  XLogo,
  YouTubeLogo,
} from "@/site/links"
import { eventDetailText } from "@/lib/event-text"
import {
  confirmedLiveStatus,
  countdownParts,
  eventIsManual,
  eventKinds,
  eventTagKey,
  formatJapanDay,
  formatJapanTime,
  formatRelative,
  formatStamp,
  formatVisitorTime,
  japanDateParts,
  videoFormLabel,
  videoTag,
  videoTagLabel,
  visitorIsInJapan,
  eventLinks,
  eventPlatforms,
  eventShowsPlatformLinks,
  type VideoTag,
} from "../format"
import {
  pickCompanion,
  pickSpotlight,
  spotlightIsLive,
  spotlightIsOngoing,
} from "../spotlight"
import type { SyncSource, SyncState } from "../freshness"
import {
  videoIsGone,
  videoLinks,
  videoPlatforms,
  type VideoLink,
} from "../video-groups"
import {
  EventTagIcon,
  MembersChip,
  VideoAvailabilityChip,
  VideoTagChip,
} from "./event-tag"
import { fallbackProfile } from "../content"
import { profileLinks } from "../profile-links"
import { TicketImage } from "./media-image"
import { PlatformBadge, PlatformLinks } from "./platform-links"
import type { SalePlacement } from "./sale-strip"
import { TranslatedTitle } from "./translated-title"

/** Each source's mark and brand name; the shop has neither, so its name is
 * translated (sync.source.shop). */
const SOURCES: Record<
  SyncSource,
  {
    name: string | null
    Icon: ComponentType<{ "aria-hidden"?: "true" }>
  }
> = {
  x: { name: "X", Icon: XLogo },
  youtube: { name: "YouTube", Icon: YouTubeLogo },
  bilibili: { name: "bilibili", Icon: BilibiliLogo },
  shop: { name: null, Icon: ShoppingBag },
}

/**
 * A ticket's platform links: a video's, with the other platforms of an
 * entry of the same broadcast, or an entry's. A live platform leads.
 */
function ticketLinks(item: SpotlightItem, locale: Locale): VideoLink[] {
  if (!item.video) {
    if (!item.event) return []
    const links = eventLinks(item.event, locale)
    return eventShowsPlatformLinks(item.event, links) ? links : []
  }
  // The video's own link is marked while the probe confirms it live.
  const live = confirmedLiveStatus(item.video) === "live"
  const links: VideoLink[] = [
    ...videoLinks(item.video, locale).map((link) =>
      live && link.url === item.video?.url ? { ...link, live } : link,
    ),
    ...(item.extraLinks || []),
  ]
  const lead = links.findIndex((link) => link.live)
  if (lead <= 0) return links
  return [links[lead], ...links.slice(0, lead), ...links.slice(lead + 1)]
}

function dateOnlyParts(key: string, locale: Locale) {
  const [year, month, day] = key.split("-").map(Number)
  const date = new Date(Date.UTC(year, month - 1, day, 3))
  return japanDateParts(date.toISOString(), locale)
}

/**
 * The countdown under the stub, or with inline set the copy beside the time
 * that phones show instead; the stylesheet shows one of the two.
 */
function Countdown({
  time,
  now,
  t,
  inline = false,
}: {
  time: string
  now: number
  t: Translator
  inline?: boolean
}) {
  const parts = countdownParts(time, now)
  if (!parts || parts.past) return null
  const cells = parts.days
    ? [
        [parts.days, t("countdown.unitDays")],
        [parts.hours, t("countdown.unitHours")],
      ]
    : [
        [parts.hours, t("countdown.unitHours")],
        [parts.minutes, t("countdown.unitMinutes")],
      ]
  return (
    <span className={`ticket-countdown${inline ? " is-inline" : ""}`}>
      <span className="ticket-countdown-label">{t("spotlight.startsIn")}</span>
      <span className="ticket-countdown-cells">
        {cells.map(([value, unit]) => (
          <span key={unit} className="ticket-countdown-cell">
            <strong>{String(value).padStart(2, "0")}</strong>
            <small>{unit}</small>
          </span>
        ))}
      </span>
    </span>
  )
}

type SpotlightItem = NonNullable<ReturnType<typeof pickSpotlight>>

const platformNames: Record<string, string> = { bilibili: "bilibili" }
type Companion = NonNullable<ReturnType<typeof pickCompanion>>

function TicketHead({
  item,
  isLive,
  t,
}: {
  item: SpotlightItem
  isLive: boolean
  t: Translator
}) {
  const eventView = item.event ? eventKinds(item.event) : null
  const typeKey = eventView?.typeKey || null
  // The video's tag (which already follows its entry's label) or else the
  // entry's gameplay, talk or singing label outranks the form; a plain
  // stream or upload label says no more than the type already does.
  const label = eventView?.tag || null
  const entryWork = eventView?.work || false
  const videoActivity = item.video ? videoTag(item.video) : null
  const activity: VideoTag | null =
    videoActivity ??
    (label === "game" || label === "talk" || label === "song" ? label : null)
  const reservationOnAir = isLive && item.video?.view.phase === "upcoming"
  const tag = item.liveNow
    ? t("spotlight.liveNow", { platform: platformNames[item.liveNow.platform] })
    : item.video && videoActivity
      ? videoTagLabel(item.video, t)
      : activity
        ? t(eventTagKey(activity, entryWork))
        : // A reservation on air on another platform is a stream on air.
          (item.video &&
            (reservationOnAir
              ? t("event.type.stream")
              : videoFormLabel(item.video, t))) ||
          (typeKey
            ? t(typeKey)
            : eventDetailText(item.detail, t) || t("schedule.publicEvent"))
  // The projection says when a members-only entry keeps its members chip
  // beside its activity or video form, as the schedule does.
  const { membersChip } = item
  const manual = item.event ? eventIsManual(item.event) : false
  return (
    <span className="ticket-head">
      {isLive ? (
        <span className="ticket-onair">
          <Radio aria-hidden="true" />
          {t("spotlight.onAir")}
        </span>
      ) : (
        <span className="kicker">
          {t(
            spotlightIsOngoing(item)
              ? "spotlight.ongoing"
              : item.mode === "next"
                ? "spotlight.next"
                : "spotlight.latest",
          )}
        </span>
      )}
      <span className="tag tone-berry">
        {item.liveNow ? <BilibiliLogo aria-hidden="true" /> : null}
        {activity ? (
          <EventTagIcon
            tag={activity}
            work={
              videoActivity && item.video
                ? item.video.view.tagContext === "work"
                : entryWork
            }
          />
        ) : null}
        {tag}
      </span>
      {membersChip ? <MembersChip t={t} /> : null}
      {item.video ? <VideoAvailabilityChip video={item.video} t={t} /> : null}
      {item.event ? (
        <span className={`ticket-provenance${manual ? " is-manual" : ""}`}>
          {manual ? (
            <BadgeCheck aria-hidden="true" />
          ) : (
            <Sparkles aria-hidden="true" />
          )}
          {t(manual ? "schedule.sourceManual" : "schedule.sourceAutomatic")}
        </span>
      ) : null}
    </span>
  )
}

function TicketWhen({
  item,
  locale,
  now,
  t,
}: {
  item: SpotlightItem
  locale: Locale
  now: number
  t: Translator
}) {
  if (item.mode !== "next") {
    return (
      <span className="ticket-when">
        <small>{formatRelative(item.time, locale, now)}</small>
      </span>
    )
  }
  if (!item.time) {
    return (
      <span className="ticket-when">
        <strong>
          {item.dateOnly} · {t("common.pendingConfirmation")}
        </strong>
      </span>
    )
  }
  return (
    <span className="ticket-when">
      <strong>
        <span className="sr-only">{formatJapanDay(item.time, locale)} </span>
        {formatJapanTime(item.time)} {t("common.timezoneShort")}
      </strong>
      {!visitorIsInJapan() ? (
        <small>
          {t("spotlight.localTime", {
            time: formatVisitorTime(item.time, locale),
          })}
        </small>
      ) : null}
    </span>
  )
}

function DateBlock({ item, locale }: { item: SpotlightItem; locale: Locale }) {
  const parts = item.time
    ? japanDateParts(item.time, locale)
    : item.dateOnly
      ? dateOnlyParts(item.dateOnly, locale)
      : null
  if (!parts) return null
  return (
    <span className="ticket-date" aria-hidden="true">
      <small>{parts.month}</small>
      <strong>{parts.day}</strong>
      <small>{parts.weekday}</small>
    </span>
  )
}

/** A stream or video with artwork: the picture leads, the stub follows. */
function FullTicket({
  item,
  isLive,
  locale,
  now,
  t,
}: {
  item: SpotlightItem
  isLive: boolean
  locale: Locale
  now: number
  t: Translator
}) {
  const links = ticketLinks(item, locale)
  // A private or removed video has no page of its own left to open.
  const url =
    links[0]?.url || (item.video && videoIsGone(item.video) ? null : item.url)
  // An entry already under way has nothing left to count down to.
  const counting = item.mode === "next" && !isLive && !spotlightIsOngoing(item)
  return (
    <div
      className={`ticket is-${isLive ? "live" : item.mode}${item.thumbnailUrl ? " has-art" : ""}${url ? " link-card" : ""}`}
      onClick={url ? followCardLink : undefined}
    >
      <span
        className={`ticket-art${item.video && !url ? " is-closed" : ""}`}
        aria-hidden="true"
      >
        <TicketImage
          url={item.thumbnailUrl}
          sizes="(max-width: 960px) 100vw, 60vw"
        />
        <PlatformBadge
          platforms={
            item.video
              ? videoPlatforms(item.video, links)
              : item.event
                ? eventPlatforms(item.event)
                : []
          }
          members={
            item.video?.availability === "members" ||
            item.event?.eventType === "member"
          }
        />
        {item.link === "watch" ? (
          <span className="ticket-play">
            <Play fill="currentColor" />
          </span>
        ) : null}
      </span>
      <span className="ticket-stub">
        <TicketHead item={item} isLive={isLive} t={t} />
        <span className="ticket-body">
          {item.mode === "next" ? (
            <DateBlock item={item} locale={locale} />
          ) : null}
          <span className="ticket-copy">
            <TranslatedTitle
              className="ticket-title"
              title={item.title}
              translations={(item.video || item.event)?.translations}
              sourceLanguage={(item.video || item.event)?.sourceLanguage}
              href={url}
              t={t}
            />
            <span className="ticket-when-row">
              <TicketWhen item={item} locale={locale} now={now} t={t} />
              {counting && item.time ? (
                <Countdown time={item.time} now={now} t={t} inline />
              ) : null}
            </span>
            {links.length > (item.video ? 1 : 0) ? (
              <PlatformLinks
                links={links}
                title={item.title}
                variant="chip"
                t={t}
              />
            ) : null}
          </span>
        </span>
        {counting && item.time ? (
          <Countdown time={item.time} now={now} t={t} />
        ) : null}
        {isLive &&
        !item.liveNow &&
        !confirmedLiveStatus(item.event || item.video) ? (
          <span className="ticket-note">{t("spotlight.started")}</span>
        ) : null}
        {url ? (
          <span className="ticket-open">
            <span className="ticket-open-label">{t("spotlight.open")}</span>
            <ArrowUpRight aria-hidden="true" />
          </span>
        ) : null}
      </span>
    </div>
  )
}

/** A schedule entry without artwork: the date is the picture. */
function CompactTicket({
  item,
  isLive,
  locale,
  now,
  t,
}: {
  item: SpotlightItem
  isLive: boolean
  locale: Locale
  now: number
  t: Translator
}) {
  const links = ticketLinks(item, locale)
  // A video's ticket follows the platform that is live, as its links lead.
  const url = (item.video && links[0]?.url) || item.url
  const counting = !isLive && !spotlightIsOngoing(item)
  return (
    <div
      className={`ticket is-compact is-${isLive ? "live" : item.mode}${url ? " link-card" : ""}`}
      onClick={url ? followCardLink : undefined}
    >
      <span className="ticket-side">
        <DateBlock item={item} locale={locale} />
      </span>
      <span className="ticket-stub">
        <TicketHead item={item} isLive={isLive} t={t} />
        <span className="ticket-copy">
          <TranslatedTitle
            className="ticket-title"
            title={item.title}
            translations={(item.video || item.event)?.translations}
            sourceLanguage={(item.video || item.event)?.sourceLanguage}
            href={url}
            t={t}
          />
          <span className="ticket-when-row">
            <TicketWhen item={item} locale={locale} now={now} t={t} />
            {counting && item.time ? (
              <Countdown time={item.time} now={now} t={t} inline />
            ) : null}
          </span>
          {links.length > (item.video ? 1 : 0) ? (
            <PlatformLinks
              links={links}
              title={item.title}
              variant="chip"
              t={t}
            />
          ) : null}
        </span>
        {counting && item.time ? (
          <Countdown time={item.time} now={now} t={t} />
        ) : null}
        {isLive &&
        !item.liveNow &&
        !confirmedLiveStatus(item.event || item.video) ? (
          <span className="ticket-note">{t("spotlight.started")}</span>
        ) : null}
        {url ? (
          <span className="ticket-link">
            {item.link === "announcement" ? (
              <XLogo aria-hidden="true" />
            ) : item.link === "watch" ? (
              <Play fill="currentColor" aria-hidden="true" />
            ) : null}
            {t(
              item.link === "announcement"
                ? "spotlight.announcement"
                : item.link === "watch"
                  ? "spotlight.watch"
                  : "spotlight.open",
            )}
            <ArrowUpRight aria-hidden="true" />
          </span>
        ) : null}
      </span>
    </div>
  )
}

/** The latest video under a compact ticket. */
function LatestCard({
  companion,
  locale,
  now,
  t,
}: {
  companion: Companion
  locale: Locale
  now: number
  t: Translator
}) {
  const links = videoLinks(companion.video, locale)
  const companionForm = videoFormLabel(companion.video, t)
  return (
    <div className="latest-card link-card" onClick={followCardLink}>
      <span className="latest-card-art" aria-hidden="true">
        <TicketImage
          url={companion.thumbnailUrl}
          sizes="(max-width: 640px) 40vw, 240px"
          lazy
        />
        <PlatformBadge
          platforms={videoPlatforms(companion.video, links)}
          members={companion.video.availability === "members"}
        />
        <span className="latest-card-play">
          <Play fill="currentColor" />
        </span>
      </span>
      <span className="latest-card-copy">
        <span className="ticket-head">
          <span className="kicker">{t("spotlight.latest")}</span>
          {companionForm ? <span className="tag">{companionForm}</span> : null}
          <VideoTagChip video={companion.video} t={t} />
          <VideoAvailabilityChip video={companion.video} t={t} />
        </span>
        <TranslatedTitle
          className="latest-card-title"
          title={companion.title}
          translations={companion.video.translations}
          sourceLanguage={companion.video.sourceLanguage}
          href={links[0]?.url}
          t={t}
        />
        {companion.time ? (
          <small>{formatRelative(companion.time, locale, now)}</small>
        ) : null}
        {links.length > 1 ? (
          <PlatformLinks
            links={links}
            title={companion.title}
            variant="chip"
            t={t}
          />
        ) : null}
      </span>
      <ArrowUpRight className="latest-card-open" aria-hidden="true" />
    </div>
  )
}

/** The single most useful thing to know right now: what airs next. */
function NextTicket({
  summary,
  projection,
  liveNow,
  isLoading,
  isUnavailable,
  locale,
  now,
  t,
}: {
  summary: Dashboard["summary"]
  projection: Dashboard["projection"]
  liveNow: Dashboard["liveNow"]
  isLoading: boolean
  isUnavailable: boolean
  locale: Locale
  now: number
  t: Translator
}) {
  // The placeholder takes a full ticket's shape, the stage's usual one, so the
  // first snapshot fills it in place instead of resizing the stage.
  if (isLoading) {
    return (
      <div className="ticket is-loading has-art" aria-busy="true">
        <span className="ticket-art" aria-hidden="true" />
        <span className="ticket-stub" aria-hidden="true">
          <span className="ticket-placeholder is-head" />
          <span className="ticket-placeholder is-title" />
          <span className="ticket-placeholder is-when" />
        </span>
        <span className="sr-only">{t("common.loading")}</span>
      </div>
    )
  }
  const item = pickSpotlight(summary, liveNow, projection)
  if (!item) {
    return (
      <div className="ticket is-empty">
        <div className="ticket-stub">
          <p className="kicker">{t("spotlight.next")}</p>
          <p className="ticket-title">
            {t(isUnavailable ? "spotlight.unavailable" : "spotlight.none")}
          </p>
          {isUnavailable ? null : (
            <p className="ticket-note">{t("spotlight.noneHint")}</p>
          )}
        </div>
      </div>
    )
  }

  const isLive = spotlightIsLive(item)
  if (item.layout === "full") {
    return (
      <FullTicket item={item} isLive={isLive} locale={locale} now={now} t={t} />
    )
  }
  const companion = pickCompanion(summary, item, projection)
  return (
    <div className="stage-main">
      <CompactTicket
        item={item}
        isLive={isLive}
        locale={locale}
        now={now}
        t={t}
      />
      {companion ? (
        <LatestCard companion={companion} locale={locale} now={now} t={t} />
      ) : null}
    </div>
  )
}

/** The counts beside the profile; null when no snapshot could be read. */
type BoardCounts = { posts: number; upcomingEvents: number; videos: number }

function ProfileCard({
  profile,
  resources,
  counts,
  postWindowDays,
  videoWindowDays,
  syncState,
  t,
}: {
  profile: Profile
  resources: Dashboard["resources"]
  counts: BoardCounts | null
  postWindowDays: number
  videoWindowDays: number
  syncState: SyncState
  t: Translator
}) {
  const { xUrls, youtube, bilibili } = profileLinks(profile, resources)
  return (
    <aside className="profile-card" aria-labelledby="profile-name">
      <div className="profile-banner">
        <FallbackImage src={profile.bannerUrl} alt={t("header.bannerAlt")} />
      </div>
      <div className="profile-body">
        <FallbackImage
          className="profile-avatar"
          src={profile.avatarUrl}
          alt=""
          fallback={
            <FallbackImage
              className="profile-avatar"
              src={fallbackProfile.avatarUrl}
              alt=""
              fallback={<span className="profile-avatar" aria-hidden="true" />}
            />
          }
        />
        <p className="kicker">{t("hero.kicker")}</p>
        <h1 id="profile-name" className="profile-name">
          {profile.displayName}
          <span>{profile.romanizedName}</span>
        </h1>
        <p className="profile-catchphrase">{t("hero.catchphrase")}</p>
        <div className="profile-links">
          {xUrls.map((url) => (
            <ExternalLink key={url} className="pill-button" href={url}>
              <XLogo aria-hidden="true" />
              <span>@{url.split("/").pop()}</span>
            </ExternalLink>
          ))}
          <ExternalLink
            className="round-button"
            href={youtube}
            aria-label="YouTube"
            title="YouTube"
          >
            <YouTubeLogo aria-hidden="true" />
          </ExternalLink>
          {bilibili ? (
            <ExternalLink
              className="round-button"
              href={bilibili}
              aria-label="bilibili"
              title="bilibili"
            >
              <BilibiliLogo aria-hidden="true" />
            </ExternalLink>
          ) : null}
        </div>
        {/* One row: the counts, each opening the board section it counts,
            then the platforms. A count's label is its tooltip. */}
        <div className="profile-meta">
          <ul className="profile-stats">
            {[
              {
                href: "#schedule",
                Icon: CalendarDays,
                label: t("stats.upcoming"),
                count: counts?.upcomingEvents,
              },
              {
                href: "#feed",
                Icon: MessageSquare,
                label: t("stats.posts", { days: postWindowDays }),
                count: counts?.posts,
              },
              {
                href: "#videos",
                Icon: Play,
                label: t("stats.videos", { days: videoWindowDays }),
                count: counts?.videos,
              },
            ].map(({ href, Icon, label, count }) => (
              <li key={href}>
                <a href={href} title={label}>
                  <Icon aria-hidden="true" />
                  <strong>{count ?? "—"}</strong>
                  <span className="sr-only"> {label}</span>
                </a>
              </li>
            ))}
          </ul>
          {/* Each platform's icon; an out-of-date read adds a dot, and the
              time of the last successful read is the icon's tooltip. */}
          {syncState.sources.length ? (
            <dl className="profile-sources" aria-label={t("sync.sourceTimes")}>
              {syncState.sources.map(({ source, timestamp, state }) => {
                const { name: brand, Icon } = SOURCES[source]
                const name = brand ?? t(`sync.source.${source}`)
                const when = timestamp ? formatStamp(timestamp) : "—"
                const note =
                  state === "fresh"
                    ? null
                    : t(state === "stale" ? "sync.stale" : "sync.waiting")
                return (
                  <div
                    key={source}
                    className={`is-${state}`}
                    title={[name, when, note].filter(Boolean).join(" · ")}
                  >
                    <dt>
                      <Icon aria-hidden="true" />
                      <span className="sr-only">{name}</span>
                    </dt>
                    <dd className="sr-only">
                      {timestamp ? (
                        <time dateTime={timestamp}>{when}</time>
                      ) : null}
                      {note ? ` ${note}` : null}
                    </dd>
                  </div>
                )
              })}
            </dl>
          ) : null}
        </div>
      </div>
    </aside>
  )
}

export function NowStage(props: {
  profile: Profile
  summary: Dashboard["summary"]
  projection: Dashboard["projection"]
  /** An unannounced live broadcast no schedule entry shows. */
  liveNow?: Dashboard["liveNow"]
  resources: Dashboard["resources"]
  counts: BoardCounts | null
  postWindowDays: number
  videoWindowDays: number
  syncState: SyncState
  isLoading: boolean
  /** The first read failed and there is no snapshot to show. */
  isUnavailable?: boolean
  locale: Locale
  now: number
  t: Translator
  /**
   * The on-sale list for its place on the stage: beside a full ticket it
   * stacks under the profile card, and under a compact one it takes the
   * room below the ticket.
   */
  sales?: (placement: SalePlacement) => ReactNode
}) {
  const { summary, projection, liveNow, isLoading, locale, now, t, sales } =
    props
  // The loading placeholder has a full ticket's shape.
  const full =
    isLoading || pickSpotlight(summary, liveNow, projection)?.layout === "full"
  return (
    <section
      className={`stage ${full ? "is-full" : "is-compact"}`}
      id="now"
      aria-label={t("nav.now")}
    >
      <NextTicket
        summary={summary}
        projection={projection}
        liveNow={liveNow ?? null}
        isLoading={isLoading}
        isUnavailable={Boolean(props.isUnavailable)}
        locale={locale}
        now={now}
        t={t}
      />
      <ProfileCard {...props} />
      {sales?.(full ? "side" : "main")}
    </section>
  )
}
