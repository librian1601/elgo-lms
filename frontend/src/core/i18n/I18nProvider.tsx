import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import type { SiteSettings } from '../../api/types.ts'
import { retryUnlessSetupRequired } from '../setup/setupMode.ts'
import { I18nContext } from './i18nContext.ts'
import type { I18nContextValue } from './i18nContext.ts'
import { fetchSiteSettings, siteSettingsQueryKey } from './siteApi.ts'
import {
  DEFAULT_SITE_SETTINGS,
  clearLegacyUserLocalePreference,
  getLocaleDirection,
  readCachedSiteSettings,
  resolveSiteLocale,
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
    retry: retryUnlessSetupRequired(1),
  })

  const siteSettings = siteQuery.data ?? bootSettings

  useEffect(() => {
    if (siteQuery.data !== undefined) {
      writeCachedSiteSettings(siteQuery.data)
    }
  }, [siteQuery.data])

  const locale = resolveSiteLocale(siteSettings)
  const dir = getLocaleDirection(locale)
  const { t, formatDate, formatNumber } = useTranslator(locale)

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
      // falls back to Indonesian until useTranslator loads it.
      await preloadLocaleDictionary(resolveSiteLocale(savedSettings)).catch(() => undefined)
      // A GET started before the save must not land afterwards and bring the
      // old locale back. The query data also refreshes the localStorage cache.
      await queryClient.cancelQueries({ queryKey: siteSettingsQueryKey })
      queryClient.setQueryData<SiteSettings>(siteSettingsQueryKey, savedSettings)
    },
    [queryClient],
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
