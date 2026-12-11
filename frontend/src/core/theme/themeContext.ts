import { createContext, useContext } from 'react'
import type { ThemeConfig, ThemeMode } from './themeTokens.ts'

export const THEME_TOKEN_NAMES = [
  '--color-bg',
  '--color-surface',
  '--color-surface-muted',
  '--color-text',
  '--color-text-muted',
  '--color-border',
  '--color-primary',
  '--color-primary-hover',
  '--color-primary-foreground',
  '--color-accent',
  '--color-accent-soft',
  '--color-accent-foreground',
  '--color-accent-contrast',
  '--color-success',
  '--color-success-soft',
  '--color-success-foreground',
  '--color-warning',
  '--color-warning-soft',
  '--color-warning-foreground',
  '--color-danger',
  '--color-danger-soft',
  '--color-danger-foreground',
  '--color-overlay',
  '--color-activity-page-bg',
  '--color-activity-page-fg',
  '--color-activity-resource-bg',
  '--color-activity-resource-fg',
  '--color-activity-assignment-bg',
  '--color-activity-assignment-fg',
  '--color-activity-quiz-bg',
  '--color-activity-quiz-fg',
  '--radius-sm',
  '--radius-md',
  '--radius-lg',
  '--shadow-sm',
  '--shadow-card',
  '--shadow-card-hover',
  '--shadow-popover',
  '--shadow-md',
  '--transition-fast',
  '--transition-base',
  '--font-display',
  '--font-sans',
  '--font-mono',
] as const

export const MANAGED_THEME_TOKEN_KEYS: readonly ThemeTokenName[] = [
  '--color-bg',
  '--color-surface',
  '--color-surface-muted',
  '--color-border',
  '--color-primary',
  '--color-primary-hover',
  '--color-primary-foreground',
  '--color-accent',
  '--color-accent-soft',
  '--color-accent-foreground',
  '--color-accent-contrast',
  '--radius-sm',
  '--radius-md',
  '--radius-lg',
  '--font-display',
  '--font-sans',
]

export type ThemeTokenName = (typeof THEME_TOKEN_NAMES)[number]

export type ThemeTokenOverrides = Partial<Record<ThemeTokenName, string>>

export interface ThemeOverrideConfig {
  readonly mode?: ThemeMode
  readonly tokens?: ThemeTokenOverrides
}

export interface ThemeContextValue {
  readonly mode: ThemeMode
  readonly setMode: (mode: ThemeMode) => void
  readonly toggleMode: () => void
  readonly theme: ThemeConfig
  readonly isThemeSyncing: boolean
  readonly syncTheme: (nextTheme: ThemeConfig) => void
  readonly tokenOverrides: ThemeTokenOverrides
  readonly applyTokenOverrides: (overrides: ThemeTokenOverrides) => void
  readonly applyThemeConfig: (config: ThemeOverrideConfig) => void
  readonly resetTokenOverrides: () => void
}

const THEME_TOKEN_SET: ReadonlySet<string> = new Set<string>(THEME_TOKEN_NAMES)

export function isThemeMode(value: unknown): value is ThemeMode {
  return value === 'light' || value === 'dark'
}

export function isThemeTokenName(value: string): value is ThemeTokenName {
  return THEME_TOKEN_SET.has(value)
}

export function parseThemeOverrideConfig(input: unknown): ThemeOverrideConfig {
  if (typeof input !== 'object' || input === null) {
    return {}
  }

  const record = input as Record<string, unknown>
  const mode = isThemeMode(record['mode']) ? record['mode'] : undefined

  let tokens: ThemeTokenOverrides | undefined
  const rawTokens = record['tokens']
  if (typeof rawTokens === 'object' && rawTokens !== null) {
    const parsedTokens: ThemeTokenOverrides = {}
    for (const [key, value] of Object.entries(rawTokens)) {
      if (isThemeTokenName(key) && typeof value === 'string' && value.trim().length > 0) {
        parsedTokens[key] = value.trim()
      }
    }
    if (Object.keys(parsedTokens).length > 0) {
      tokens = parsedTokens
    }
  }

  return {
    ...(mode !== undefined ? { mode } : {}),
    ...(tokens !== undefined ? { tokens } : {}),
  }
}

export const ThemeContext = createContext<ThemeContextValue | null>(null)

export function useTheme(): ThemeContextValue {
  const context = useContext(ThemeContext)
  if (context === null) {
    throw new Error('useTheme must be used within a ThemeProvider')
  }
  return context
}
