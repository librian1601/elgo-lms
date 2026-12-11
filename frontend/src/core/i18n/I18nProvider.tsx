import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import type { SiteSettings } from '../../api/types.ts'
import { I18nContext } from './i18nContext.ts'
import type { I18nContextValue, TranslationParams } from './i18nContext.ts'
import { idMessages } from './locales/id.ts'
import type { TranslationDictionary, TranslationKey } from './locales/id.ts'
import { fetchSiteSettings, siteSettingsQueryKey } from './siteApi.ts'
import {
  DEFAULT_SITE_SETTINGS,
  LOCALE_DESCRIPTORS,
  clearLegacyUserLocalePreference,
  getLocaleDirection,
  readCachedSiteSettings,
  resolveSiteLocale,
  writeCachedSiteSettings,
} from './storage.ts'

let loadedEnDictionary: TranslationDictionary | null = null
let enLoadPromise: Promise<TranslationDictionary> | null = null

function loadEnDictionary(): Promise<TranslationDictionary> {
  if (loadedEnDictionary !== null) {
    return Promise.resolve(loadedEnDictionary)
  }
  if (enLoadPromise === null) {
    enLoadPromise = import('./locales/en.ts').then(
      (module) => {
        loadedEnDictionary = module.enMessages
        return module.enMessages
      },
      (error: unknown) => {
        // Let a later call retry a chunk that failed to load.
        enLoadPromise = null
        throw error
      },
    )
  }
  return enLoadPromise
}

const DEFAULT_DATE_OPTIONS: Intl.DateTimeFormatOptions = {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
}

const dateFormatterCache = new Map<string, Intl.DateTimeFormat>()
const numberFormatterCache = new Map<string, Intl.NumberFormat>()

function getCachedDateFormatter(
  bcp47: string,
  options: Intl.DateTimeFormatOptions,
): Intl.DateTimeFormat {
  const key = `${bcp47}:${JSON.stringify(options)}`
  const cached = dateFormatterCache.get(key)
  if (cached !== undefined) {
    return cached
  }
  const formatter = new Intl.DateTimeFormat(bcp47, options)
  dateFormatterCache.set(key, formatter)
  return formatter
}

function getCachedNumberFormatter(
  bcp47: string,
  options?: Intl.NumberFormatOptions,
): Intl.NumberFormat {
  const key = `${bcp47}:${options !== undefined ? JSON.stringify(options) : ''}`
  const cached = numberFormatterCache.get(key)
  if (cached !== undefined) {
    return cached
  }
  const formatter = new Intl.NumberFormat(bcp47, options)
  numberFormatterCache.set(key, formatter)
  return formatter
}

function interpolate(template: string, params?: TranslationParams): string {
  if (params === undefined) {
    return template
  }
  return template.replace(/\{([a-zA-Z0-9_]+)\}/g, (match, token: string) => {
    const value = params[token]
    return value !== undefined ? String(value) : match
  })
}

export interface I18nProviderProps {
  readonly children: ReactNode
}

export function I18nProvider({ children }: I18nProviderProps) {
  const queryClient = useQueryClient()

  // Until GET /api/v1/site answers, paint with the settings this browser last
  // saw, or the built-in default ('id').
  const [bootSettings] = useState<SiteSettings>(
    () => readCachedSiteSettings() ?? DEFAULT_SITE_SETTINGS,
  )
  const [enDictionary, setEnDictionary] = useState<TranslationDictionary | null>(
    () => loadedEnDictionary,
  )

  // Earlier releases let each user pick a locale. Drop that leftover so this
  // browser follows the site locale.
  useEffect(() => {
    clearLegacyUserLocalePreference()
  }, [])

  // Non-blocking boot fetch: renders immediately from the cache or the
  // built-in default, then reconciles with GET /api/v1/site.
  const siteQuery = useQuery<SiteSettings, Error>({
    queryKey: siteSettingsQueryKey,
    queryFn: ({ signal }) => fetchSiteSettings(signal),
    staleTime: 60_000,
    retry: 1,
  })

  const siteSettings = siteQuery.data ?? bootSettings

  useEffect(() => {
    if (siteQuery.data !== undefined) {
      writeCachedSiteSettings(siteQuery.data)
    }
  }, [siteQuery.data])

  const locale = resolveSiteLocale(siteSettings)
  const dir = getLocaleDirection(locale)
  const bcp47 = LOCALE_DESCRIPTORS[locale].bcp47

  // Load the English dictionary chunk on demand only when English is active.
  useEffect(() => {
    if (locale !== 'en' || enDictionary !== null) {
      return
    }
    let cancelled = false
    void loadEnDictionary().then((dict) => {
      if (!cancelled) {
        setEnDictionary(dict)
      }
    })
    return () => {
      cancelled = true
    }
  }, [enDictionary, locale])

  useEffect(() => {
    if (typeof document === 'undefined') {
      return
    }
    document.documentElement.lang = locale
    document.documentElement.dir = dir
  }, [dir, locale])

  const applySiteSettings = useCallback(
    async (savedSettings: SiteSettings): Promise<void> => {
      // Load the English dictionary first, so every string switches in the
      // same render. If the chunk fails, the locale still switches and t()
      // falls back to Indonesian until the effect above loads it.
      if (resolveSiteLocale(savedSettings) === 'en') {
        const dictionary = await loadEnDictionary().catch(() => null)
        if (dictionary !== null) {
          setEnDictionary(dictionary)
        }
      }
      // A GET started before the save must not land afterwards and bring the
      // old locale back. The query data also refreshes the localStorage cache.
      await queryClient.cancelQueries({ queryKey: siteSettingsQueryKey })
      queryClient.setQueryData<SiteSettings>(siteSettingsQueryKey, savedSettings)
    },
    [queryClient],
  )

  const activeDictionary: TranslationDictionary =
    locale === 'en' ? (enDictionary ?? idMessages) : idMessages

  const t = useCallback(
    (key: TranslationKey, params?: TranslationParams): string => {
      const template = activeDictionary[key] ?? idMessages[key]
      return interpolate(template, params)
    },
    [activeDictionary],
  )

  const formatDate = useCallback(
    (value: string | Date, options?: Intl.DateTimeFormatOptions): string => {
      const parsed = value instanceof Date ? value : new Date(value)
      if (Number.isNaN(parsed.getTime())) {
        return typeof value === 'string' ? value : ''
      }
      return getCachedDateFormatter(bcp47, options ?? DEFAULT_DATE_OPTIONS).format(parsed)
    },
    [bcp47],
  )

  const formatNumber = useCallback(
    (value: number, options?: Intl.NumberFormatOptions): string => {
      return getCachedNumberFormatter(bcp47, options).format(value)
    },
    [bcp47],
  )

  const contextValue = useMemo<I18nContextValue>(
    () => ({
      locale,
      dir,
      siteSettings,
      isSyncing: siteQuery.isFetching,
      applySiteSettings,
      t,
      formatDate,
      formatNumber,
    }),
    [
      locale,
      dir,
      siteSettings,
      siteQuery.isFetching,
      applySiteSettings,
      t,
      formatDate,
      formatNumber,
    ],
  )

  return <I18nContext.Provider value={contextValue}>{children}</I18nContext.Provider>
}
