import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { retryUnlessSetupRequired } from '../setup/setupMode.ts'
import { fetchActiveTheme, themeQueryKey } from './themeApi.ts'
import {
  MANAGED_THEME_TOKEN_KEYS,
  ThemeContext,
  isThemeMode,
  isThemeTokenName,
} from './themeContext.ts'
import type {
  ThemeContextValue,
  ThemeOverrideConfig,
  ThemeTokenName,
  ThemeTokenOverrides,
} from './themeContext.ts'
import {
  DEFAULT_THEME_CONFIG,
  THEME_MODE_STORAGE_KEY,
  clearCachedThemeConfig,
  deriveThemeCssVariables,
  ensureFontPresetLoaded,
  isThemeMatchingDefaults,
  readCachedThemeConfig,
  writeCachedThemeConfig,
} from './themeTokens.ts'
import type { ThemeConfig, ThemeMode } from './themeTokens.ts'

export interface ThemeProviderProps {
  readonly children: ReactNode
  readonly defaultMode?: ThemeMode
  readonly initialConfig?: ThemeOverrideConfig
  readonly storageKey?: string
}

function readStoredMode(storageKey: string): ThemeMode | null {
  if (typeof window === 'undefined') {
    return null
  }
  try {
    const stored = window.localStorage.getItem(storageKey)
    return isThemeMode(stored) ? stored : null
  } catch {
    return null
  }
}

function resolveInitialMode(
  storageKey: string,
  initialConfigMode?: ThemeMode,
  defaultMode?: ThemeMode,
): ThemeMode {
  return readStoredMode(storageKey) ?? initialConfigMode ?? defaultMode ?? 'light'
}

function updateThemeColorMeta(bgColor: string): void {
  if (typeof document === 'undefined') {
    return
  }
  let meta = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')
  if (meta === null) {
    meta = document.createElement('meta')
    meta.name = 'theme-color'
    document.head.appendChild(meta)
  }
  meta.content = bgColor
}

function formatDocumentTitle(theme: ThemeConfig): string {
  const name = theme.institution_name.trim() || DEFAULT_THEME_CONFIG.institution_name
  const tagline = theme.institution_tagline?.trim()
  if (tagline && tagline.length > 0) {
    return `${name} — ${tagline}`
  }
  return `${name} — Portal Pembelajaran Akademik`
}

export function ThemeProvider({
  children,
  defaultMode,
  initialConfig,
  storageKey = THEME_MODE_STORAGE_KEY,
}: ThemeProviderProps) {
  const queryClient = useQueryClient()

  const [mode, setModeState] = useState<ThemeMode>(() =>
    resolveInitialMode(storageKey, initialConfig?.mode, defaultMode),
  )
  const [cachedTheme, setCachedTheme] = useState<ThemeConfig>(
    () => readCachedThemeConfig() ?? DEFAULT_THEME_CONFIG,
  )
  const [tokenOverrides, setTokenOverrides] = useState<ThemeTokenOverrides>(
    () => ({ ...(initialConfig?.tokens ?? {}) }),
  )
  const appliedTokensRef = useRef<Set<ThemeTokenName>>(new Set(MANAGED_THEME_TOKEN_KEYS))

  // Non-blocking boot fetch: renders immediately from local cache / defaults,
  // then seamlessly reconciles with the authoritative server theme.json.
  const themeQuery = useQuery<ThemeConfig, Error>({
    queryKey: themeQueryKey,
    queryFn: ({ signal }) => fetchActiveTheme(signal),
    staleTime: 60_000,
    retry: retryUnlessSetupRequired(1),
  })

  const activeTheme = themeQuery.data ?? cachedTheme

  useEffect(() => {
    const serverTheme = themeQuery.data
    if (serverTheme === undefined) {
      return
    }
    if (serverTheme.is_default) {
      clearCachedThemeConfig()
    } else {
      writeCachedThemeConfig(serverTheme)
    }
  }, [themeQuery.data])

  useEffect(() => {
    if (typeof document === 'undefined') {
      return
    }
    document.documentElement.dataset.theme = mode
    try {
      window.localStorage.setItem(storageKey, mode)
    } catch {
      // Ignore storage write errors in restricted browsing contexts.
    }
  }, [mode, storageKey])

  useEffect(() => {
    if (typeof document === 'undefined') {
      return
    }
    ensureFontPresetLoaded(activeTheme.font_preset)
    document.title = formatDocumentTitle(activeTheme)

    const rootStyle = document.documentElement.style
    const nextTokens = new Map<ThemeTokenName, string>()

    if (!activeTheme.is_default || !isThemeMatchingDefaults(activeTheme)) {
      const derived = deriveThemeCssVariables(activeTheme, mode)
      for (const [key, value] of Object.entries(derived)) {
        if (isThemeTokenName(key)) {
          nextTokens.set(key, value)
        }
      }
    }

    for (const [key, value] of Object.entries(tokenOverrides)) {
      if (isThemeTokenName(key) && typeof value === 'string' && value.trim().length > 0) {
        nextTokens.set(key, value.trim())
      }
    }

    for (const [key, value] of nextTokens) {
      rootStyle.setProperty(key, value)
    }

    // Remove every managed or previously applied inline property that is no longer active.
    const removableKeys = new Set<ThemeTokenName>([
      ...MANAGED_THEME_TOKEN_KEYS,
      ...appliedTokensRef.current,
    ])
    for (const key of removableKeys) {
      if (!nextTokens.has(key)) {
        rootStyle.removeProperty(key)
      }
    }

    appliedTokensRef.current = new Set(nextTokens.keys())

    const activeBg =
      nextTokens.get('--color-bg') ??
      (mode === 'dark' ? DEFAULT_THEME_CONFIG.dark.bg : DEFAULT_THEME_CONFIG.light.bg)
    updateThemeColorMeta(activeBg)
  }, [activeTheme, mode, tokenOverrides])

  useEffect(() => {
    return () => {
      if (typeof document === 'undefined') {
        return
      }
      const rootStyle = document.documentElement.style
      for (const key of appliedTokensRef.current) {
        rootStyle.removeProperty(key)
      }
      appliedTokensRef.current.clear()
    }
  }, [])

  const setMode = useCallback((nextMode: ThemeMode) => {
    setModeState(nextMode)
  }, [])

  const toggleMode = useCallback(() => {
    setModeState((current) => (current === 'dark' ? 'light' : 'dark'))
  }, [])

  const syncTheme = useCallback(
    (nextTheme: ThemeConfig) => {
      setCachedTheme(nextTheme)
      queryClient.setQueryData<ThemeConfig>(themeQueryKey, nextTheme)
      if (nextTheme.is_default) {
        clearCachedThemeConfig()
      } else {
        writeCachedThemeConfig(nextTheme)
      }
    },
    [queryClient],
  )

  const applyTokenOverrides = useCallback((overrides: ThemeTokenOverrides) => {
    setTokenOverrides((current) => ({ ...current, ...overrides }))
  }, [])

  const applyThemeConfig = useCallback((config: ThemeOverrideConfig) => {
    if (config.mode !== undefined) {
      setModeState(config.mode)
    }
    if (config.tokens !== undefined) {
      setTokenOverrides({ ...config.tokens })
    }
  }, [])

  const resetTokenOverrides = useCallback(() => {
    setTokenOverrides({})
  }, [])

  const contextValue = useMemo<ThemeContextValue>(
    () => ({
      mode,
      setMode,
      toggleMode,
      theme: activeTheme,
      isThemeSyncing: themeQuery.isFetching,
      syncTheme,
      tokenOverrides,
      applyTokenOverrides,
      applyThemeConfig,
      resetTokenOverrides,
    }),
    [
      mode,
      setMode,
      toggleMode,
      activeTheme,
      themeQuery.isFetching,
      syncTheme,
      tokenOverrides,
      applyTokenOverrides,
      applyThemeConfig,
      resetTokenOverrides,
    ],
  )

  return <ThemeContext.Provider value={contextValue}>{children}</ThemeContext.Provider>
}
