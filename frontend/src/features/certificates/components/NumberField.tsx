import { useState } from 'react'
import { Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { clamp, parseNumberInput, roundPct } from '../utils/certificateTemplate.ts'

export interface NumberFieldProps {
  readonly label: string
  /** In a table, whose header is the visible label. */
  readonly labelHidden?: boolean
  readonly value: number
  readonly min: number
  readonly max: number
  readonly step: number
  /** A problem with the applied value, such as a duplicate. */
  readonly error?: string
  readonly onCommit: (value: number) => void
}

/**
 * A number that applies while it is typed, as long as it is in range. What is
 * out of range stays in the field with a message and is never applied; leaving
 * the field shows the applied value again.
 */
export function NumberField({
  label,
  labelHidden = false,
  value,
  min,
  max,
  step,
  error,
  onCommit,
}: NumberFieldProps) {
  const { t, formatNumber } = useI18n()
  const [draft, setDraft] = useState<string | null>(null)
  const typed = draft === null ? null : parseNumberInput(draft)
  const invalid = draft !== null && (typed === null || typed < min || typed > max)
  const problem = invalid
    ? t('certificates.inspector.range', { min: formatNumber(min), max: formatNumber(max) })
    : error

  return (
    <Input
      {...(labelHidden ? { 'aria-label': label } : { label })}
      inputMode="decimal"
      autoComplete="off"
      mono
      value={draft ?? String(value)}
      error={problem}
      onChange={(event) => {
        const text = event.target.value
        setDraft(text)
        const next = parseNumberInput(text)
        if (next !== null && next >= min && next <= max) {
          onCommit(next)
        }
      }}
      onBlur={() => setDraft(null)}
      onKeyDown={(event) => {
        if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
          event.preventDefault()
          setDraft(null)
          onCommit(clamp(roundPct(value + (event.key === 'ArrowUp' ? step : -step)), min, max))
        }
      }}
    />
  )
}
