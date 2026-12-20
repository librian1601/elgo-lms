import type { BuiltinLocale, SiteLocale } from '../../../api/types.ts'
import type {
  ThemeFontPreset,
  ThemePalette,
  ThemeRadiusPreset,
} from '../../../core/theme/index.ts'

export type LocalizedText = Readonly<Record<BuiltinLocale, string>>

export function pickLocalizedText(text: LocalizedText, locale: SiteLocale): string {
  return locale === 'en' ? text.en : text.id
}

export interface CuratedThemePreset {
  readonly id: string
  readonly name: string
  readonly description: LocalizedText
  readonly font_preset: ThemeFontPreset
  readonly radius_preset: ThemeRadiusPreset
  readonly light: ThemePalette
  readonly dark: ThemePalette
}

export const CURATED_THEME_PRESETS: readonly CuratedThemePreset[] = [
  {
    id: 'paper-and-ink',
    name: 'Paper & Ink Classic',
    description: {
      id: 'Hutan tenang & kertas hangat bawaan elgo-lms.',
      en: 'Calm academic forest and warm parchment defaults.',
    },
    font_preset: 'editorial_serif',
    radius_preset: 'balanced',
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
  },
  {
    id: 'oxford-navy',
    name: 'Oxford Navy',
    description: {
      id: 'Biru universitas klasik dengan aksen kuningan hangat.',
      en: 'Classic university navy paired with warm brass accents.',
    },
    font_preset: 'classic_academic',
    radius_preset: 'sharp',
    light: {
      primary: '#1E3A5F',
      primary_hover: '#162C49',
      accent: '#B47B2B',
      bg: '#F9F9F7',
      surface: '#FFFFFF',
    },
    dark: {
      primary: '#6FA0D8',
      primary_hover: '#83B0E2',
      accent: '#DFAA55',
      bg: '#141618',
      surface: '#1C1F22',
    },
  },
  {
    id: 'botanical-sage',
    name: 'Botanical Sage',
    description: {
      id: 'Hijau herbarium lembut untuk portal sains & riset.',
      en: 'Soft herbarium green suited for science and research portals.',
    },
    font_preset: 'editorial_serif',
    radius_preset: 'soft',
    light: {
      primary: '#3A5A40',
      primary_hover: '#2E4833',
      accent: '#C06C3E',
      bg: '#F7F8F4',
      surface: '#FFFFFF',
    },
    dark: {
      primary: '#7EAD84',
      primary_hover: '#90BC96',
      accent: '#E29264',
      bg: '#141614',
      surface: '#1C1F1C',
    },
  },
  {
    id: 'terracotta-library',
    name: 'Terracotta Library',
    description: {
      id: 'Bata ruang baca perpustakaan di atas kertas linen.',
      en: 'Reading-room terracotta resting over warm linen surfaces.',
    },
    font_preset: 'modern_sans',
    radius_preset: 'balanced',
    light: {
      primary: '#8C3B2B',
      primary_hover: '#702E21',
      accent: '#B87324',
      bg: '#FBF8F5',
      surface: '#FFFFFF',
    },
    dark: {
      primary: '#DF8673',
      primary_hover: '#E79988',
      accent: '#E2A354',
      bg: '#181413',
      surface: '#211C1A',
    },
  },
]

export interface FontPresetOption {
  readonly value: ThemeFontPreset
  readonly label: string
  readonly pairing: string
  readonly summary: LocalizedText
}

export const FONT_PRESET_OPTIONS: readonly FontPresetOption[] = [
  {
    value: 'editorial_serif',
    label: 'Editorial Serif',
    pairing: 'Newsreader + Source Sans 3',
    summary: {
      id: 'Bawaan Warm Studio: tajuk serif berwibawa dan isi teks humanis.',
      en: 'Warm Studio default: expressive serif headings with humanist sans body.',
    },
  },
  {
    value: 'modern_sans',
    label: 'Modern Sans',
    pairing: 'Plus Jakarta Sans + Source Sans 3',
    summary: {
      id: 'Geometris bersih untuk institut teknologi dan vokasi modern.',
      en: 'Clean geometric pairing for technology and vocational institutes.',
    },
  },
  {
    value: 'classic_academic',
    label: 'Classic Academic',
    pairing: 'Lora + Inter',
    summary: {
      id: 'Serif kaligrafi tenang berpadu sans antarmuka yang sangat jelas.',
      en: 'Calm calligraphic serif paired with crisp interface sans.',
    },
  },
]

export interface RadiusPresetOption {
  readonly value: ThemeRadiusPreset
  readonly label: string
  readonly scaleLabel: string
  readonly description: LocalizedText
}

export const RADIUS_PRESET_OPTIONS: readonly RadiusPresetOption[] = [
  {
    value: 'sharp',
    label: 'Sharp',
    scaleLabel: '2px / 4px',
    description: {
      id: 'Tegas ala jurnal cetak & monograf.',
      en: 'Crisp printed-journal geometry.',
    },
  },
  {
    value: 'balanced',
    label: 'Balanced',
    scaleLabel: '4px / 6px',
    description: {
      id: 'Seimbang, bawaan Warm Studio.',
      en: 'Balanced Warm Studio default.',
    },
  },
  {
    value: 'soft',
    label: 'Soft',
    scaleLabel: '6px / 10px',
    description: {
      id: 'Lebih ramah & melengkung halus.',
      en: 'Approachable gently rounded edges.',
    },
  },
]

export type PaletteColorKey = keyof ThemePalette

export interface PaletteFieldMeta {
  readonly key: PaletteColorKey
  readonly label: LocalizedText
  readonly tokenName: string
  readonly hint: LocalizedText
}

export const PALETTE_FIELD_META: readonly PaletteFieldMeta[] = [
  {
    key: 'primary',
    label: { id: 'Warna Utama', en: 'Primary Color' },
    tokenName: '--color-primary',
    hint: {
      id: 'Tombol utama, tautan aktif, dan aksen fokus.',
      en: 'Primary buttons, active links, and focus outlines.',
    },
  },
  {
    key: 'primary_hover',
    label: { id: 'Hover Utama', en: 'Primary Hover' },
    tokenName: '--color-primary-hover',
    hint: {
      id: 'Keadaan saat kursor menyentuh tombol utama.',
      en: 'Hover state for primary interactive controls.',
    },
  },
  {
    key: 'accent',
    label: { id: 'Aksen Sorotan', en: 'Highlight Accent' },
    tokenName: '--color-accent',
    hint: {
      id: 'Indikator progres semester dan sorotan penting.',
      en: 'Term progress indicators and warm highlights.',
    },
  },
  {
    key: 'bg',
    label: { id: 'Latar Halaman', en: 'Page Canvas' },
    tokenName: '--color-bg',
    hint: {
      id: 'Kanvas utama di balik seluruh kartu dan panel.',
      en: 'Main studio canvas behind cards and panels.',
    },
  },
  {
    key: 'surface',
    label: { id: 'Permukaan Kartu', en: 'Card Surface' },
    tokenName: '--color-surface',
    hint: {
      id: 'Header, bilah sisi, kartu, dialog, dan formulir.',
      en: 'Top bar, sidebar, cards, dialogs, and forms.',
    },
  },
]
