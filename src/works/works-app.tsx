import type { ComponentType } from "react"
import { useCallback, useEffect, useState } from "react"
import { ArrowUpRight, Info, RotateCw } from "lucide-react"

import { useAppSettings } from "@/app-settings"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { ExternalLink } from "@/site/links"
import { REPOSITORY_URL } from "@/site/repository"
import { MediaDialog, stepIndex } from "@/site/media-dialog"
import { usePageMeta } from "@/site/page-meta"
import {
  Placeholder,
  SiteFooter,
  SiteHeader,
  SkipLink,
} from "@/site/site-shell"
import {
  OFFICIAL_DISCOGRAPHY,
  fullDate,
  personalReleases,
  worksSummary,
} from "./content"
import { PersonalView, ReleaseSheet, type OpenCovers } from "./personal-view"
import { Trilogy } from "./trilogy"
import type { WorksCover } from "./types"
import { CoverDetails, WorksCoverImage } from "./works-media"
import "./works.css"

type Section = "personal" | "participation" | "uploads"
const SECTIONS: Section[] = ["personal", "participation", "uploads"]

type SectionProps = {
  onOpenCovers: OpenCovers
}

/** The two longer sections load their code and data when first shown. */
const sectionLoaders: Record<
  Exclude<Section, "personal">,
  () => Promise<ComponentType<SectionProps>>
> = {
  participation: () =>
    import("./participation-view").then((module) => module.ParticipationView),
  uploads: () => import("./uploads-view").then((module) => module.UploadsView),
}

const loadedSections = new Map<Section, ComponentType<SectionProps>>()

function useSection(section: Exclude<Section, "personal">, wanted: boolean) {
  const [state, setState] = useState<{
    View: ComponentType<SectionProps> | null
    failed: boolean
  }>(() => ({ View: loadedSections.get(section) ?? null, failed: false }))
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    if (!wanted || state.View) return undefined
    let current = true
    sectionLoaders[section]().then(
      (View) => {
        loadedSections.set(section, View)
        if (current) setState({ View, failed: false })
      },
      () => {
        if (current) setState({ View: null, failed: true })
      },
    )
    return () => {
      current = false
    }
  }, [section, wanted, state.View, attempt])
  const retry = useCallback(() => {
    setState({ View: null, failed: false })
    setAttempt((value) => value + 1)
  }, [])
  return { ...state, retry }
}

function sectionFromUrl(): Section {
  const value = new URLSearchParams(window.location.search).get("view")
  return SECTIONS.includes(value as Section) ? (value as Section) : "personal"
}

/** A release another page links to with `?release=<id>`, opened on load. */
function releaseFromUrl() {
  const id = new URLSearchParams(window.location.search).get("release")
  return personalReleases.some((release) => release.id === id) ? id : null
}

function LazySection({
  section,
  active,
  onOpenCovers,
}: {
  section: Exclude<Section, "personal">
  active: boolean
  onOpenCovers: OpenCovers
}) {
  const { t } = useAppSettings()
  const { View, failed, retry } = useSection(section, active)
  if (View) return <View onOpenCovers={onOpenCovers} />
  if (failed)
    return (
      <div className="works-load-failed" role="alert">
        <p>{t("works.loadFailed")}</p>
        <button type="button" className="works-chip" onClick={retry}>
          <RotateCw aria-hidden="true" />
          {t("works.retry")}
        </button>
      </div>
    )
  return (
    <div className="works-loading" role="status">
      <span className="sr-only">{t("works.loading")}</span>
      <Placeholder lines={4} />
    </div>
  )
}

export function WorksApp() {
  const { locale, t } = useAppSettings()
  const [section, setSection] = useState<Section>(sectionFromUrl)
  const [openId, setOpenId] = useState<string | null>(releaseFromUrl)
  const [pointerTabs, setPointerTabs] = useState(false)
  const [viewer, setViewer] = useState<{
    items: WorksCover[]
    index: number
    title: string
  } | null>(null)

  usePageMeta(t("works.metaTitle"), t("works.metaDescription"))

  // The linked release opens once; the address keeps only the section.
  useEffect(() => {
    const url = new URL(window.location.href)
    if (!url.searchParams.has("release")) return
    url.searchParams.delete("release")
    window.history.replaceState(window.history.state, "", url.href)
  }, [])

  useEffect(() => {
    const onPop = () => setSection(sectionFromUrl())
    window.addEventListener("popstate", onPop)
    return () => window.removeEventListener("popstate", onPop)
  }, [])

  const choose = (next: string) => {
    const value = next as Section
    setSection(value)
    const url = new URL(window.location.href)
    // A year in the address belongs to the section it was picked in.
    url.hash = ""
    if (value === "personal") url.searchParams.delete("view")
    else url.searchParams.set("view", value)
    window.history.replaceState(window.history.state, "", url.href)
  }

  const openCovers = useCallback<OpenCovers>((items, index, title) => {
    setViewer({ items, index, title })
  }, [])
  const closeCovers = useCallback(() => setViewer(null), [])
  const stepCovers = useCallback((offset: number) => {
    setViewer((current) =>
      current
        ? {
            ...current,
            index: stepIndex(current.index, offset, current.items.length),
          }
        : current,
    )
  }, [])

  const counts: Record<Section, number> = {
    personal: worksSummary.personal,
    participation: worksSummary.participation,
    uploads: worksSummary.uploads,
  }
  const open = personalReleases.find((release) => release.id === openId)
  // The caveat's sentence carries the feedback link where {link} stands.
  const [before, after = ""] = t("works.caveat").split("{link}")

  return (
    <div className="site works" id="top">
      <SkipLink href="#works-content">{t("works.skip")}</SkipLink>
      <SiteHeader page="works" />

      <main className="site-main" id="works-content">
        <Tabs value={section} onValueChange={choose}>
          <section className="works-hero" aria-labelledby="works-title">
            <div className="works-hero-copy">
              <p className="works-eyebrow">
                <span>{t("works.kicker")}</span>
                <span>
                  {worksSummary.firstYear}–{worksSummary.lastYear}
                </span>
                <ExternalLink
                  className="works-official"
                  href={OFFICIAL_DISCOGRAPHY}
                >
                  {t("works.officialDiscography")}
                  <ArrowUpRight aria-hidden="true" />
                </ExternalLink>
              </p>
              <h1 id="works-title">{t("works.title")}</h1>
              <p className="works-lead">{t("works.lead")}</p>
            </div>
            {/*
             * The tabs focus themselves when chosen, which the browser counts
             * as keyboard focus; a pointer choice hides that outline until the
             * next key press brings it back.
             */}
            <TabsList
              className="works-tabs"
              aria-label={t("works.sections")}
              data-pointer={pointerTabs || undefined}
              onPointerDown={() => setPointerTabs(true)}
              onKeyDown={() => setPointerTabs(false)}
            >
              {SECTIONS.map((item) => (
                <TabsTrigger key={item} value={item}>
                  {t(`works.section.${item}`)}
                  <sup>{counts[item]}</sup>
                </TabsTrigger>
              ))}
            </TabsList>
            <Trilogy onOpen={setOpenId} />
          </section>

          <TabsContent value="personal" className="works-panel">
            <PersonalView t={t} onOpenRelease={setOpenId} />
          </TabsContent>
          <TabsContent value="participation" className="works-panel">
            <LazySection
              section="participation"
              active={section === "participation"}
              onOpenCovers={openCovers}
            />
          </TabsContent>
          <TabsContent value="uploads" className="works-panel">
            <LazySection
              section="uploads"
              active={section === "uploads"}
              onOpenCovers={openCovers}
            />
          </TabsContent>

          <footer className="works-notes">
            <p className="works-caveat">
              <Info aria-hidden="true" />
              <span>
                {before}
                <ExternalLink
                  href={`${REPOSITORY_URL}/issues/new?template=works_correction.yml`}
                >
                  {t("works.feedback")}
                </ExternalLink>
                {after}
              </span>
            </p>
            {/* Every section is packaged by hand, so all share one date. */}
            <p className="works-updated">
              {t("works.updatedThrough", {
                date: fullDate(worksSummary.updatedAt, locale),
              })}
            </p>
          </footer>
        </Tabs>
      </main>

      <SiteFooter />
      {open ? (
        <ReleaseSheet
          key={open.id}
          release={open}
          locale={locale}
          t={t}
          onClose={() => setOpenId(null)}
          onOpenCovers={openCovers}
        />
      ) : null}
      <MediaDialog
        items={viewer?.items}
        index={viewer?.index || 0}
        label={viewer?.title || ""}
        onClose={closeCovers}
        onStep={stepCovers}
        scaleUp
        renderImage={(item) => (
          <WorksCoverImage
            key={item.media}
            cover={item}
            alt={viewer?.title || ""}
            t={t}
            eager
          />
        )}
        renderDetails={(item) => (
          <CoverDetails cover={item} title={viewer?.title || ""} t={t} />
        )}
      />
    </div>
  )
}
