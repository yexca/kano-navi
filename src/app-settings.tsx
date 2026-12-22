import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  useSyncExternalStore,
} from "react"

import { createTranslator, localeOptions, type PageMessages } from "@/i18n"
import { syncFeedLinks } from "@/lib/feeds"
import type { Dispatch, SetStateAction, ReactNode } from "react"
import type { Locale, Translator } from "@/types"

/** The language of synced titles and posts: a locale, or the interface's. */
export type ContentLanguage = Locale | "interface"

interface AppSettings {
  locale: Locale
  /** The content language the reader picked. */
  contentLanguage: ContentLanguage
  /** The locale whose translations of titles and posts show. */
  contentLocale: Locale
  isDark: boolean
  setLocale: (locale: Locale) => void
  setContentLanguage: (language: ContentLanguage) => void
  setIsDark: Dispatch<SetStateAction<boolean>>
  t: Translator
}

const settingsContext = createContext<AppSettings | null>(null)

function isLocale(value: unknown): value is Locale {
  return localeOptions.some((option) => option.value === value)
}

/** Blocked or full browser storage only loses the remembered setting. */
function readStored(key: string): string | null {
  try {
    return window.localStorage.getItem(key)
  } catch {
    return null
  }
}

function writeStored(key: string, value: string) {
  try {
    window.localStorage.setItem(key, value)
  } catch {
    // The setting applies to this visit only.
  }
}

/** The first browser language the interface has, matched without its region. */
function browserLocale(): Locale {
  for (const language of window.navigator?.languages ?? []) {
    const primary = language.toLowerCase().split("-")[0]
    const match = localeOptions.find(
      (option) => option.value.split("-")[0] === primary,
    )
    if (match) return match.value as Locale
  }
  return "en"
}

function readLocale(): Locale {
  if (typeof window === "undefined") return "en"
  const savedLocale = readStored("kano-locale")
  return isLocale(savedLocale) ? savedLocale : browserLocale()
}

function readContentLanguage(): ContentLanguage {
  if (typeof window === "undefined") return "interface"
  const saved = readStored("kano-content-locale")
  return isLocale(saved) ? saved : "interface"
}

/** Whether the reader picked the dark theme, or null to follow the system. */
function readTheme(): boolean | null {
  if (typeof window === "undefined") return null
  const savedTheme = readStored("kano-theme")
  return savedTheme === "dark" || savedTheme === "light"
    ? savedTheme === "dark"
    : null
}

function systemTheme() {
  return window.matchMedia?.("(prefers-color-scheme: dark)")
}

function subscribeSystemTheme(onChange: () => void) {
  const query = systemTheme()
  query?.addEventListener("change", onChange)
  return () => query?.removeEventListener("change", onChange)
}

function useSystemDark() {
  return useSyncExternalStore(
    subscribeSystemTheme,
    () => systemTheme()?.matches ?? false,
    () => false,
  )
}

/** The browser's own chrome takes the shown theme's colour in index.html. */
function syncThemeColor(isDark: boolean) {
  // Renderers without a full DOM (tests) have no meta to update.
  if (typeof document.querySelector !== "function") return
  const meta = document.querySelector<HTMLMetaElement>(
    'meta[name="theme-color"]',
  )
  const color = isDark ? meta?.dataset.dark : meta?.dataset.light
  if (meta && color) meta.content = color
}

/**
 * Defaults follow the browser and the system; storage holds only what the
 * reader picked, so each setter writes and nothing else does.
 */
export function AppSettingsProvider({ children }: { children?: ReactNode }) {
  const [locale, setLocaleState] = useState(readLocale)
  const [contentLanguage, setContentLanguageState] =
    useState(readContentLanguage)
  const [pickedDark, setPickedDark] = useState(readTheme)
  const systemDark = useSystemDark()
  const isDark = pickedDark ?? systemDark

  const setLocale = useCallback((nextLocale: Locale) => {
    if (!isLocale(nextLocale)) return
    setLocaleState(nextLocale)
    writeStored("kano-locale", nextLocale)
  }, [])

  const setContentLanguage = useCallback((next: ContentLanguage) => {
    if (next !== "interface" && !isLocale(next)) return
    setContentLanguageState(next)
    writeStored("kano-content-locale", next)
  }, [])

  const contentLocale =
    contentLanguage === "interface" ? locale : contentLanguage

  const setIsDark = useCallback(
    (nextValue: SetStateAction<boolean>) => {
      const next =
        typeof nextValue === "function" ? nextValue(isDark) : nextValue
      setPickedDark(next)
      writeStored("kano-theme", next ? "dark" : "light")
    },
    [isDark],
  )

  const t = useMemo(() => createTranslator(locale), [locale])

  useEffect(() => {
    document.documentElement.classList.toggle("dark", isDark)
    syncThemeColor(isDark)
  }, [isDark])

  useEffect(() => {
    document.documentElement.lang = locale
    syncFeedLinks(locale)
  }, [locale])

  const value = useMemo(
    () => ({
      contentLanguage,
      contentLocale,
      isDark,
      locale,
      setContentLanguage,
      setIsDark,
      setLocale,
      t,
    }),
    [
      contentLanguage,
      contentLocale,
      isDark,
      locale,
      setContentLanguage,
      setIsDark,
      setLocale,
      t,
    ],
  )

  return (
    <settingsContext.Provider value={value}>
      {children}
    </settingsContext.Provider>
  )
}

export function useAppSettings() {
  const settings = useContext(settingsContext)
  if (!settings) {
    throw new Error("useAppSettings must be used inside AppSettingsProvider")
  }
  return settings
}

/** Page copy travels with its lazy chunk; preferences remain in one provider. */
export function PageMessagesProvider({
  messages,
  children,
}: {
  messages: PageMessages
  children: ReactNode
}) {
  const settings = useAppSettings()
  const t = useMemo(
    () => createTranslator(settings.locale, messages),
    [settings.locale, messages],
  )
  return (
    <settingsContext.Provider value={{ ...settings, t }}>
      {children}
    </settingsContext.Provider>
  )
}
