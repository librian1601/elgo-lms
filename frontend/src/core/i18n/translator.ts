import { useCallback, useEffect, useMemo, useState } from 'react'
import type { SiteLocale, SupportedLocale } from '../../api/types.ts'
import type { TranslationParams } from './i18nContext.ts'
import { idMessages } from './locales/id.ts'
import type { TranslationDictionary, TranslationKey } from './locales/id.ts'
import { fetchLanguageBundle } from './siteApi.ts'
import { getLocaleBcp47 } from './storage.ts'

type PartialDictionary = Readonly<Partial<Record<TranslationKey, string>>>

let loadedEnDictionary: TranslationDictionary | null = null
let enLoadPromise: Promise<TranslationDictionary> | null = null

const customDictionaryCache = new Map<string, PartialDictionary>()
const customLoadPromises = new Map<string, Promise<PartialDictionary>>()

function customCacheKey(code: SiteLocale, version?: number): string {
  return `${code}@${version ?? 0}`
}

function toPartialDictionary(messages: Readonly<Record<string, string>>): PartialDictionary {
  const out: Partial<Record<TranslationKey, string>> = {}
  const knownKeys = Object.keys(idMessages) as TranslationKey[]
  for (const key of knownKeys) {
    const value = messages[key]
    if (typeof value === 'string' && value.trim() !== '') {
      out[key] = value
    }
  }
  return out
}

/** Loads the built-in English dictionary chunk on demand (also used by template export). */
export function loadEnDictionary(): Promise<TranslationDictionary> {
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

function loadCustomDictionary(code: SiteLocale, version?: number): Promise<PartialDictionary> {
  const key = customCacheKey(code, version)
  const cached = customDictionaryCache.get(key)
  if (cached !== undefined) {
    return Promise.resolve(cached)
  }
  const existing = customLoadPromises.get(key)
  if (existing !== undefined) {
    return existing
  }
  const promise = fetchLanguageBundle(code).then(
    (bundle) => {
      const parsed = toPartialDictionary(bundle.messages)
      customDictionaryCache.set(key, parsed)
      // Also store under the exact server version so subsequent renders hit immediately.
      customDictionaryCache.set(customCacheKey(code, bundle.version), parsed)
      customLoadPromises.delete(key)
      return parsed
    },
    (error: unknown) => {
      customLoadPromises.delete(key)
      throw error
    },
  )
  customLoadPromises.set(key, promise)
  return promise
}

/** Evicts cached runtime bundles for `code` after an admin imports, merges, or deletes it. */
export function invalidateLocaleDictionary(code: SiteLocale): void {
  const prefix = `${code}@`
  for (const key of customDictionaryCache.keys()) {
    if (key.startsWith(prefix)) {
      customDictionaryCache.delete(key)
    }
  }
  for (const key of customLoadPromises.keys()) {
    if (key.startsWith(prefix)) {
      customLoadPromises.delete(key)
    }
  }
}

/**
 * Loads the dictionary of `locale` ahead of a switch, so every string changes
 * in the same render. Indonesian is built in; English is a lazy local chunk;
 * custom language packs load on demand from GET /api/v1/languages/{code}/bundle.
 */
export async function preloadLocaleDictionary(
  locale: SiteLocale,
  version?: number,
): Promise<void> {
  if (locale === 'id') {
    return
  }
  if (locale === 'en') {
    await loadEnDictionary()
    return
  }
  await loadCustomDictionary(locale, version)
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
  let formatter: Intl.DateTimeFormat
  try {
    formatter = new Intl.DateTimeFormat(bcp47, options)
  } catch {
    formatter = new Intl.DateTimeFormat('id-ID', options)
  }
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
  let formatter: Intl.NumberFormat
  try {
    formatter = new Intl.NumberFormat(bcp47, options)
  } catch {
    formatter = new Intl.NumberFormat('id-ID', options)
  }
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

/**
 * Strings, dates and numbers in `locale`; English loads as a lazy chunk and
 * dynamic custom language packs load on demand from the API, always falling
 * back cleanly to `idMessages[key]` for untranslated keys.
 */
export function useTranslator(locale: SiteLocale, localeMeta?: SupportedLocale): Translator {
  const version = localeMeta?.version
  const cacheKey = customCacheKey(locale, version)

  const [enDictionary, setEnDictionary] = useState<TranslationDictionary | null>(
    () => loadedEnDictionary,
  )
  const [customEntry, setCustomEntry] = useState<{
    readonly key: string
    readonly dict: PartialDictionary
  } | null>(() => {
    const cached = customDictionaryCache.get(cacheKey)
    return cached !== undefined ? { key: cacheKey, dict: cached } : null
  })

  // Load English lazy chunk on demand.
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

  // Load dynamic custom bundle on demand when locale is neither id nor en.
  useEffect(() => {
    if (locale === 'id' || locale === 'en') {
      return
    }
    const cached = customDictionaryCache.get(cacheKey)
    if (cached !== undefined) {
      return
    }
    let cancelled = false
    void loadCustomDictionary(locale, version)
      .then((dict) => {
        if (!cancelled) {
          setCustomEntry({ key: cacheKey, dict })
        }
      })
      .catch(() => {
        // Keep safe fallback to idMessages if the bundle fails to load.
      })
    return () => {
      cancelled = true
    }
  }, [cacheKey, locale, version])

  const activeDictionary: PartialDictionary = useMemo(() => {
    if (locale === 'id') {
      return idMessages
    }
    if (locale === 'en') {
      return enDictionary ?? loadedEnDictionary ?? idMessages
    }
    const cached = customDictionaryCache.get(cacheKey)
    if (cached !== undefined) {
      return cached
    }
    if (customEntry !== null && customEntry.key === cacheKey) {
      return customEntry.dict
    }
    return idMessages
  }, [cacheKey, customEntry, enDictionary, locale])

  const bcp47 = localeMeta?.bcp47 ?? getLocaleBcp47(locale)

  const t = useCallback(
    (key: TranslationKey, params?: TranslationParams): string => {
      const value = activeDictionary[key]
      const template = value !== undefined && value !== '' ? value : idMessages[key]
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
