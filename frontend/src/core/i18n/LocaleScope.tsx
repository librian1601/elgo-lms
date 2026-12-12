import { useEffect, useMemo } from 'react'
import type { ReactNode } from 'react'
import type { SiteLocale } from '../../api/types.ts'
import { I18nContext, useI18n } from './i18nContext.ts'
import type { I18nContextValue } from './i18nContext.ts'
import { getLocaleDirection } from './storage.ts'
import { useTranslator } from './translator.ts'

export interface LocaleScopeProps {
  readonly locale: SiteLocale
  readonly children: ReactNode
}

/**
 * Renders children in locale instead of the site locale. The web installer uses
 * it: it runs before the site has a locale, in the language its operator picks.
 * Load the dictionary first (preloadLocaleDictionary) for an instant switch.
 */
export function LocaleScope({ locale, children }: LocaleScopeProps) {
  const site = useI18n()
  const translator = useTranslator(locale)
  const dir = getLocaleDirection(locale)

  useEffect(() => {
    const root = document.documentElement
    const previous = { lang: root.lang, dir: root.dir }
    root.lang = locale
    root.dir = dir
    return () => {
      root.lang = previous.lang
      root.dir = previous.dir
    }
  }, [dir, locale])

  const value = useMemo<I18nContextValue>(
    () => ({ ...site, ...translator, locale, dir }),
    [site, translator, locale, dir],
  )
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}
