import { useId } from 'react'
import { cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { isHexColor } from '../../../core/theme/index.ts'

export interface ColorTokenInputProps {
  readonly label: string
  readonly tokenName: string
  readonly hint: string
  readonly name: string
  readonly value: string
  readonly fallbackHex: string
  readonly error?: string
  readonly onChange: (nextHex: string) => void
}

export function ColorTokenInput({
  label,
  tokenName,
  hint,
  name,
  value,
  fallbackHex,
  error,
  onChange,
}: ColorTokenInputProps) {
  const { t } = useI18n()
  const inputId = useId()
  const pickerId = `${inputId}-picker`
  const errorId = error !== undefined ? `${inputId}-error` : undefined
  const hintId = `${inputId}-hint`
  const pickerValue = isHexColor(value) ? value.trim() : fallbackHex

  return (
    <div className="space-y-1.5">
      <div className="flex items-baseline justify-between gap-2">
        <label htmlFor={inputId} className="text-sm font-medium text-foreground">
          {label}
        </label>
        <code translate="no" className="font-mono text-xs text-text-muted">
          {tokenName}
        </code>
      </div>

      <div
        className={cn(
          'flex h-10 items-center overflow-hidden rounded-sm border bg-surface transition-colors',
          'focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-primary',
          error !== undefined ? 'border-danger' : 'border-border',
        )}
      >
        <label
          htmlFor={pickerId}
          className="relative flex h-full w-11 shrink-0 cursor-pointer items-center justify-center border-e border-border bg-surface-muted"
          title={t('theme.colorPickerTitle', { label })}
        >
          <span
            aria-hidden="true"
            className="h-6 w-6 rounded-sm border border-border"
            style={{ backgroundColor: pickerValue }}
          />
          <input
            id={pickerId}
            type="color"
            value={pickerValue}
            aria-label={t('theme.colorPickerAria', { label })}
            onChange={(event) => onChange(event.target.value.toUpperCase())}
            className="absolute inset-0 h-full w-full cursor-pointer opacity-0"
          />
        </label>

        <input
          id={inputId}
          name={name}
          type="text"
          value={value}
          maxLength={7}
          spellCheck={false}
          autoComplete="off"
          placeholder={`${fallbackHex}…`}
          aria-invalid={error !== undefined ? true : undefined}
          aria-describedby={errorId ?? hintId}
          onChange={(event) => onChange(event.target.value.toUpperCase())}
          className="h-full min-w-0 flex-1 bg-transparent px-3 font-mono text-sm tracking-wide text-foreground uppercase outline-none placeholder:normal-case placeholder:text-text-muted"
        />
      </div>

      {error !== undefined ? (
        <p id={errorId} role="alert" className="text-xs text-danger">
          {error}
        </p>
      ) : (
        <p id={hintId} className="text-xs text-text-muted">
          {hint}
        </p>
      )}
    </div>
  )
}
