import { BookOpen, Moon, Search, Sun } from 'lucide-react'
import { useMemo } from 'react'
import type { CSSProperties } from 'react'
import { BrandLogo } from '../../../components/layout/BrandLogo.tsx'
import { Button, cn } from '../../../components/ui/index.ts'
import {
  DEFAULT_THEME_CONFIG,
  deriveThemeCssVariables,
  isThemePalette,
} from '../../../core/theme/index.ts'
import type { ThemeDraft, ThemeMode } from '../../../core/theme/index.ts'

export interface ThemeLivePreviewProps {
  readonly draft: ThemeDraft
  readonly previewMode: ThemeMode
  readonly onChangePreviewMode: (nextMode: ThemeMode) => void
}

export function ThemeLivePreview({
  draft,
  previewMode,
  onChangePreviewMode,
}: ThemeLivePreviewProps) {
  const previewStyle = useMemo<CSSProperties>(() => {
    const safeLight = isThemePalette(draft.light) ? draft.light : DEFAULT_THEME_CONFIG.light
    const safeDark = isThemePalette(draft.dark) ? draft.dark : DEFAULT_THEME_CONFIG.dark
    const vars = deriveThemeCssVariables(
      {
        radius_preset: draft.radius_preset,
        font_preset: draft.font_preset,
        light: safeLight,
        dark: safeDark,
      },
      previewMode,
    )
    return vars as CSSProperties
  }, [draft.dark, draft.font_preset, draft.light, draft.radius_preset, previewMode])

  const displayName = draft.institution_name.trim() || 'elgo-lms'
  const displayTagline = draft.institution_tagline?.trim() || 'Portal e-learning akademik'

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-3">
        <div>
          <h2 className="font-display text-lg font-medium tracking-tight text-foreground">
            Pratinjau langsung
          </h2>
          <p className="text-xs text-text-muted">
            Terisolasi dari tema aktif hingga perubahan disimpan.
          </p>
        </div>

        <div
          role="group"
          aria-label="Mode pratinjau"
          className="inline-flex rounded-sm border border-border bg-surface p-0.5"
        >
          <button
            type="button"
            aria-pressed={previewMode === 'light'}
            onClick={() => onChangePreviewMode('light')}
            className={cn(
              'inline-flex cursor-pointer items-center gap-1.5 rounded-sm px-2.5 py-1 text-xs font-medium transition-colors',
              'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
              previewMode === 'light'
                ? 'bg-surface-muted text-foreground'
                : 'text-text-muted hover:text-foreground',
            )}
          >
            <Sun className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Terang</span>
          </button>
          <button
            type="button"
            aria-pressed={previewMode === 'dark'}
            onClick={() => onChangePreviewMode('dark')}
            className={cn(
              'inline-flex cursor-pointer items-center gap-1.5 rounded-sm px-2.5 py-1 text-xs font-medium transition-colors',
              'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
              previewMode === 'dark'
                ? 'bg-surface-muted text-foreground'
                : 'text-text-muted hover:text-foreground',
            )}
          >
            <Moon className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Gelap</span>
          </button>
        </div>
      </div>

      {/* Isolated live specimen canvas: scoped data-theme + draft CSS custom properties */}
      <div
        data-theme={previewMode}
        style={previewStyle}
        aria-label="Pratinjau mini portal akademik"
        className="overflow-hidden rounded-md border border-border bg-bg font-sans text-foreground shadow-sm"
      >
        {/* Mini portal header */}
        <div className="flex items-center justify-between gap-3 border-b border-border bg-surface px-4 py-3">
          <BrandLogo
            compact
            institutionName={displayName}
            logoUrl={draft.logo_url ?? ''}
            subtitle={displayTagline}
            className="min-w-0"
          />
          <span className="inline-flex h-7 shrink-0 items-center rounded-sm border border-primary bg-primary px-3 text-xs font-medium text-primary-foreground">
            Masuk
          </span>
        </div>

        {/* Mini hero & action specimen */}
        <div className="space-y-4 px-5 py-5">
          <div className="space-y-2">
            <div className="inline-flex items-center gap-2 text-xs text-text-muted">
              <span aria-hidden="true" className="h-2 w-2 rounded-full bg-accent" />
              <span>Semester Ganjil 2026/2027</span>
            </div>
            <h3 className="font-display text-xl leading-snug font-medium tracking-tight text-foreground">
              Ruang belajar terpadu untuk sivitas akademika.
            </h3>
            <p className="text-xs leading-relaxed text-text-muted">
              Bahan ajar, tugas terjadwal, dan ujian realtime dalam satu portal institusi yang
              tenang serta mudah dibaca.
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" variant="primary" size="sm" tabIndex={-1}>
              Buka Kelas
            </Button>
            <Button type="button" variant="secondary" size="sm" tabIndex={-1}>
              Lihat Silabus
            </Button>
          </div>

          {/* Hairline-separated course preview & search input (no card-in-card nesting) */}
          <div className="space-y-3 border-t border-border pt-4">
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0 space-y-0.5">
                <div className="flex items-center gap-2 text-xs text-text-muted">
                  <BookOpen className="h-3.5 w-3.5 text-primary" aria-hidden="true" />
                  <span translate="no" className="font-mono tabular-nums">
                    IF-301
                  </span>
                </div>
                <p className="truncate text-sm font-semibold text-foreground">
                  Algoritma &amp; Struktur Data
                </p>
                <p className="text-xs text-text-muted">Dr. Nadia Kusuma · 42 mahasiswa</p>
              </div>
              <span className="shrink-0 rounded-sm bg-accent-soft px-2 py-0.5 text-xs font-medium text-accent-foreground">
                Ujian Aktif
              </span>
            </div>

            <div className="space-y-1.5">
              <div className="flex items-center justify-between text-xs text-text-muted">
                <span>Progres perkuliahan</span>
                <span className="font-mono tabular-nums text-foreground">82%</span>
              </div>
              <div className="h-1.5 w-full overflow-hidden rounded-full bg-surface-muted">
                <div className="h-full w-[82%] rounded-full bg-accent" />
              </div>
            </div>

            <div className="relative flex items-center">
              <Search
                className="pointer-events-none absolute left-3 h-3.5 w-3.5 text-text-muted"
                aria-hidden="true"
              />
              <input
                type="search"
                aria-label="Contoh kolom pencarian pratinjau"
                autoComplete="off"
                placeholder="Cari mata kuliah atau pengajar…"
                className="h-9 w-full rounded-sm border border-border bg-surface pr-3 pl-8 text-xs text-foreground placeholder:text-text-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
              />
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
