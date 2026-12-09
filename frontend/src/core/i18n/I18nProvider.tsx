import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import type { SiteLocale, SiteSettings } from '../../api/types.ts'
import { I18nContext } from './i18nContext.ts'
import type { I18nContextValue, TranslationParams } from './i18nContext.ts'
import { enMessages } from './locales/en.ts'
import { idMessages } from './locales/id.ts'
import type { TranslationDictionary, TranslationKey } from './locales/id.ts'
import { fetchSiteSettings, siteSettingsQueryKey } from './siteApi.ts'
import {
  DEFAULT_SITE_SETTINGS,
  LOCALE_DESCRIPTORS,
  getLocaleDirection,
  readCachedSiteSettings,
  readUserLocalePreference,
  resolveEffectiveLocale,
  writeCachedSiteSettings,
  writeUserLocalePreference,
} from './storage.ts'

const DICTIONARIES: Readonly<Record<SiteLocale, TranslationDictionary>> = {
  id: idMessages,
  en: enMessages,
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

  const [cachedSettings, setCachedSettings] = useState<SiteSettings>(
    () => readCachedSiteSettings() ?? DEFAULT_SITE_SETTINGS,
  )
  const [userLocale, setUserLocale] = useState<SiteLocale | null>(() => readUserLocalePreference())

  // Non-blocking boot fetch: renders immediately from cache / built-in defaults,
  // then seamlessly reconciles with GET /api/v1/site.
  const siteQuery = useQuery<SiteSettings, Error>({
    queryKey: siteSettingsQueryKey,
    queryFn: ({ signal }) => fetchSiteSettings(signal),
    staleTime: 60_000,
    retry: 1,
  })

  const siteSettings = siteQuery.data ?? cachedSettings

  useEffect(() => {
    if (siteQuery.data !== undefined) {
      writeCachedSiteSettings(siteQuery.data)
    }
  }, [siteQuery.data])

  const locale = resolveEffectiveLocale(siteSettings, userLocale)
  const dir = getLocaleDirection(locale)
  const canOverrideLocale =
    siteSettings.allow_user_locale_override && siteSettings.supported_locales.length > 1
  const bcp47 = LOCALE_DESCRIPTORS[locale].bcp47

  useEffect(() => {
    if (typeof document === 'undefined') {
      return
    }
    document.documentElement.lang = locale
    document.documentElement.dir = dir
  }, [dir, locale])

  const setLocale = useCallback(
    (nextLocale: SiteLocale) => {
      if (
        !siteSettings.allow_user_locale_override ||
        !siteSettings.supported_locales.includes(nextLocale)
      ) {
        return
      }
      setUserLocale(nextLocale)
      writeUserLocalePreference(nextLocale)
    },
    [siteSettings.allow_user_locale_override, siteSettings.supported_locales],
  )

  const syncSiteSettings = useCallback(
    (nextSettings: SiteSettings) => {
      setCachedSettings(nextSettings)
      queryClient.setQueryData<SiteSettings>(siteSettingsQueryKey, nextSettings)
      writeCachedSiteSettings(nextSettings)
    },
    [queryClient],
  )

  const t = useCallback(
    (key: TranslationKey, params?: TranslationParams): string => {
      const dictionary = DICTIONARIES[locale]
      const template = dictionary[key] ?? idMessages[key]
      return interpolate(template, params)
    },
    [locale],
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
      canOverrideLocale,
      isSyncing: siteQuery.isFetching,
      setLocale,
      syncSiteSettings,
      t,
      formatDate,
      formatNumber,
    }),
    [
      locale,
      dir,
      siteSettings,
      canOverrideLocale,
      siteQuery.isFetching,
      setLocale,
      syncSiteSettings,
      t,
      formatDate,
      formatNumber,
    ],
  )

  return <I18nContext.Provider value={contextValue}>{children}</I18nContext.Provider>
}
