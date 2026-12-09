import type { components } from '../../api/generated/schema.d.ts'
import { API_BASE_URL, isRecord } from '../../api/types.ts'

export type ThemeConfig = components['schemas']['ThemeConfig']
export type ThemePalette = components['schemas']['ThemePalette']
export type ThemeRadiusPreset = components['schemas']['ThemeRadiusPreset']
export type ThemeFontPreset = components['schemas']['ThemeFontPreset']
export type UpdateThemeRequest = components['schemas']['UpdateThemeRequest']
export type ThemeLogoUploadResponse = components['schemas']['ThemeLogoUploadResponse']

export type ThemeMode = 'light' | 'dark'

export const THEME_MODE_STORAGE_KEY = 'elgo-lms:theme-mode'
export const THEME_TOKENS_STORAGE_KEY = 'elgo-lms:theme-tokens:v1'

export const DEFAULT_THEME_CONFIG: ThemeConfig = {
  institution_name: 'elgo-lms',
  institution_tagline: 'Portal e-learning akademik',
  radius_preset: 'balanced',
  font_preset: 'editorial_serif',
  light: {
    primary: '#1F4E46',
    primary_hover: '#183D37',
    accent: '#D97736',
    bg: '#FAF9F6',
    surface: '#FFFFFF',
  },
  dark: {
    primary: '#4F9A8B',
    primary_hover: '#5EAB9C',
    accent: '#E5945A',
    bg: '#151513',
    surface: '#1D1D1A',
  },
  is_default: true,
  updated_at: '2026-01-01T00:00:00Z',
}

export const LIGHT_INK_HEX = '#1C1B18'
export const LIGHT_PAPER_HEX = '#FAF9F6'
export const DARK_INK_HEX = '#F1EFEA'
export const DARK_CHARCOAL_HEX = '#151513'

export const RADIUS_PRESET_TOKENS: Readonly<
  Record<
    ThemeRadiusPreset,
    Readonly<{ '--radius-sm': string; '--radius-md': string; '--radius-lg': string }>
  >
> = {
  sharp: {
    '--radius-sm': '0.125rem',
    '--radius-md': '0.25rem',
    '--radius-lg': '0.25rem',
  },
  balanced: {
    '--radius-sm': '0.25rem',
    '--radius-md': '0.375rem',
    '--radius-lg': '0.375rem',
  },
  soft: {
    '--radius-sm': '0.375rem',
    '--radius-md': '0.625rem',
    '--radius-lg': '0.75rem',
  },
}

export const FONT_PRESET_TOKENS: Readonly<
  Record<ThemeFontPreset, Readonly<{ '--font-display': string; '--font-sans': string }>>
> = {
  editorial_serif: {
    '--font-display': '"Newsreader", Georgia, "Times New Roman", serif',
    '--font-sans':
      '"Source Sans 3", ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
  },
  modern_sans: {
    '--font-display':
      '"Plus Jakarta Sans", ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
    '--font-sans':
      '"Source Sans 3", ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
  },
  classic_academic: {
    '--font-display': '"Lora", Georgia, "Times New Roman", serif',
    '--font-sans':
      '"Inter", ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
  },
}

const FONT_PRESET_STYLESHEETS: Readonly<Partial<Record<ThemeFontPreset, string>>> = {
  modern_sans:
    'https://fonts.googleapis.com/css2?family=Plus+Jakarta+Sans:wght@500;600;700&display=swap',
  classic_academic:
    'https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600&family=Lora:ital,wght@0,500;0,600;1,500&display=swap',
}

const HEX_COLOR_REGEX = /^#[0-9A-Fa-f]{6}$/
const LOCAL_LOGO_PATH_REGEX =
  /^\/api\/v1\/theme\/logo\/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(png|jpg|webp)$/
const BLOCKED_LOGO_EXTENSIONS = new Set([
  '.svg',
  '.svgz',
  '.html',
  '.htm',
  '.xhtml',
  '.js',
  '.mjs',
  '.xml',
])

export function isHexColor(value: unknown): value is string {
  return typeof value === 'string' && HEX_COLOR_REGEX.test(value.trim())
}

export function normalizeHex(value: string): string {
  return value.trim().toUpperCase()
}

export function isThemeRadiusPreset(value: unknown): value is ThemeRadiusPreset {
  return value === 'sharp' || value === 'balanced' || value === 'soft'
}

export function isThemeFontPreset(value: unknown): value is ThemeFontPreset {
  return value === 'editorial_serif' || value === 'modern_sans' || value === 'classic_academic'
}

export function isSafeThemeLogoUrl(raw: unknown): raw is string {
  if (typeof raw !== 'string') {
    return false
  }
  const trimmed = raw.trim()
  if (trimmed.length === 0) {
    return true
  }
  if (trimmed.length > 2048 || /\s/.test(trimmed)) {
    return false
  }
  if (LOCAL_LOGO_PATH_REGEX.test(trimmed)) {
    return true
  }
  try {
    const parsed = new URL(trimmed)
    if (parsed.protocol !== 'https:' || parsed.hostname.length === 0) {
      return false
    }
    if (parsed.username.length > 0 || parsed.password.length > 0) {
      return false
    }
    const lowerPath = parsed.pathname.toLowerCase()
    for (const ext of BLOCKED_LOGO_EXTENSIONS) {
      if (lowerPath.endsWith(ext)) {
        return false
      }
    }
    return true
  } catch {
    return false
  }
}

export function resolveThemeLogoUrl(raw: string | undefined): string | null {
  if (raw === undefined) {
    return null
  }
  const trimmed = raw.trim()
  if (trimmed.length === 0 || !isSafeThemeLogoUrl(trimmed)) {
    return null
  }
  if (LOCAL_LOGO_PATH_REGEX.test(trimmed)) {
    return `${API_BASE_URL}${trimmed}`
  }
  return trimmed
}

export function isThemePalette(value: unknown): value is ThemePalette {
  if (!isRecord(value)) {
    return false
  }
  return (
    isHexColor(value['primary']) &&
    isHexColor(value['primary_hover']) &&
    isHexColor(value['accent']) &&
    isHexColor(value['bg']) &&
    isHexColor(value['surface'])
  )
}

export function isThemeConfig(value: unknown): value is ThemeConfig {
  if (!isRecord(value)) {
    return false
  }
  const tagline = value['institution_tagline']
  const logoUrl = value['logo_url']
  return (
    typeof value['institution_name'] === 'string' &&
    value['institution_name'].trim().length > 0 &&
    value['institution_name'].trim().length <= 80 &&
    (tagline === undefined || (typeof tagline === 'string' && tagline.length <= 160)) &&
    (logoUrl === undefined || isSafeThemeLogoUrl(logoUrl)) &&
    isThemeRadiusPreset(value['radius_preset']) &&
    isThemeFontPreset(value['font_preset']) &&
    isThemePalette(value['light']) &&
    isThemePalette(value['dark']) &&
    typeof value['is_default'] === 'boolean' &&
    typeof value['updated_at'] === 'string'
  )
}

export function isThemeLogoUploadResponse(value: unknown): value is ThemeLogoUploadResponse {
  if (!isRecord(value)) {
    return false
  }
  return (
    typeof value['logo_url'] === 'string' &&
    LOCAL_LOGO_PATH_REGEX.test(value['logo_url']) &&
    typeof value['content_type'] === 'string' &&
    typeof value['file_size'] === 'number'
  )
}

export type ThemeDraft = UpdateThemeRequest

export function themeConfigToDraft(config: ThemeConfig): ThemeDraft {
  return {
    institution_name: config.institution_name,
    institution_tagline: config.institution_tagline ?? '',
    logo_url: config.logo_url ?? '',
    radius_preset: config.radius_preset,
    font_preset: config.font_preset,
    light: { ...config.light },
    dark: { ...config.dark },
  }
}

export type ParseImportResult =
  | { readonly ok: true; readonly draft: ThemeDraft }
  | { readonly ok: false; readonly error: string }

export function parseImportedThemeJson(raw: unknown): ParseImportResult {
  if (!isRecord(raw)) {
    return { ok: false, error: 'Berkas theme.json harus berupa objek JSON yang valid.' }
  }

  const rawName = raw['institution_name']
  if (typeof rawName !== 'string' || rawName.trim().length === 0 || rawName.trim().length > 80) {
    return { ok: false, error: 'Kolom institution_name wajib berupa teks 1–80 karakter.' }
  }

  const rawTagline = raw['institution_tagline']
  if (rawTagline !== undefined && (typeof rawTagline !== 'string' || rawTagline.trim().length > 160)) {
    return { ok: false, error: 'Kolom institution_tagline maksimal 160 karakter.' }
  }

  const rawLogo = raw['logo_url']
  if (rawLogo !== undefined && !isSafeThemeLogoUrl(rawLogo)) {
    return {
      ok: false,
      error: 'Kolom logo_url harus berupa URL https:// yang aman (tanpa SVG/HTML) atau path unggahan portal.',
    }
  }

  const radius = raw['radius_preset']
  if (!isThemeRadiusPreset(radius)) {
    return { ok: false, error: 'Kolom radius_preset harus bernilai sharp, balanced, atau soft.' }
  }

  const font = raw['font_preset']
  if (!isThemeFontPreset(font)) {
    return {
      ok: false,
      error: 'Kolom font_preset harus bernilai editorial_serif, modern_sans, atau classic_academic.',
    }
  }

  const light = raw['light']
  if (!isThemePalette(light)) {
    return {
      ok: false,
      error: 'Palet light harus memiliki primary, primary_hover, accent, bg, dan surface dalam format #RRGGBB.',
    }
  }

  const dark = raw['dark']
  if (!isThemePalette(dark)) {
    return {
      ok: false,
      error: 'Palet dark harus memiliki primary, primary_hover, accent, bg, dan surface dalam format #RRGGBB.',
    }
  }

  return {
    ok: true,
    draft: {
      institution_name: rawName.trim(),
      institution_tagline: typeof rawTagline === 'string' ? rawTagline.trim() : '',
      logo_url: typeof rawLogo === 'string' ? rawLogo.trim() : '',
      radius_preset: radius,
      font_preset: font,
      light: {
        primary: normalizeHex(light.primary),
        primary_hover: normalizeHex(light.primary_hover),
        accent: normalizeHex(light.accent),
        bg: normalizeHex(light.bg),
        surface: normalizeHex(light.surface),
      },
      dark: {
        primary: normalizeHex(dark.primary),
        primary_hover: normalizeHex(dark.primary_hover),
        accent: normalizeHex(dark.accent),
        bg: normalizeHex(dark.bg),
        surface: normalizeHex(dark.surface),
      },
    },
  }
}

// ---- Color math & WCAG 2.1 contrast ----

interface RgbTuple {
  readonly r: number
  readonly g: number
  readonly b: number
}

function parseHexToRgb(hex: string): RgbTuple {
  const clean = hex.trim()
  if (!HEX_COLOR_REGEX.test(clean)) {
    return { r: 0, g: 0, b: 0 }
  }
  return {
    r: Number.parseInt(clean.slice(1, 3), 16),
    g: Number.parseInt(clean.slice(3, 5), 16),
    b: Number.parseInt(clean.slice(5, 7), 16),
  }
}

function rgbToHex({ r, g, b }: RgbTuple): string {
  const clamp = (n: number): string =>
    Math.max(0, Math.min(255, Math.round(n)))
      .toString(16)
      .padStart(2, '0')
      .toUpperCase()
  return `#${clamp(r)}${clamp(g)}${clamp(b)}`
}

function mixHex(hexA: string, hexB: string, weightA: number): string {
  const a = parseHexToRgb(hexA)
  const b = parseHexToRgb(hexB)
  const w = Math.max(0, Math.min(1, weightA))
  return rgbToHex({
    r: a.r * w + b.r * (1 - w),
    g: a.g * w + b.g * (1 - w),
    b: a.b * w + b.b * (1 - w),
  })
}

function linearizeChannel(channel: number): number {
  const sRgb = channel / 255
  return sRgb <= 0.04045 ? sRgb / 12.92 : ((sRgb + 0.055) / 1.055) ** 2.4
}

export function relativeLuminance(hex: string): number {
  const { r, g, b } = parseHexToRgb(hex)
  return (
    0.2126 * linearizeChannel(r) +
    0.7152 * linearizeChannel(g) +
    0.0722 * linearizeChannel(b)
  )
}

export function contrastRatio(hexA: string, hexB: string): number {
  const lumA = relativeLuminance(hexA)
  const lumB = relativeLuminance(hexB)
  const hi = Math.max(lumA, lumB)
  const lo = Math.min(lumA, lumB)
  return (hi + 0.05) / (lo + 0.05)
}

export function pickReadableForeground(bgHex: string, mode: ThemeMode): string {
  const darkCandidate = mode === 'dark' ? DARK_CHARCOAL_HEX : LIGHT_INK_HEX
  const lightCandidate = mode === 'dark' ? DARK_INK_HEX : LIGHT_PAPER_HEX
  return contrastRatio(bgHex, lightCandidate) >= contrastRatio(bgHex, darkCandidate)
    ? lightCandidate
    : darkCandidate
}

function deriveAccentForeground(accentHex: string, softBgHex: string, surfaceHex: string, mode: ThemeMode): string {
  const target = mode === 'dark' ? DARK_INK_HEX : LIGHT_INK_HEX
  for (let step = 0; step <= 10; step++) {
    const candidate = mixHex(target, accentHex, step * 0.1)
    if (
      contrastRatio(candidate, softBgHex) >= 4.5 &&
      contrastRatio(candidate, surfaceHex) >= 4.5
    ) {
      return candidate
    }
  }
  return target
}

function palettesMatch(a: ThemePalette, b: ThemePalette): boolean {
  return (
    normalizeHex(a.primary) === normalizeHex(b.primary) &&
    normalizeHex(a.primary_hover) === normalizeHex(b.primary_hover) &&
    normalizeHex(a.accent) === normalizeHex(b.accent) &&
    normalizeHex(a.bg) === normalizeHex(b.bg) &&
    normalizeHex(a.surface) === normalizeHex(b.surface)
  )
}

export function isThemeMatchingDefaults(theme: Pick<ThemeConfig, 'radius_preset' | 'font_preset' | 'light' | 'dark'>): boolean {
  return (
    theme.radius_preset === DEFAULT_THEME_CONFIG.radius_preset &&
    theme.font_preset === DEFAULT_THEME_CONFIG.font_preset &&
    palettesMatch(theme.light, DEFAULT_THEME_CONFIG.light) &&
    palettesMatch(theme.dark, DEFAULT_THEME_CONFIG.dark)
  )
}

export type DerivedThemeCssVars = Readonly<Record<string, string>>

/**
 * Computes the complete set of semantic CSS custom properties for a theme + mode.
 * Safe for both root application and isolated live-preview containers.
 */
export function deriveThemeCssVariables(
  theme: Pick<ThemeConfig, 'radius_preset' | 'font_preset' | 'light' | 'dark'>,
  mode: ThemeMode,
): DerivedThemeCssVars {
  const palette = mode === 'dark' ? theme.dark : theme.light
  const defaultPalette = mode === 'dark' ? DEFAULT_THEME_CONFIG.dark : DEFAULT_THEME_CONFIG.light
  const isDefaultAccent =
    normalizeHex(palette.accent) === defaultPalette.accent &&
    normalizeHex(palette.surface) === defaultPalette.surface
  const isDefaultSurfaces =
    normalizeHex(palette.bg) === defaultPalette.bg &&
    normalizeHex(palette.surface) === defaultPalette.surface

  const primary = normalizeHex(palette.primary)
  const primaryHover = normalizeHex(palette.primary_hover)
  const accent = normalizeHex(palette.accent)
  const bg = normalizeHex(palette.bg)
  const surface = normalizeHex(palette.surface)

  const primaryForeground = pickReadableForeground(primary, mode)
  const accentSoft = isDefaultAccent
    ? mode === 'dark'
      ? '#2E231B'
      : '#FBF0E6'
    : mixHex(accent, surface, mode === 'dark' ? 0.2 : 0.12)
  const accentForeground = isDefaultAccent
    ? mode === 'dark'
      ? '#F4BA8D'
      : '#8F4716'
    : deriveAccentForeground(accent, accentSoft, surface, mode)
  const accentContrast = pickReadableForeground(accent, mode)

  const ink = mode === 'dark' ? DARK_INK_HEX : LIGHT_INK_HEX
  const surfaceMuted = isDefaultSurfaces
    ? mode === 'dark'
      ? '#262622'
      : '#F2F0EB'
    : mode === 'dark'
      ? mixHex(ink, surface, 0.06)
      : mixHex(ink, bg, 0.045)
  const border = isDefaultSurfaces
    ? mode === 'dark'
      ? '#32322D'
      : '#E5E2DC'
    : mode === 'dark'
      ? mixHex(ink, surface, 0.13)
      : mixHex(ink, bg, 0.11)

  const radiusTokens = RADIUS_PRESET_TOKENS[theme.radius_preset]
  const fontTokens = FONT_PRESET_TOKENS[theme.font_preset]

  return {
    '--color-bg': bg,
    '--color-surface': surface,
    '--color-surface-muted': surfaceMuted,
    '--color-border': border,
    '--color-primary': primary,
    '--color-primary-hover': primaryHover,
    '--color-primary-foreground': primaryForeground,
    '--color-accent': accent,
    '--color-accent-soft': accentSoft,
    '--color-accent-foreground': accentForeground,
    '--color-accent-contrast': accentContrast,
    '--radius-sm': radiusTokens['--radius-sm'],
    '--radius-md': radiusTokens['--radius-md'],
    '--radius-lg': radiusTokens['--radius-lg'],
    '--font-display': fontTokens['--font-display'],
    '--font-sans': fontTokens['--font-sans'],
  }
}

/**
 * Loads the curated Google Fonts stylesheet for a non-default typography preset.
 * Only static allowlisted URLs are ever injected.
 */
export function ensureFontPresetLoaded(preset: ThemeFontPreset): void {
  if (typeof document === 'undefined') {
    return
  }
  const href = FONT_PRESET_STYLESHEETS[preset]
  if (href === undefined) {
    return
  }
  const selector = `link[data-elgo-font-preset="${preset}"]`
  if (document.head.querySelector(selector) !== null) {
    return
  }
  const link = document.createElement('link')
  link.rel = 'stylesheet'
  link.href = href
  link.dataset.elgoFontPreset = preset
  document.head.appendChild(link)
}

export function readCachedThemeConfig(): ThemeConfig | null {
  if (typeof window === 'undefined') {
    return null
  }
  try {
    const raw = window.localStorage.getItem(THEME_TOKENS_STORAGE_KEY)
    if (raw === null) {
      return null
    }
    const parsed: unknown = JSON.parse(raw)
    return isThemeConfig(parsed) ? parsed : null
  } catch {
    return null
  }
}

export function writeCachedThemeConfig(config: ThemeConfig): void {
  if (typeof window === 'undefined') {
    return
  }
  try {
    window.localStorage.setItem(THEME_TOKENS_STORAGE_KEY, JSON.stringify(config))
  } catch {
    // Ignore storage quota or privacy-mode errors.
  }
}

export function clearCachedThemeConfig(): void {
  if (typeof window === 'undefined') {
    return
  }
  try {
    window.localStorage.removeItem(THEME_TOKENS_STORAGE_KEY)
  } catch {
    // Ignore storage errors.
  }
}
