import type {
  ThemeFontPreset,
  ThemePalette,
  ThemeRadiusPreset,
} from '../../../core/theme/index.ts'

export interface CuratedThemePreset {
  readonly id: string
  readonly name: string
  readonly description: string
  readonly font_preset: ThemeFontPreset
  readonly radius_preset: ThemeRadiusPreset
  readonly light: ThemePalette
  readonly dark: ThemePalette
}

export const CURATED_THEME_PRESETS: readonly CuratedThemePreset[] = [
  {
    id: 'paper-and-ink',
    name: 'Paper & Ink Classic',
    description: 'Hutan tenang & kertas hangat bawaan elgo-lms.',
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
    description: 'Biru universitas klasik dengan aksen kuningan hangat.',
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
    description: 'Hijau herbarium lembut untuk portal sains & riset.',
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
    description: 'Bata ruang baca perpustakaan di atas kertas linen.',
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
  readonly summary: string
}

export const FONT_PRESET_OPTIONS: readonly FontPresetOption[] = [
  {
    value: 'editorial_serif',
    label: 'Editorial Serif',
    pairing: 'Newsreader + Source Sans 3',
    summary: 'Bawaan Paper & Ink: tajuk serif berwibawa dan isi teks humanis.',
  },
  {
    value: 'modern_sans',
    label: 'Modern Sans',
    pairing: 'Plus Jakarta Sans + Source Sans 3',
    summary: 'Geometris bersih untuk institut teknologi dan vokasi modern.',
  },
  {
    value: 'classic_academic',
    label: 'Classic Academic',
    pairing: 'Lora + Inter',
    summary: 'Serif kaligrafi tenang berpadu sans antarmuka yang sangat jelas.',
  },
]

export interface RadiusPresetOption {
  readonly value: ThemeRadiusPreset
  readonly label: string
  readonly scaleLabel: string
  readonly description: string
}

export const RADIUS_PRESET_OPTIONS: readonly RadiusPresetOption[] = [
  {
    value: 'sharp',
    label: 'Sharp',
    scaleLabel: '2px / 4px',
    description: 'Tegas ala jurnal cetak & monograf.',
  },
  {
    value: 'balanced',
    label: 'Balanced',
    scaleLabel: '4px / 6px',
    description: 'Seimbang, bawaan Paper & Ink.',
  },
  {
    value: 'soft',
    label: 'Soft',
    scaleLabel: '6px / 10px',
    description: 'Lebih ramah & melengkung halus.',
  },
]

export type PaletteColorKey = keyof ThemePalette

export interface PaletteFieldMeta {
  readonly key: PaletteColorKey
  readonly label: string
  readonly tokenName: string
  readonly hint: string
}

export const PALETTE_FIELD_META: readonly PaletteFieldMeta[] = [
  {
    key: 'primary',
    label: 'Warna Utama',
    tokenName: '--color-primary',
    hint: 'Tombol utama, tautan aktif, dan aksen fokus.',
  },
  {
    key: 'primary_hover',
    label: 'Hover Utama',
    tokenName: '--color-primary-hover',
    hint: 'Keadaan saat kursor menyentuh tombol utama.',
  },
  {
    key: 'accent',
    label: 'Aksen Sorotan',
    tokenName: '--color-accent',
    hint: 'Indikator progres semester dan sorotan penting.',
  },
  {
    key: 'bg',
    label: 'Latar Halaman',
    tokenName: '--color-bg',
    hint: 'Kanvas utama di balik seluruh panel.',
  },
  {
    key: 'surface',
    label: 'Permukaan Panel',
    tokenName: '--color-surface',
    hint: 'Header, sidebar, dialog, dan formulir.',
  },
]
