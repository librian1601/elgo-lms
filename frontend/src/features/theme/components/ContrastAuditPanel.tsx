import { AlertTriangle } from 'lucide-react'
import { StatusIndicator } from '../../../components/ui/index.ts'
import {
  DARK_INK_HEX,
  LIGHT_INK_HEX,
  contrastRatio,
  isHexColor,
  pickReadableForeground,
} from '../../../core/theme/index.ts'
import type { ThemeMode, ThemePalette } from '../../../core/theme/index.ts'

export interface ContrastAuditPanelProps {
  readonly palette: ThemePalette
  readonly mode: ThemeMode
}

interface ContrastCheckItem {
  readonly id: string
  readonly label: string
  readonly ratio: number
  readonly minimum: number
  readonly recommended: number
}

function formatRatio(ratio: number): string {
  return `${ratio.toFixed(1)}:1`
}

export function ContrastAuditPanel({ palette, mode }: ContrastAuditPanelProps) {
  const allValidHex =
    isHexColor(palette.primary) &&
    isHexColor(palette.primary_hover) &&
    isHexColor(palette.accent) &&
    isHexColor(palette.bg) &&
    isHexColor(palette.surface)

  if (!allValidHex) {
    return (
      <div
        role="status"
        aria-live="polite"
        className="rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-xs text-warning-foreground"
      >
        Lengkapi seluruh nilai warna dalam format hex <code translate="no">#RRGGBB</code> untuk
        menghitung rasio kontras WCAG AA.
      </div>
    )
  }

  const inkHex = mode === 'dark' ? DARK_INK_HEX : LIGHT_INK_HEX
  const buttonFg = pickReadableForeground(palette.primary, mode)

  const checks: readonly ContrastCheckItem[] = [
    {
      id: 'btn-label',
      label: 'Teks tombol vs Primary',
      ratio: contrastRatio(buttonFg, palette.primary),
      minimum: 4.5,
      recommended: 4.5,
    },
    {
      id: 'primary-surface',
      label: 'Primary vs Permukaan',
      ratio: contrastRatio(palette.primary, palette.surface),
      minimum: 3.0,
      recommended: 4.5,
    },
    {
      id: 'ink-bg',
      label: 'Teks utama vs Latar',
      ratio: contrastRatio(inkHex, palette.bg),
      minimum: 4.5,
      recommended: 4.5,
    },
    {
      id: 'ink-surface',
      label: 'Teks utama vs Permukaan',
      ratio: contrastRatio(inkHex, palette.surface),
      minimum: 4.5,
      recommended: 4.5,
    },
    {
      id: 'accent-surface',
      label: 'Aksen vs Permukaan',
      ratio: contrastRatio(palette.accent, palette.surface),
      minimum: 3.0,
      recommended: 3.0,
    },
  ]

  const blockingIssues = checks.filter((item) => item.ratio < item.minimum)
  const softWarnings = checks.filter(
    (item) => item.ratio >= item.minimum && item.ratio < item.recommended,
  )

  return (
    <div className="space-y-3 border-t border-border pt-4" aria-live="polite">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs font-medium text-foreground">
          Audit kontras WCAG AA ({mode === 'dark' ? 'Mode Gelap' : 'Mode Terang'})
        </p>
        {blockingIssues.length > 0 ? (
          <StatusIndicator label="Perlu penyesuaian kontras" tone="danger" variant="badge" />
        ) : softWarnings.length > 0 ? (
          <StatusIndicator label="Cukup (kontras tautan lembut)" tone="warning" variant="quiet" />
        ) : (
          <StatusIndicator label="Lolos WCAG AA" tone="success" variant="quiet" />
        )}
      </div>

      <dl className="grid grid-cols-1 gap-x-6 gap-y-2 sm:grid-cols-2">
        {checks.map((check) => {
          const isFail = check.ratio < check.minimum
          const isSoft = !isFail && check.ratio < check.recommended
          return (
            <div
              key={check.id}
              className="flex items-center justify-between gap-3 border-b border-border py-1.5 text-xs"
            >
              <dt className="text-text-muted">{check.label}</dt>
              <dd className="flex shrink-0 items-center gap-2 font-mono tabular-nums">
                <span
                  className={
                    isFail
                      ? 'font-medium text-danger'
                      : isSoft
                        ? 'font-medium text-warning-foreground'
                        : 'text-foreground'
                  }
                >
                  {formatRatio(check.ratio)}
                </span>
                <span className="text-text-muted">
                  {isFail ? 'Kurang' : isSoft ? 'UI OK' : 'AA'}
                </span>
              </dd>
            </div>
          )
        })}
      </dl>

      {blockingIssues.length > 0 && (
        <div
          role="status"
          className="flex items-start gap-2.5 rounded-sm border border-warning bg-warning-soft px-3 py-2.5 text-xs text-warning-foreground"
        >
          <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <span>
            Kontras belum memenuhi standar aksesibilitas minimum pada{' '}
            {blockingIssues.map((item) => item.label.toLowerCase()).join(', ')}. Gelapkan atau
            terangkan warna terkait sebelum menyimpan.
          </span>
        </div>
      )}
    </div>
  )
}
