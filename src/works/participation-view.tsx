import { useId, useMemo, useState } from "react"
import { ArrowUpRight, Plus, Users } from "lucide-react"

import { useAppSettings } from "@/app-settings"
import { ExternalLink } from "@/site/links"
import data from "./participation.json" with { type: "json" }
import {
  byDate,
  dayLabel,
  discsOf,
  groupByYear,
  kanoTracks,
  matches,
  narrowed,
} from "./content"
import type { OpenCovers } from "./personal-view"
import type { ParticipationRelease, ParticipationTrack } from "./types"
import {
  FilterButtons,
  OrderToggle,
  SearchBox,
  type Order,
} from "./works-controls"
import { WORKS_COVER_SIZES, WorksCoverImage } from "./works-media"
import { YearRail, useLinkedYear, yearId } from "./year-rail"

const releases = data as ParticipationRelease[]

type RoleFilter = "all" | "vocal" | "lyrics" | "other"
const FILTERS: RoleFilter[] = ["all", "vocal", "lyrics", "other"]

function keep(release: ParticipationRelease, filter: RoleFilter) {
  if (filter === "all") return true
  if (filter === "other")
    return release.roles.some((role) => role !== "vocal" && role !== "lyrics")
  return release.roles.includes(filter)
}

function TrackLine({ track }: { track: ParticipationTrack }) {
  const { t } = useAppSettings()
  return (
    <>
      <span className="works-track-no">{track.no}</span>
      <span className="works-track-copy">
        <strong>{track.title}</strong>
        {track.credit || track.kanoCredits.length ? (
          <small>
            {track.credit}
            {track.credit && track.kanoCredits.length ? " · " : null}
            {track.kanoCredits.length ? (
              <span className="works-kano-credit">
                {t("works.kanoCredit", {
                  roles: track.kanoCredits
                    .map((credit) => t(`works.credit.${credit}`))
                    .join(" / "),
                })}
              </span>
            ) : null}
          </small>
        ) : null}
      </span>
    </>
  )
}

/** The site a source link opens, as its address names it. */
const siteName = (source: string) =>
  new URL(source).hostname.replace(/^www\./, "")

/**
 * One line for each release: its title, the tracks Kano is on, its label and
 * the part taken. The line opens the rest, with every track.
 */
function ParticipationRow({
  release,
  query,
  onOpenCovers,
}: {
  release: ParticipationRelease
  query: string
  onOpenCovers: OpenCovers
}) {
  const { t } = useAppSettings()
  const [open, setOpen] = useState(false)
  const id = useId()
  const discs = discsOf(release.tracks)
  const songs = kanoTracks(release.tracks, query)
  const { cover } = release
  return (
    <li className="credit-row" data-open={open || undefined}>
      {cover ? (
        <button
          type="button"
          className="media-opener credit-cover"
          onClick={() => onOpenCovers([cover], 0, release.title)}
          aria-label={t("works.openCover", { title: release.title })}
        >
          <WorksCoverImage
            cover={cover}
            alt=""
            t={t}
            sizes={WORKS_COVER_SIZES.row}
          />
        </button>
      ) : (
        <span className="credit-cover">
          <WorksCoverImage cover={null} alt="" t={t} />
        </span>
      )}
      <button
        type="button"
        className="credit-toggle"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen((value) => !value)}
      >
        <time dateTime={release.date}>{dayLabel(release.date)}</time>
        <span className="credit-copy">
          <strong>{release.title}</strong>
          {songs.length ? (
            <span className="credit-songs">
              {songs.map((track) => track.title).join(" / ")}
            </span>
          ) : null}
        </span>
        <span className="credit-label">{release.label}</span>
        <span className="works-tags">
          {release.roles.map((role) => (
            <span key={role} className="tag is-accent">
              {t(`works.role.${role}`)}
            </span>
          ))}
        </span>
        <Plus aria-hidden="true" />
      </button>
      {open ? (
        <div className="credit-more" id={id}>
          <p className="credit-meta">
            {[release.label, release.event, release.catalog]
              .filter(Boolean)
              .map((value) => (
                <span key={value}>{value}</span>
              ))}
            {release.source ? (
              <ExternalLink className="credit-source" href={release.source}>
                {siteName(release.source)}
                <ArrowUpRight aria-hidden="true" />
              </ExternalLink>
            ) : null}
          </p>
          {release.forms.length || release.unit ? (
            <p className="works-tags">
              {release.forms.map((form) => (
                <span key={form} className="tag">
                  {t(`works.form.${form}`)}
                </span>
              ))}
              {release.unit ? (
                <span className="tag">
                  <Users aria-hidden="true" />
                  {t("works.memberOf", { unit: release.unit })}
                </span>
              ) : null}
            </p>
          ) : null}
          <div className="works-tracklist">
            {discs.map(({ disc, tracks }) => (
              <div key={disc}>
                {discs.length > 1 ? (
                  <p className="works-disc">{t("works.disc", { disc })}</p>
                ) : null}
                <ol>
                  {tracks.map((track) => (
                    <li
                      key={`${disc}-${track.no}`}
                      className={track.kano ? "is-kano" : undefined}
                    >
                      <TrackLine track={track} />
                    </li>
                  ))}
                </ol>
              </div>
            ))}
          </div>
        </div>
      ) : null}
    </li>
  )
}

export function ParticipationView({
  onOpenCovers,
}: {
  onOpenCovers: OpenCovers
}) {
  const { t } = useAppSettings()
  useLinkedYear()
  const [filter, setFilter] = useState<RoleFilter>("all")
  const [query, setQuery] = useState("")
  const [order, setOrder] = useState<Order>("newest")
  const narrowings = useMemo(
    () => ({
      role: {
        on: true,
        keep: (release: ParticipationRelease) => keep(release, filter),
      },
      query: {
        on: Boolean(query.trim()),
        keep: (release: ParticipationRelease) =>
          matches(
            query,
            release.title,
            release.label,
            release.unit ?? "",
            ...release.tracks
              .filter((track) => track.kano)
              .map((track) => `${track.title} ${track.credit}`),
          ),
      },
    }),
    [filter, query],
  )
  const searched = useMemo(
    () => narrowed(releases, narrowings, "role"),
    [narrowings],
  )
  const groups = useMemo(
    () => groupByYear(byDate(narrowed(releases, narrowings), order)),
    [narrowings, order],
  )
  const shown = groups.reduce((sum, group) => sum + group.items.length, 0)
  return (
    <>
      <div className="works-toolbar">
        <FilterButtons
          label={t("works.roleFilter")}
          options={FILTERS}
          value={filter}
          onChange={setFilter}
          name={(item) => `works.roles.${item}`}
          count={(item) =>
            searched.filter((release) => keep(release, item)).length
          }
          t={t}
        />
        <SearchBox
          value={query}
          onChange={setQuery}
          label={t("works.searchParticipation")}
        />
        <OrderToggle order={order} onChange={setOrder} t={t} />
      </div>
      <p className="sr-only" role="status">
        {t("works.releaseCount", { count: shown })}
      </p>
      {groups.length ? (
        <div className="works-dated">
          <YearRail all={releases} groups={groups} order={order} />
          <ol className="works-years">
            {groups.map((group) => (
              <li
                key={group.year}
                className="works-year"
                id={yearId(group.year)}
              >
                <h3 className="works-year-label">
                  <span>{group.year}</span>
                  <small>
                    {t("works.releaseCount", { count: group.items.length })}
                  </small>
                </h3>
                <ul className="credit-list">
                  {group.items.map((release) => (
                    <ParticipationRow
                      key={release.id}
                      release={release}
                      query={query}
                      onOpenCovers={onOpenCovers}
                    />
                  ))}
                </ul>
              </li>
            ))}
          </ol>
        </div>
      ) : (
        <p className="works-empty">{t("works.empty")}</p>
      )}
    </>
  )
}
