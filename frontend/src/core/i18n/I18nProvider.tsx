import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import type { SiteLocale, SiteSettings } from '../../api/types.ts'
import { useAuthStore } from '../auth/authStore.ts'
import { retryUnlessSetupRequired } from '../setup/setupMode.ts'
import { I18nContext } from './i18nContext.ts'
import type { I18nContextValue } from './i18nContext.ts'
import { findSupportedLocale, resolveEffectiveLocale } from './localeResolver.ts'
import { fetchSiteSettings, siteSettingsQueryKey } from './siteApi.ts'
import {
  DEFAULT_SITE_SETTINGS,
  clearLegacyUserLocalePreference,
  getLocaleDirection,
  readCachedSiteSettings,
  writeCachedSiteSettings,
} from './storage.ts'
import { preloadLocaleDictionary, useTranslator } from './translator.ts'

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
  const [courseForceLanguage, setCourseForceLanguageState] = useState<SiteLocale | null>(null)

  const userPreferredLanguage = useAuthStore((state) =>
    state.status === 'authenticated' ? state.user?.preferred_language : undefined,
  )

  // Drop the stale localStorage key written by earlier releases; user locale
  // preference now comes directly from the authenticated profile.
  useEffect(() => {
    clearLegacyUserLocalePreference()
  }, [])

  // Non-blocking boot fetch: renders immediately from the cache or the
  // built-in default, then reconciles with GET /api/v1/site.
  const siteQuery = useQuery<SiteSettings, Error>({
    queryKey: siteSettingsQueryKey,
    queryFn: ({ signal }) => fetchSiteSettings(signal),
    staleTime: 60_000,
    retry: retryUnlessSetupRequired(1),
  })

  const siteSettings = siteQuery.data ?? bootSettings

  useEffect(() => {
    if (siteQuery.data !== undefined) {
      writeCachedSiteSettings(siteQuery.data)
    }
  }, [siteQuery.data])

  const setCourseForceLanguage = useCallback((nextLocale: SiteLocale | null) => {
    setCourseForceLanguageState(nextLocale)
  }, [])

  const locale = resolveEffectiveLocale({
    courseForceLanguage,
    userPreferredLanguage,
    siteSettings,
  })
  const activeLocaleMeta = findSupportedLocale(siteSettings, locale)
  const dir = getLocaleDirection(locale, siteSettings)
  const { t, formatDate, formatNumber } = useTranslator(locale, activeLocaleMeta)

  useEffect(() => {
    if (typeof document === 'undefined') {
      return
    }
    document.documentElement.lang = locale
    document.documentElement.dir = dir
  }, [dir, locale])

  const applySiteSettings = useCallback(
    async (savedSettings: SiteSettings): Promise<void> => {
      const nextLocale = resolveEffectiveLocale({
        courseForceLanguage,
        userPreferredLanguage,
        siteSettings: savedSettings,
      })
      const nextMeta = findSupportedLocale(savedSettings, nextLocale)
      // Load the target dictionary first, so every string switches in the
      // same render. If loading fails, t() falls back safely to Indonesian.
      await preloadLocaleDictionary(nextLocale, nextMeta?.version).catch(() => undefined)
      // A GET started before the save must not land afterwards and bring the
      // old locale back. The query data also refreshes the localStorage cache.
      await queryClient.cancelQueries({ queryKey: siteSettingsQueryKey })
      queryClient.setQueryData<SiteSettings>(siteSettingsQueryKey, savedSettings)
    },
    [courseForceLanguage, queryClient, userPreferredLanguage],
  )

  const contextValue = useMemo<I18nContextValue>(
    () => ({
      locale,
      dir,
      siteSettings,
      courseForceLanguage,
      setCourseForceLanguage,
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
      courseForceLanguage,
      setCourseForceLanguage,
      siteQuery.isFetching,
      applySiteSettings,
      t,
      formatDate,
      formatNumber,
    ],
  )

  return <I18nContext.Provider value={contextValue}>{children}</I18nContext.Provider>
}
