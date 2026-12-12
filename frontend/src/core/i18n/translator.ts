import { useCallback, useEffect, useMemo, useState } from 'react'
import type { SiteLocale } from '../../api/types.ts'
import type { TranslationParams } from './i18nContext.ts'
import { idMessages } from './locales/id.ts'
import type { TranslationDictionary, TranslationKey } from './locales/id.ts'
import { LOCALE_DESCRIPTORS } from './storage.ts'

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

/**
 * Loads the dictionary of locale ahead of a switch, so every string changes in
 * the same render. Indonesian is built in; English is a chunk of its own.
 */
export async function preloadLocaleDictionary(locale: SiteLocale): Promise<void> {
  if (locale === 'en') {
    await loadEnDictionary()
  }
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

export interface Translator {
  readonly t: (key: TranslationKey, params?: TranslationParams) => string
  readonly formatDate: (value: string | Date, options?: Intl.DateTimeFormatOptions) => string
  readonly formatNumber: (value: number, options?: Intl.NumberFormatOptions) => string
}

/** Strings, dates and numbers in locale; English loads on demand. */
export function useTranslator(locale: SiteLocale): Translator {
  const [enDictionary, setEnDictionary] = useState<TranslationDictionary | null>(
    () => loadedEnDictionary,
  )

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

  // A dictionary preloaded before a switch applies in the switching render;
  // until the English chunk arrives, t() falls back to Indonesian.
  const activeDictionary: TranslationDictionary =
    locale === 'en' ? (enDictionary ?? loadedEnDictionary ?? idMessages) : idMessages
  const bcp47 = LOCALE_DESCRIPTORS[locale].bcp47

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

  return useMemo(() => ({ t, formatDate, formatNumber }), [t, formatDate, formatNumber])
}
