import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import {
  ThemeContext,
  isThemeMode,
  isThemeTokenName,
} from './themeContext.ts'
import type {
  ThemeConfig,
  ThemeContextValue,
  ThemeMode,
  ThemeTokenName,
  ThemeTokenOverrides,
} from './themeContext.ts'

export interface ThemeProviderProps {
  readonly children: ReactNode
  readonly defaultMode?: ThemeMode
  readonly initialConfig?: ThemeConfig
  readonly storageKey?: string
}

const DEFAULT_STORAGE_KEY = 'elgo-lms:theme-mode'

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

function readSystemMode(): ThemeMode {
  if (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-color-scheme: dark)').matches
  ) {
    return 'dark'
  }
  return 'light'
}

function resolveInitialMode(
  storageKey: string,
  initialConfigMode?: ThemeMode,
  defaultMode?: ThemeMode,
): ThemeMode {
  return readStoredMode(storageKey) ?? initialConfigMode ?? defaultMode ?? readSystemMode()
}

export function ThemeProvider({
  children,
  defaultMode,
  initialConfig,
  storageKey = DEFAULT_STORAGE_KEY,
}: ThemeProviderProps) {
  const [mode, setModeState] = useState<ThemeMode>(() =>
    resolveInitialMode(storageKey, initialConfig?.mode, defaultMode),
  )
  const [tokenOverrides, setTokenOverrides] = useState<ThemeTokenOverrides>(
    () => ({ ...(initialConfig?.tokens ?? {}) }),
  )
  const appliedTokensRef = useRef<Set<ThemeTokenName>>(new Set())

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
    const rootStyle = document.documentElement.style
    const nextTokens = new Set<ThemeTokenName>()

    for (const [key, value] of Object.entries(tokenOverrides)) {
      if (isThemeTokenName(key) && typeof value === 'string' && value.trim().length > 0) {
        rootStyle.setProperty(key, value.trim())
        nextTokens.add(key)
      }
    }

    for (const previousKey of appliedTokensRef.current) {
      if (!nextTokens.has(previousKey)) {
        rootStyle.removeProperty(previousKey)
      }
    }

    appliedTokensRef.current = nextTokens
  }, [tokenOverrides])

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

  const applyTokenOverrides = useCallback((overrides: ThemeTokenOverrides) => {
    setTokenOverrides((current) => ({ ...current, ...overrides }))
  }, [])

  const applyThemeConfig = useCallback((config: ThemeConfig) => {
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
      tokenOverrides,
      applyTokenOverrides,
      applyThemeConfig,
      resetTokenOverrides,
    }),
    [
      mode,
      setMode,
      toggleMode,
      tokenOverrides,
      applyTokenOverrides,
      applyThemeConfig,
      resetTokenOverrides,
    ],
  )

  return <ThemeContext.Provider value={contextValue}>{children}</ThemeContext.Provider>
}
